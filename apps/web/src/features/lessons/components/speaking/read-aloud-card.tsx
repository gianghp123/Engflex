import type {
	Activity,
	ActivityState,
	PronunciationResult,
	SpeakingPartState,
} from "@engflex/contracts";
import { Mic } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { MoMascot } from "#/components/common/mo-mascot";
import { PageSplit } from "#/components/common/page-layout";
import { SubmitButton } from "#/components/common/submit-button";
import { Button } from "#/components/ui/button";
import { useRecorder } from "#/features/lessons/hooks/use-recorder";
import {
	usePronounceAttempt,
	useSaveActivityState,
} from "#/features/lessons/queries";
import {
	loadReadAloudRecording,
	readAloudRecordingKey,
	saveReadAloudRecording,
} from "#/features/lessons/recording-store";
import { m } from "#/paraglide/messages";
import { PronunciationPanel } from "./pronunciation-panel";

/**
 * Model sentence as a tappable Mo row: the whole row toggles the model
 * audio (idle `headphones`, playing `talk`). Keyed by `audioUrl` at the
 * call site so advancing items resets the playing state and stops audio.
 */
function ModelRow({ text, audioUrl }: { text: string; audioUrl: string }) {
	const ref = useRef<HTMLAudioElement | null>(null);
	const [playing, setPlaying] = useState(false);
	return (
		<div className="flex flex-col gap-1">
			{/* biome-ignore lint/a11y/useMediaCaption: model utterance only — the exact sentence renders as text in the bubble beside this player. */}
			<audio
				ref={ref}
				src={audioUrl}
				preload="metadata"
				className="hidden"
				onEnded={() => setPlaying(false)}
			/>
			<button
				type="button"
				onClick={() => {
					const audio = ref.current;
					if (!audio) return;
					if (playing) {
						audio.pause();
						setPlaying(false);
					} else {
						audio.currentTime = 0;
						void audio.play().then(
							() => setPlaying(true),
							() => setPlaying(false),
						);
					}
				}}
				aria-label={m["lessons.speaking.listenModel"]()}
				className="flex w-full cursor-pointer items-center gap-3 rounded-2xl text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
			>
				<MoMascot variant={playing ? "talk" : "headphones"} size={44} />
				<span className="bubble bubble-partner min-w-0 flex-1 text-[15px]">
					“{text}”
				</span>
			</button>
		</div>
	);
}

/**
 * Read-aloud activity: one item at a time — listen to the model, record,
 * upload once, review the score, then retry the same item or advance.
 * The final item's Next calls `onComplete`.
 */
function firstUnscoredIndex(
	itemCount: number,
	speaking: SpeakingPartState | undefined,
): number {
	const scored = new Set((speaking?.items ?? []).map((item) => item.index));
	const found = Array.from({ length: itemCount }, (_, index) => index).find(
		(index) => !scored.has(index),
	);
	return found ?? Math.max(0, itemCount - 1);
}

export function SpeakingActivity({
	lessonId,
	activity,
	attemptId,
	activityState,
	speakingState,
	onComplete,
}: {
	lessonId: string;
	activity: Activity;
	attemptId: string | null;
	activityState: ActivityState | undefined;
	speakingState: SpeakingPartState | undefined;
	onComplete?: () => void;
}) {
	const items = activity.speaking?.items ?? [];
	const [index, setIndex] = useState(() => {
		const saved = activityState?.itemIndex;
		if (saved !== undefined && saved >= 0 && saved < items.length) return saved;
		return firstUnscoredIndex(items.length, speakingState);
	});
	const item = items[index];
	const { state, start, stop, reset } = useRecorder();
	const attempt = usePronounceAttempt(lessonId);
	const saveState = useSaveActivityState(lessonId);
	const [override, setOverride] = useState<{
		index: number;
		result: PronunciationResult | null;
	} | null>(null);
	// One mutation per attempt: the ready effect below fires once per blob.
	const submittedRef = useRef(false);

	const stored =
		speakingState?.items.find((entry) => entry.index === index)?.result ?? null;
	const result = override?.index === index ? override.result : stored;
	const scored = result !== null;
	const recording = state.status === "recording";
	// Pre-score upload guard only: the ready blob is mid-flight (or about to
	// be). This never gates the scored screen — Retry/Next key off
	// `isPending` alone, so success always leaves them enabled. The Record
	// button binds `attempt.isPending` via `SubmitButton pending` and keeps
	// the ready/null guards as plain `disabled`.
	const isLast = index >= items.length - 1;
	const readyBlob = state.status === "ready" ? state.blob : null;
	const [selfAudioUrl, setSelfAudioUrl] = useState<string | null>(null);
	const hasResult = result !== null;
	const recordingKey = attemptId
		? readAloudRecordingKey({
				lessonId,
				attemptId,
				activityId: activity.id,
				itemIndex: index,
			})
		: null;

	// The API scores audio and discards it, so the take lives only in this
	// browser (same local-blob replay as video shadowing). Persist each ready
	// take under its attempt item so the replay button survives a reload.
	useEffect(() => {
		if (readyBlob === null || recordingKey === null) return;
		void saveReadAloudRecording(recordingKey, readyBlob);
	}, [readyBlob, recordingKey]);

	useEffect(() => {
		if (state.status !== "ready" || submittedRef.current) return;
		if (!attemptId) return;
		submittedRef.current = true;
		attempt.mutate(
			{
				activityId: activity.id,
				attemptId,
				itemIndex: index,
				audio: state.blob,
				mime: state.mime,
			},
			{
				onSuccess: (data) => {
					setOverride({ index, result: data });
					if (attemptId) {
						saveState.mutate({
							activityId: activity.id,
							attemptId,
							state: { itemIndex: index },
						});
					}
				},
				onError: () => {
					// Back to idle so Record is reachable again; the
					// `uploadFailed` alert (attempt.isError) stays visible
					// until the next attempt. Without this the item bricks:
					// Record disabled, Retry hidden, no recovery control.
					submittedRef.current = false;
					reset();
				},
			},
		);
	}, [
		state,
		activity.id,
		index,
		attemptId,
		attempt.mutate,
		saveState.mutate,
		reset,
	]);

	// Object URL for self-playback: the live take plays immediately once
	// scored; after a reload or when returning to a scored item, restore the
	// browser-stored blob. Revoked on cleanup (retry/next/item change) so no
	// URL outlives its recording.
	useEffect(() => {
		setSelfAudioUrl(null);
		if (recordingKey === null || !hasResult) return;
		if (readyBlob !== null) {
			const url = URL.createObjectURL(readyBlob);
			setSelfAudioUrl(url);
			return () => {
				URL.revokeObjectURL(url);
			};
		}
		let cancelled = false;
		let restoredUrl: string | null = null;
		void loadReadAloudRecording(recordingKey).then((blob) => {
			if (cancelled || blob === null) return;
			restoredUrl = URL.createObjectURL(blob);
			setSelfAudioUrl(restoredUrl);
		});
		return () => {
			cancelled = true;
			if (restoredUrl !== null) URL.revokeObjectURL(restoredUrl);
		};
	}, [recordingKey, readyBlob, hasResult]);

	if (!item) return null;

	const retry = () => {
		submittedRef.current = false;
		attempt.reset();
		setOverride({ index, result: null });
		reset();
	};

	const next = () => {
		if (isLast) {
			onComplete?.();
			return;
		}
		const nextIndex = index + 1;
		submittedRef.current = false;
		attempt.reset();
		setOverride(null);
		reset();
		setIndex(nextIndex);
		if (attemptId) {
			saveState.mutate({
				activityId: activity.id,
				attemptId,
				state: { itemIndex: nextIndex },
			});
		}
	};

	return (
		<PageSplit
			main={
				<div className="surface-card flex flex-col gap-4 p-5">
					<div className="flex flex-col gap-1">
						<h2 className="text-lg font-bold text-foreground">
							{m["lessons.speaking.title"]()}
						</h2>
						<p className="text-sm text-muted-foreground">
							{m["lessons.speaking.instruction"]()}
						</p>
					</div>
					<ModelRow
						key={item.modelAudioUrl}
						text={item.text}
						audioUrl={item.modelAudioUrl}
					/>
					<div className="flex flex-wrap items-center gap-2">
						{!recording && !scored ? (
							<SubmitButton
								type="button"
								className="btn btn-primary"
								disabled={state.status === "ready" || attemptId === null}
								pending={attempt.isPending}
								onClick={() => void start()}
							>
								{m["lessons.speaking.record"]()}
							</SubmitButton>
						) : null}
						{recording ? (
							<Button
								type="button"
								className="btn btn-primary"
								disabled={attempt.isPending}
								onClick={stop}
							>
								{m["lessons.speaking.stop"]()}
							</Button>
						) : null}
						{scored ? (
							<>
								<Button
									type="button"
									variant="outline"
									className="btn btn-outline"
									disabled={attempt.isPending}
									onClick={retry}
								>
									{m["lessons.speaking.retry"]()}
								</Button>
								<Button
									type="button"
									className="btn btn-primary"
									disabled={attempt.isPending}
									onClick={next}
								>
									{m["lessons.speaking.next"]()}
								</Button>
							</>
						) : null}
						<span className="ml-auto text-xs font-medium text-muted-foreground">
							{index + 1}/{items.length}
						</span>
					</div>
					{state.status === "error" ? (
						<p role="alert" className="text-sm font-medium text-ai-coral">
							{state.message}
						</p>
					) : null}
					{attempt.isError ? (
						<p role="alert" className="text-sm font-medium text-ai-coral">
							{m["lessons.speaking.uploadFailed"]()}
						</p>
					) : null}
				</div>
			}
			aside={
				result ? (
					<PronunciationPanel
						result={result}
						referenceText={item.text}
						selfAudioUrl={selfAudioUrl}
					/>
				) : (
					<div className="surface-card flex min-h-40 flex-col items-center justify-center gap-2 p-5 text-center">
						<Mic aria-hidden="true" className="size-6 text-muted-foreground" />
						<p className="text-sm font-medium text-muted-foreground">
							{m["lessons.speaking.scoreEmpty"]()}
						</p>
					</div>
				)
			}
		/>
	);
}
