import { useEffect, useState } from "react";
import { APP_ROUTES } from "#/app/app-route";
import { voicedSpan } from "./mouth-sync";

export type VoicedSpan = { delayMs: number; durationMs: number };

const mediaUrl = (src: string): string =>
	src.startsWith("/") || src.startsWith("http")
		? src
		: APP_ROUTES.MEDIA.DETAIL.replace("$", src);

/** Voiced span of a decoded word MP3, or undefined while loading/unavailable. */
export function useVoicedSpan(src?: string): VoicedSpan | undefined {
	const [span, setSpan] = useState<VoicedSpan>();
	useEffect(() => {
		setSpan(undefined);
		if (!src) return;
		const controller = new AbortController();
		let live = true;
		void (async () => {
			let context: AudioContext | undefined;
			try {
				const res = await fetch(mediaUrl(src), {
					signal: controller.signal,
				});
				if (!res.ok) throw new Error(`media ${res.status}`);
				const buf = await res.arrayBuffer();
				context = new AudioContext();
				const audio = await context.decodeAudioData(buf);
				const out = voicedSpan({
					samples: audio.getChannelData(0),
					sampleRate: audio.sampleRate,
					rate: 1,
				});
				if (live) setSpan(out);
			} catch {
				if (live) setSpan(undefined); // decode failure → silent animation
			} finally {
				await context?.close();
			}
		})();
		return () => {
			live = false;
			controller.abort();
		};
	}, [src]);
	return span;
}
