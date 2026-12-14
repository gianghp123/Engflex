import { useCallback, useEffect, useRef, useState } from "react";
import { m } from "#/paraglide/messages";

export type RecorderState =
	| { status: "idle" }
	| { status: "recording" }
	| { status: "ready"; blob: Blob; mime: string }
	| { status: "error"; message: string };

const SUPPORTED_MIME = ["audio/webm", "audio/mp4"] as const;

const SILENCE_MS = 2_000;
const SAMPLE_MS = 100;
const RMS_FLOOR = 0.01;
const PEAK_RATIO = 0.2;
const DEFAULT_MAX_SECONDS = 30;

function pickMime(): string | null {
	if (typeof MediaRecorder === "undefined") return null;
	for (const mime of SUPPORTED_MIME) {
		if (MediaRecorder.isTypeSupported(mime)) return mime;
	}
	return null;
}

type RecorderOptions = {
	micDeniedMessage?: string;
	maxSeconds?: number;
	autoStopMessage?: string;
};

/**
 * MediaRecorder wrapper for read-aloud/shadowing capture with silence
 * endpointing: after speech starts, 2 s under the adaptive threshold stops
 * recording through the normal `onstop` path (a complete ready blob). A
 * `maxSeconds` cap ends in an error state so a silent mic never uploads.
 */
export function useRecorder(options: RecorderOptions | string = {}): {
	state: RecorderState;
	start: () => Promise<void>;
	stop: () => void;
	reset: () => void;
} {
	const opts: RecorderOptions =
		typeof options === "string" ? { micDeniedMessage: options } : options;
	const micDeniedMessage =
		opts.micDeniedMessage ?? m["lessons.speaking.micDenied"]();
	const autoStopMessage =
		opts.autoStopMessage ?? m["lessons.speaking.autoStopped"]();
	const maxSeconds = opts.maxSeconds ?? DEFAULT_MAX_SECONDS;

	const [state, setState] = useState<RecorderState>({ status: "idle" });
	const recorder = useRef<MediaRecorder | null>(null);
	const chunks = useRef<Blob[]>([]);
	const mime = useRef<string>("");
	const audioContext = useRef<AudioContext | null>(null);
	const analyser = useRef<AnalyserNode | null>(null);
	const sampleTimer = useRef<number | null>(null);
	const maxTimer = useRef<number | null>(null);

	const cleanupGraph = useCallback(() => {
		if (sampleTimer.current !== null) {
			window.clearInterval(sampleTimer.current);
			sampleTimer.current = null;
		}
		if (maxTimer.current !== null) {
			window.clearTimeout(maxTimer.current);
			maxTimer.current = null;
		}
		void audioContext.current?.close();
		audioContext.current = null;
		analyser.current = null;
	}, []);

	const stop = useCallback(() => {
		const rec = recorder.current;
		if (!rec || rec.state === "inactive") {
			cleanupGraph();
			return;
		}
		const type = mime.current;
		cleanupGraph();
		rec.onstop = () => {
			const blob = new Blob(chunks.current, { type });
			rec.stream.getTracks().forEach((track) => {
				track.stop();
			});
			recorder.current = null;
			setState({ status: "ready", blob, mime: type });
		};
		rec.stop();
	}, [cleanupGraph]);

	const abortCapture = useCallback(() => {
		const rec = recorder.current;
		if (!rec) return;
		rec.onstop = null;
		rec.ondataavailable = null;
		if (rec.state !== "inactive") rec.stop();
		rec.stream.getTracks().forEach((track) => {
			track.stop();
		});
		recorder.current = null;
	}, []);

	// Navigating away while recording must never leave the mic live.
	useEffect(
		() => () => {
			abortCapture();
			cleanupGraph();
		},
		[abortCapture, cleanupGraph],
	);

	const start = useCallback(async () => {
		const picked = pickMime();
		if (!picked || typeof navigator === "undefined") {
			setState({ status: "error", message: micDeniedMessage });
			return;
		}
		let stream: MediaStream | undefined;
		try {
			stream = await navigator.mediaDevices.getUserMedia({
				audio: true,
			});
			chunks.current = [];
			mime.current = picked;
			const rec = new MediaRecorder(stream, { mimeType: picked });
			rec.ondataavailable = (event) => {
				if (event.data.size > 0) chunks.current.push(event.data);
			};
			recorder.current = rec;
			rec.start();
			setState({ status: "recording" });

			// Endpointing rides the already-permitted capture stream.
			const context = new AudioContext();
			void context.resume();
			const node = context.createAnalyser();
			node.fftSize = 512;
			context.createMediaStreamSource(stream).connect(node);
			audioContext.current = context;
			analyser.current = node;
			const samples = new Float32Array(node.fftSize);
			let peak = 0;
			let speechSeen = false;
			let speechFrames = 0;
			let silentSamples = 0;

			sampleTimer.current = window.setInterval(() => {
				const activeAnalyser = analyser.current;
				if (!activeAnalyser) return;
				activeAnalyser.getFloatTimeDomainData(samples);
				let sum = 0;
				for (const value of samples) sum += value * value;
				const rms = Math.sqrt(sum / samples.length);
				peak = Math.max(peak, rms);
				const threshold = Math.max(RMS_FLOOR, PEAK_RATIO * peak);
				if (!speechSeen) {
					if (rms > threshold) {
						speechFrames += 1;
						if (speechFrames >= 2) speechSeen = true;
					} else {
						speechFrames = 0;
					}
					return;
				}
				if (rms < threshold) {
					silentSamples += 1;
					if (silentSamples * SAMPLE_MS >= SILENCE_MS) stop();
				} else {
					silentSamples = 0;
				}
			}, SAMPLE_MS);

			maxTimer.current = window.setTimeout(() => {
				const active = recorder.current;
				if (!active) return;
				active.onstop = null;
				active.ondataavailable = null;
				active.stop();
				active.stream.getTracks().forEach((track) => {
					track.stop();
				});
				recorder.current = null;
				cleanupGraph();
				setState({ status: "error", message: autoStopMessage });
			}, maxSeconds * 1000);
		} catch {
			stream?.getTracks().forEach((track) => {
				track.stop();
			});
			abortCapture();
			cleanupGraph();
			setState({ status: "error", message: micDeniedMessage });
		}
	}, [
		abortCapture,
		autoStopMessage,
		cleanupGraph,
		maxSeconds,
		micDeniedMessage,
		stop,
	]);

	const reset = useCallback(() => {
		const rec = recorder.current;
		if (rec) {
			// Detach callbacks first so a stale onstop can never fire after
			// reset and resurrect a ready blob for the next item.
			rec.onstop = null;
			rec.ondataavailable = null;
			rec.stream.getTracks().forEach((track) => {
				track.stop();
			});
			recorder.current = null;
		}
		cleanupGraph();
		chunks.current = [];
		setState({ status: "idle" });
	}, [cleanupGraph]);

	return { state, start, stop, reset };
}
