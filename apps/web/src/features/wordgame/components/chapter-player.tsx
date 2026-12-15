import type { WordGameAttemptResponse } from "@engflex/contracts";
import { Link, useBlocker } from "@tanstack/react-router";
import { AlertTriangle, Mic, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { APP_ROUTES } from "#/app/app-route";
import { AudioButton } from "#/components/common/audio-button";
import { BackButton } from "#/components/common/back-button";
import { CardShell } from "#/components/common/card-shell";
import { PageLayout } from "#/components/common/page-layout";
import { QueryErrorCard } from "#/components/common/query-error-card";
import { SubmitButton } from "#/components/common/submit-button";
import {
	AlertDialog,
	AlertDialogAction,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
} from "#/components/ui/alert-dialog";
import { Button } from "#/components/ui/button";
import { CurvesSection } from "#/features/lessons/components/speaking/curves-section";
import { useRecorder } from "#/features/lessons/hooks/use-recorder";
import { useVoicedSpan } from "#/features/vocabulary/articulation/use-voiced-span";
import { ArticulationPlate } from "#/features/vocabulary/components/articulation-plate";
import { ApiError } from "#/lib/api";
import { m } from "#/paraglide/messages";
import { useWordGameAttempt, useWordGameChapter } from "../queries";
import { PassStars } from "./pass-stars";
import { ResultCard } from "./result-card";
import { SaveWordButton } from "./save-word-button";
import { WordFindings } from "./word-findings";
import { WordPanel } from "./word-panel";

export function ChapterPlayer({ order }: { order: number }) {
	const chapterQuery = useWordGameChapter(order);
	const chapter = chapterQuery.data;
	const attempt = useWordGameAttempt(order);
	const { state, start, stop, reset } = useRecorder({
		micDeniedMessage: m["wordgame.chapter.micDenied"](),
		autoStopMessage: m["wordgame.chapter.autoStopped"](),
	});
	const [last, setLast] = useState<WordGameAttemptResponse | null>(null);
	const [replaying, setReplaying] = useState(false);
	const [playId, setPlayId] = useState(0);
	const submittedRef = useRef(false);
	const span = useVoicedSpan(chapter?.chapter.wordAudioKey || undefined);
	const recording = state.status === "recording";
	const passed = chapter?.progress != null;
	const showResult =
		!!chapter &&
		!!passed &&
		!replaying &&
		(last?.runResult != null || chapter.run.correct >= 5);
	const correct = last
		? last.run.correct
		: replaying
			? 0
			: (chapter?.run.correct ?? 0);
	const needsLeaveGuard =
		!!chapter &&
		!showResult &&
		chapter.unlocked &&
		chapter.run.attempts > 0 &&
		chapter.run.correct < 5;
	const {
		proceed,
		reset: resetBlocker,
		status,
	} = useBlocker({
		shouldBlockFn: () => needsLeaveGuard && !attempt.isPending,
		withResolver: true,
		enableBeforeUnload: () => needsLeaveGuard && !attempt.isPending,
	});

	useEffect(() => {
		if (state.status !== "ready" || submittedRef.current) return;
		submittedRef.current = true;
		const audio = state.blob;
		const mime = state.mime;
		attempt.mutate(
			{ audio, mime },
			{
				onSuccess: (data) => {
					setLast(data);
					if (data.runResult) setReplaying(false);
					reset();
				},
				onError: () => {
					submittedRef.current = false;
					reset();
				},
			},
		);
	}, [state, attempt.mutate, reset]);

	const replay = () => {
		setLast(null);
		setReplaying(true);
		attempt.reset();
		reset();
	};

	if (chapterQuery.isError) {
		const notFound =
			chapterQuery.error instanceof ApiError &&
			chapterQuery.error.status === 404;
		return (
			<PageLayout
				action={
					<BackButton
						to={APP_ROUTES.WORD_GAME.LIST}
						label={m["wordgame.chapter.backToMap"]()}
					/>
				}
			>
				{notFound ? (
					<div className="surface-card p-6 text-center text-sm">
						{m["wordgame.chapter.notFound"]()}
					</div>
				) : (
					<QueryErrorCard
						onRetry={() => void chapterQuery.refetch()}
						pending={chapterQuery.isFetching}
					/>
				)}
			</PageLayout>
		);
	}
	if (chapterQuery.isPending || !chapter) {
		return (
			<PageLayout>
				<CardShell
					pending
					skeleton={<div className="h-96 w-full" />}
					className="p-5"
				/>
			</PageLayout>
		);
	}

	const ch = chapter.chapter;
	const locked = !chapter.unlocked;
	const showRecorder = !showResult && !locked;
	const attemptBusy =
		attempt.isError &&
		attempt.error instanceof ApiError &&
		attempt.error.status === 429;

	return (
		<PageLayout
			action={
				<BackButton
					to={APP_ROUTES.WORD_GAME.LIST}
					label={m["wordgame.chapter.backToMap"]()}
				/>
			}
		>
			<header className="flex items-center gap-3">
				<h1 className="min-w-0 flex-1 text-lg font-bold">
					{m["wordgame.chapter.title"]({ order: ch.order, text: ch.text })}
				</h1>
				<Button
					asChild
					variant="ghost"
					size="icon"
					aria-label={m["wordgame.chapter.backToMap"]()}
				>
					<Link to={APP_ROUTES.WORD_GAME.LIST}>
						<X className="size-4" aria-hidden="true" />
					</Link>
				</Button>
			</header>
			<div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_340px]">
				<div className="flex min-w-0 flex-col gap-4">
					<section className="surface-card space-y-3 p-5">
						<span className="text-[10.5px] font-bold tracking-wide text-muted-foreground uppercase">
							{m["wordgame.hub.chapterLabel"]({ order: ch.order })}
						</span>
						<div>
							<h2 className="text-4xl leading-tight font-bold break-words">
								<WordPanel term={ch.text} ipa={ch.ipa} meaning={ch.meaning}>
									{ch.text}
								</WordPanel>
							</h2>
							<p className="mt-1 text-lg text-muted-foreground">/{ch.ipa}/</p>
						</div>
						<p className="text-sm">
							<span className="text-muted-foreground">
								{m["wordgame.chapter.meaning"]()}:{" "}
							</span>
							{ch.meaning}
						</p>
						<div className="flex flex-wrap items-center gap-2">
							<AudioButton
								src={ch.wordAudioKey || undefined}
								word={ch.text}
								label={m["wordgame.chapter.hear"]()}
								onPlay={() => setPlayId((n) => n + 1)}
							/>
							<SaveWordButton term={ch.text} />
						</div>
						<ArticulationPlate
							ipa={ch.ipa}
							playId={playId}
							delayMs={span?.delayMs}
							durationMs={span?.durationMs}
						/>
					</section>
					<section className="surface-card space-y-2 p-5">
						<h3 className="text-[10.5px] font-bold tracking-wide text-muted-foreground uppercase">
							{m["wordgame.chapter.examples"]()}
						</h3>
						<ul className="space-y-2">
							{ch.examples.map((example) => (
								<li
									key={example.ordinal}
									className="flex items-start gap-2 text-sm"
								>
									<AudioButton
										src={example.audioKey || undefined}
										word={example.text}
										label={m["wordgame.chapter.playExample"]({
											n: example.ordinal,
										})}
									/>
									<span className="min-w-0 flex-1 pt-1">{example.text}</span>
								</li>
							))}
						</ul>
					</section>
					{locked && (
						<section className="surface-card p-5 text-center text-sm text-muted-foreground">
							{m["wordgame.chapter.lockedHint"]({ order: order - 1 })}
						</section>
					)}
					{showRecorder && (
						<section className="surface-card flex flex-col items-center gap-3 p-5">
							{state.status === "error" && (
								<div
									role="alert"
									className="flex w-full flex-wrap items-center gap-3 rounded-xl border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm"
								>
									<AlertTriangle
										className="size-4 shrink-0"
										aria-hidden="true"
									/>
									<span className="flex-1">{state.message}</span>
									<Button type="button" size="sm" onClick={() => void start()}>
										{m["wordgame.chapter.retry"]()}
									</Button>
								</div>
							)}
							{attempt.isError && (
								<div
									role="alert"
									className="flex w-full flex-wrap items-center gap-3 rounded-xl border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm"
								>
									<AlertTriangle
										className="size-4 shrink-0"
										aria-hidden="true"
									/>
									<span className="flex-1">
										{attemptBusy
											? m["wordgame.chapter.busy"]()
											: attempt.error instanceof ApiError &&
													attempt.error.status === 503
												? m["wordgame.chapter.aiUnavailable"]()
												: m["wordgame.chapter.attemptFailed"]()}
									</span>
								</div>
							)}
							<SubmitButton
								type="button"
								size="icon"
								aria-label={
									recording
										? m["wordgame.chapter.stopRecording"]()
										: m["wordgame.chapter.record"]()
								}
								className="size-16 rounded-full bg-primary text-primary-foreground shadow-lg hover:bg-primary/90"
								pending={attempt.isPending}
								onClick={() => {
									if (recording) {
										stop();
										return;
									}
									submittedRef.current = false;
									attempt.reset();
									void start();
								}}
							>
								<Mic className="size-6" aria-hidden="true" />
							</SubmitButton>
							<p className="font-bold">
								{recording
									? m["wordgame.chapter.listening"]()
									: m["wordgame.chapter.tapToRecord"]({ text: ch.text })}
							</p>
						</section>
					)}
				</div>
				{chapter.unlocked && (
					<aside className="surface-card flex flex-col gap-3 p-4">
						{showResult ? (
							<ResultCard
								order={ch.order}
								result={
									last?.runResult ?? {
										stars: chapter.progress?.stars ?? 1,
										avgScore: chapter.progress?.avgScore ?? 0,
										bestScore: chapter.progress?.bestScore ?? 0,
										attempts: chapter.run.attempts,
									}
								}
								previousBest={last?.previousBest ?? null}
								newBest={last?.newBest ?? false}
								hasNext={ch.order < chapter.total}
								onReplay={replay}
							/>
						) : (
							<>
								<PassStars correct={correct} />
								{last && <WordFindings findings={last.findings} />}
								{last && (
									<CurvesSection
										modelCurve={last.modelCurve}
										learnerCurve={last.learnerCurve}
										prosody={last.prosody}
									/>
								)}
								<p className="mt-auto text-xs leading-relaxed text-muted-foreground">
									{m["wordgame.chapter.howPassingWorks"]()}
								</p>
							</>
						)}
					</aside>
				)}
			</div>
			<AlertDialog open={status === "blocked"}>
				<AlertDialogContent>
					<AlertDialogHeader>
						<AlertDialogTitle>
							{m["wordgame.chapter.leaveTitle"]()}
						</AlertDialogTitle>
						<AlertDialogDescription>
							{m["wordgame.chapter.leaveBody"]({ correct })}
						</AlertDialogDescription>
					</AlertDialogHeader>
					<AlertDialogFooter>
						<AlertDialogAction variant="outline" onClick={() => proceed?.()}>
							{m["wordgame.chapter.leave"]()}
						</AlertDialogAction>
						<AlertDialogCancel onClick={() => resetBlocker?.()}>
							{m["wordgame.chapter.stay"]()}
						</AlertDialogCancel>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>
		</PageLayout>
	);
}
