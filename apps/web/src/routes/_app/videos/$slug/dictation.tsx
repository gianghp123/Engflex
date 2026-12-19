import type {
	VideoAttemptResponse,
	VideoExerciseResponse,
} from "@engflex/contracts";
import { createFileRoute } from "@tanstack/react-router";
import { cn } from "cn";
import { Eye, EyeOff } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { APP_ROUTES } from "#/app/app-route";
import { type CrumbItem, useBreadcrumbs } from "#/app/breadcrumbs";
import { BackButton } from "#/components/common/back-button";
import { MoMascot } from "#/components/common/mo-mascot";
import { PageLayout } from "#/components/common/page-layout";
import { SubmitButton } from "#/components/common/submit-button";
import { Button } from "#/components/ui/button";
import {
	Empty,
	EmptyDescription,
	EmptyHeader,
	EmptyTitle,
} from "#/components/ui/empty";
import { BookmarkButton } from "#/features/bookmarks/bookmark-button";
import { SelectionActions } from "#/features/selection/selection-actions";
import { DictationPanel } from "#/features/videos/components/dictation/dictation-panel";
import { DictationNotes } from "#/features/videos/components/dictation/dictation-review";
import { VideoPanel } from "#/features/videos/components/dictation/video-panel";
import { PracticeToolsDialogs } from "#/features/videos/components/practice-tools-dialogs";
import { TranscriptPanel } from "#/features/videos/components/transcript-panel";
import { VideoHubSkeleton } from "#/features/videos/components/video-hub-skeleton";
import type { YouTubePlayerRef } from "#/features/videos/components/youtube-player";
import { checkDictation, extractYouTubeId } from "#/features/videos/dictation";
import { playDictationFeedback } from "#/features/videos/dictation-sound";
import { findTranscriptIndexAt } from "#/features/videos/format";
import {
	useOpenDictationAttempt,
	videoDetailBySlugQueryOptions,
} from "#/features/videos/queries";
import {
	DICTATION_SPEEDS,
	dictationPreferences,
} from "#/features/videos/store";
import {
	type LinePractice,
	useDictationAttempt,
} from "#/features/videos/use-dictation-attempt";
import { loadOr404 } from "#/lib/router/route-loader";
import { m } from "#/paraglide/messages";

export const Route = createFileRoute("/_app/videos/$slug/dictation")({
	loader: ({ context: { queryClient }, params: { slug } }) =>
		loadOr404(queryClient, videoDetailBySlugQueryOptions(slug)),
	pendingComponent: DictationPending,
	component: DictationPage,
});

function DictationPending() {
	return (
		<PageLayout
			action={
				<BackButton
					to={APP_ROUTES.VIDEOS.LIST}
					label={m["videos.dictation.empty.back"]()}
				/>
			}
		>
			<VideoHubSkeleton />
		</PageLayout>
	);
}

const GRID = {
	both: "xl:grid-cols-[minmax(0,6fr)_minmax(0,5fr)_minmax(0,3.5fr)]",
	media: "xl:grid-cols-[minmax(0,7fr)_minmax(0,5fr)]",
	transcript: "xl:grid-cols-[minmax(0,7fr)_minmax(0,5fr)]",
	none: "mx-auto w-full max-w-3xl",
} as const;

const EMPTY_PRACTICE: LinePractice = {
	draft: "",
	revealed: [],
	completed: false,
};

function DictationPage() {
	const video = Route.useLoaderData();
	return <DictationSession key={video.id} video={video} />;
}

function DictationSession({ video }: { video: VideoExerciseResponse }) {
	const hasLines = Boolean(video.transcripts?.length);
	const attempt = useOpenDictationAttempt(video.id, hasLines);
	if (
		hasLines &&
		(attempt.isPending || (!attempt.isFetchedAfterMount && attempt.isFetching))
	) {
		return <DictationPending />;
	}
	if (hasLines && attempt.isError) {
		return (
			<PageLayout
				action={
					<BackButton
						to={APP_ROUTES.VIDEOS.LIST}
						label={m["videos.dictation.empty.back"]()}
					/>
				}
			>
				<Empty className="surface-card">
					<EmptyTitle>{m["videos.dictation.attempt.loadFailed"]()}</EmptyTitle>
					<SubmitButton
						pending={attempt.isFetching}
						onClick={() => void attempt.refetch()}
					>
						{m["common.actions.retry"]()}
					</SubmitButton>
				</Empty>
			</PageLayout>
		);
	}
	return (
		<DictationWorkspace video={video} initialAttempt={attempt.data ?? null} />
	);
}

function DictationWorkspace({
	video,
	initialAttempt,
}: {
	video: VideoExerciseResponse;
	initialAttempt: VideoAttemptResponse | null;
}) {
	const playerRef = useRef<YouTubePlayerRef>(null);
	const submittedSounds = useRef(new Set<string>());
	const [playing, setPlaying] = useState(false);
	const [rates, setRates] = useState(DICTATION_SPEEDS);

	const [settings, setSettings] = dictationPreferences.usePreferences();
	const { showMedia, showTranscript, autoPause, speed } = settings;
	const isPlaying = showMedia && playing;
	const [followIndex, setFollowIndex] = useState<number | null>(null);
	const setShowMedia = (update: (value: boolean) => boolean) =>
		setSettings({ showMedia: update(showMedia) });
	const setShowTranscript = (update: (value: boolean) => boolean) =>
		setSettings({ showTranscript: update(showTranscript) });
	const setAutoPause = (value: boolean) => {
		setSettings({ autoPause: value });
		if (value) setFollowIndex(null);
	};
	const [toolsOpen, setToolsOpen] = useState<"settings" | "shortcuts" | null>(
		null,
	);
	useEffect(() => {
		playerRef.current?.setSpeed(speed);
	}, [speed]);

	const {
		activeIndex,
		lines: transcripts,
		level,
		switchLevel,
		hasCompletedProgress,
		finished,
		score,
		restart,
		setActiveIndex,
		practice,
		setPractice,
		completedCount,
		isSaving,
		saveFailed,
		retrySave,
	} = useDictationAttempt(video, initialAttempt, settings.dictationLevel);

	const crumbs: CrumbItem[] = [
		{ label: m["nav.item.videos"](), to: APP_ROUTES.VIDEOS.LIST },
		...(video.category
			? [
					{
						label: video.category.name,
						to: APP_ROUTES.VIDEOS.CATEGORY,
						params: { categorySlug: video.category.slug },
					},
				]
			: []),
		{ label: video.title },
	];
	useBreadcrumbs(crumbs);

	if (transcripts.length === 0) {
		return (
			<PageLayout
				action={
					<BackButton
						to={APP_ROUTES.VIDEOS.LIST}
						label={m["videos.dictation.empty.back"]()}
					/>
				}
			>
				<Empty className="surface-card items-center text-center">
					<MoMascot variant="confused" size={72} />
					<EmptyHeader>
						<EmptyTitle>{m["videos.dictation.empty.title"]()}</EmptyTitle>
						<EmptyDescription>
							{m["videos.dictation.empty.body"]()}
						</EmptyDescription>
					</EmptyHeader>
				</Empty>
			</PageLayout>
		);
	}

	const displayIndex =
		!autoPause && followIndex !== null ? followIndex : activeIndex;
	const currentLine = transcripts[displayIndex] ?? transcripts[0];
	const currentPractice = practice[currentLine.id] ?? EMPTY_PRACTICE;
	const currentCheck = checkDictation(
		currentLine.content,
		currentPractice.draft,
		level,
		currentPractice.answers,
		currentPractice.revealed,
	);
	const progress = (completedCount / transcripts.length) * 100;
	const updatePractice = (next: LinePractice) => {
		if (currentPractice.completed) return;
		setPractice((previous) => ({
			...previous,
			[currentLine.id]: next,
		}));
		if (
			next.completed &&
			settings.soundFeedback &&
			!submittedSounds.current.has(currentLine.id)
		) {
			submittedSounds.current.add(currentLine.id);
			playDictationFeedback(Boolean(next.revealAll || next.revealed.length));
		}
	};
	const updateAnswer = (answer: Pick<LinePractice, "draft" | "answers">) => {
		const completed =
			settings.showCorrect &&
			checkDictation(
				currentLine.content,
				answer.draft,
				level,
				answer.answers,
				currentPractice.revealed,
			).complete;
		updatePractice({ ...currentPractice, ...answer, completed });
	};
	const handleCheck = () => {
		if (currentPractice.completed) return true;
		if (!currentCheck.complete) return false;
		updatePractice({ ...currentPractice, completed: true });
		return true;
	};
	const revealAll = () => {
		const remaining = currentCheck.slots.filter(
			(slot) => slot.blankIndex !== undefined && slot.status !== "correct",
		);
		updatePractice({
			...currentPractice,
			revealed: [
				...new Set([
					...currentPractice.revealed,
					...remaining.map((slot) => slot.position),
				]),
			],
			revealAll: true,
			completed: true,
		});
	};
	const youtubeId = extractYouTubeId(video.videoUrl);

	const handlePlayerReady = () => {
		const supported = playerRef.current?.getAvailableRates() ?? [];
		const available = DICTATION_SPEEDS.filter((rate) =>
			supported.includes(rate),
		);
		setRates(available.length ? available : [1]);
		playerRef.current?.setSpeed(available.includes(speed) ? speed : 1);
		playerRef.current?.seekTo(currentLine.startTimestamp);
	};

	const selectLine = (newIndex: number) => {
		setFollowIndex(null);
		setActiveIndex(newIndex);
		const targetLine = transcripts[newIndex];
		if (targetLine) {
			if (autoPause) {
				playerRef.current?.playSegment(
					targetLine.startTimestamp,
					targetLine.endTimestamp,
				);
			} else {
				playerRef.current?.playSegment(targetLine.startTimestamp);
			}
		}
	};

	const handleNextSentence = () => {
		if (displayIndex < transcripts.length - 1) {
			selectLine(displayIndex + 1);
		}
	};

	const handlePrevSentence = () => {
		if (displayIndex > 0) {
			selectLine(displayIndex - 1);
		}
	};

	const handlePlaySentence = () => {
		if (isPlaying) {
			playerRef.current?.pause();
			return;
		}
		if (!autoPause) {
			playerRef.current?.play();
			return;
		}
		const current = playerRef.current?.getCurrentTime() ?? 0;
		if (
			current >= currentLine.endTimestamp - 0.1 ||
			current < currentLine.startTimestamp
		) {
			playerRef.current?.playSegment(
				currentLine.startTimestamp,
				currentLine.endTimestamp,
			);
			return;
		}
		playerRef.current?.playSegment(current, currentLine.endTimestamp);
	};

	const handleReplaySentence = () => {
		if (!currentLine) return;
		if (autoPause) {
			playerRef.current?.playSegment(
				currentLine.startTimestamp,
				currentLine.endTimestamp,
			);
		} else {
			playerRef.current?.playSegment(currentLine.startTimestamp);
		}
	};

	const handleTimeUpdate = (t: number) => {
		if (!autoPause) {
			const matched = findTranscriptIndexAt(transcripts, t);
			if (matched !== null && matched !== followIndex) {
				setFollowIndex(matched);
			}
		}
	};

	const effectiveSpeed = rates.includes(speed) ? speed : 1;

	const layout =
		showMedia && showTranscript
			? GRID.both
			: showMedia
				? GRID.media
				: showTranscript
					? GRID.transcript
					: GRID.none;

	return (
		<PageLayout
			action={
				<BackButton
					to={APP_ROUTES.VIDEOS.LIST}
					label={m["videos.dictation.empty.back"]()}
				/>
			}
		>
			{finished ? (
				<div className="surface-card flex flex-wrap items-center gap-3 p-3">
					<output>
						{score == null
							? m["videos.dictation.review.noScore"]()
							: m["videos.dictation.review.finalScore"]({ score })}
					</output>
					<span>
						{m["videos.dictation.review.hintCount"]({
							count: Object.values(practice).reduce(
								(total, state) => total + state.revealed.length,
								0,
							),
						})}
					</span>
					<Button
						type="button"
						variant="outline"
						onClick={() => {
							restart(settings.dictationLevel);
							submittedSounds.current.clear();
							playerRef.current?.pause();
							playerRef.current?.seekTo(transcripts[0].startTimestamp);
						}}
					>
						{m["videos.dictation.review.restart"]()}
					</Button>
				</div>
			) : null}
			{saveFailed ? (
				<div className="flex flex-wrap items-center justify-end gap-2">
					<span role="alert">{m["videos.dictation.attempt.saveFailed"]()}</span>
					<SubmitButton pending={isSaving} onClick={retrySave}>
						{m["common.actions.retry"]()}
					</SubmitButton>
				</div>
			) : null}
			<div className="flex flex-wrap items-center justify-end gap-2">
				<output className="text-sm text-muted-foreground">
					{isSaving ? m["videos.dictation.attempt.saving"]() : null}
				</output>
				<BookmarkButton videoExerciseId={video.id} />
				<Button
					type="button"
					variant="outline"
					aria-pressed={!showMedia}
					onClick={() => {
						setPlaying(false);
						setShowMedia((value) => !value);
					}}
					className="btn btn-outline"
				>
					{showMedia ? (
						<EyeOff data-icon="inline-start" />
					) : (
						<Eye data-icon="inline-start" />
					)}
					{showMedia
						? m["videos.dictation.toolbar.hideMedia"]()
						: m["videos.dictation.toolbar.showMedia"]()}
				</Button>
				<Button
					type="button"
					variant="outline"
					aria-pressed={!showTranscript}
					onClick={() => setShowTranscript((value) => !value)}
					className="btn btn-outline"
				>
					{showTranscript ? (
						<EyeOff data-icon="inline-start" />
					) : (
						<Eye data-icon="inline-start" />
					)}
					{showTranscript
						? m["videos.dictation.toolbar.hideTranscript"]()
						: m["videos.dictation.toolbar.showTranscript"]()}
				</Button>
			</div>

			<SelectionActions
				resolveStoredTranslation={(raw) =>
					video.transcripts?.find((line) => line.content === raw)?.vietnamese ??
					null
				}
			>
				<div className={cn("grid items-start gap-3", layout)}>
					{showMedia ? (
						<VideoPanel
							video={video}
							youtubeId={youtubeId}
							playerRef={playerRef}
							activeSegment={
								autoPause && currentLine
									? {
											start: currentLine.startTimestamp,
											end: currentLine.endTimestamp,
										}
									: null
							}
							autoPause={autoPause}
							onAutoPauseChange={setAutoPause}
							onPlayerReady={handlePlayerReady}
							onTimeUpdate={handleTimeUpdate}
							onStart={handlePlaySentence}
							onReplay={handleReplaySentence}
							onPlayingChange={setPlaying}
							onRateChange={(rate) => {
								if (DICTATION_SPEEDS.includes(rate))
									setSettings({ speed: rate });
							}}
							isPlaying={isPlaying}
						/>
					) : null}

					<DictationPanel
						key={`${currentLine.id}:${level}`}
						slots={currentCheck.slots}
						{...currentPractice}
						level={level}
						hasCompletedProgress={hasCompletedProgress}
						finished={finished}
						onLevel={(nextLevel) => {
							setSettings({ dictationLevel: nextLevel });
							switchLevel(nextLevel);
						}}
						showCorrect={settings.showCorrect}
						isPlaying={isPlaying}
						onDraftChange={(draft) => updateAnswer({ draft })}
						onAnswers={(answers) => updateAnswer({ draft: "", answers })}
						onCheck={handleCheck}
						onRevealAll={revealAll}
						onReveal={(positions) => {
							const nextRevealed = [
								...new Set([...currentPractice.revealed, ...positions]),
							];
							const completed =
								settings.showCorrect &&
								checkDictation(
									currentLine.content,
									currentPractice.draft,
									level,
									currentPractice.answers,
									nextRevealed,
								).complete;
							updatePractice({
								...currentPractice,
								revealed: nextRevealed,
								completed,
							});
						}}
						speed={effectiveSpeed}
						rates={rates}
						onPrev={displayIndex > 0 ? handlePrevSentence : undefined}
						onNextSentence={
							displayIndex < transcripts.length - 1
								? handleNextSentence
								: undefined
						}
						onPlaySentence={handlePlaySentence}
						onReplaySentence={handleReplaySentence}
						onSpeed={(rate) => setSettings({ speed: rate })}
						onSettings={() => setToolsOpen("settings")}
						onShortcuts={() => setToolsOpen("shortcuts")}
					>
						{currentPractice.completed ? (
							<DictationNotes
								line={currentLine}
								translation={settings.showTranslation}
								phonetic={settings.showPhonetic}
							/>
						) : null}
					</DictationPanel>

					{showTranscript ? (
						<TranscriptPanel
							transcripts={transcripts}
							activeIndex={displayIndex}
							progress={progress}
							onSelect={selectLine}
							dictationStatus={(id) => ({
								submitted: practice[id]?.completed ?? false,
								earned: practice[id]?.earned,
								total: practice[id]?.total,
							})}
						/>
					) : null}
				</div>
			</SelectionActions>

			<PracticeToolsDialogs
				mode="dictation"
				open={toolsOpen}
				onOpenChange={setToolsOpen}
				settings={settings}
				onChange={setSettings}
				onReset={dictationPreferences.reset}
				rates={rates}
			/>
		</PageLayout>
	);
}
