import { useAuth } from "@clerk/tanstack-react-start";
import type {
	Activity,
	ActivityState,
	AttemptProgress,
	CheckedQuestion,
	CheckResult,
	LessonDetail,
	SpeakingPartState,
	WritingScoreResponse,
} from "@engflex/contracts";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { createFileRoute, notFound, useNavigate } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { toast } from "sonner";
import { APP_ROUTES } from "#/app/app-route";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { LanguagePicker } from "#/components/common/language-picker";
import { PageSplit } from "#/components/common/page-layout";
import { SubmitButton } from "#/components/common/submit-button";
import { CheckQuestionPanel } from "#/features/lessons/components/check-question-panel";
import { ListeningBriefCard } from "#/features/lessons/components/listening/listening-brief-card";
import { PartShell } from "#/features/lessons/components/part-shell";
import { PassagePanel } from "#/features/lessons/components/reading/passage-panel";
import { MinimalPairsCard } from "#/features/lessons/components/speaking/minimal-pairs-card";
import { SpeakingActivity } from "#/features/lessons/components/speaking/read-aloud-card";
import { ModelAnswerCard } from "#/features/lessons/components/writing/model-answer-card";
import { ScoreCard } from "#/features/lessons/components/writing/score-card";
import { WritingEditorCard } from "#/features/lessons/components/writing/writing-editor-card";
import { WritingPromptBanner } from "#/features/lessons/components/writing/writing-prompt-banner";
import { WritingTryHistory } from "#/features/lessons/components/writing/writing-try-history";
import { PART_META } from "#/features/lessons/parts";
import {
	lessonDetailBySlugQueryOptions,
	lessonKeys,
	openAttemptQueryOptions,
	useCheckAnswer,
	useLessonDetailBySlug,
	useRedactWriting,
	useSaveActivityState,
	useSaveCurrentActivity,
	useScoreWriting,
	useStartLessonAttempt,
	useWritingState,
} from "#/features/lessons/queries";
import {
	completePart,
	getFirstIncompleteActivity,
	partNumbersFor,
} from "#/features/lessons/store";
import { SelectionActions } from "#/features/selection/selection-actions";
import {
	useExplanationLanguage,
	useExplanationLanguageValue,
} from "#/hooks/use-explanation-language";
import { ApiError } from "#/lib/api/api";
import {
	languageDisplayName,
	languageNameEnglish,
} from "#/lib/language/language-label";
import { loadOr404 } from "#/lib/router/route-loader";
import { m } from "#/paraglide/messages";

export const Route = createFileRoute("/_app/lessons/$slug/practice")({
	loader: async ({ context: { queryClient }, params: { slug } }) => {
		const detail = await loadOr404(
			queryClient,
			lessonDetailBySlugQueryOptions(slug),
		);
		if (detail.activities.length === 0) throw notFound();
	},
	component: PracticePage,
});

function PracticePage() {
	const { slug } = Route.useParams();
	const detailQuery = useLessonDetailBySlug(slug);

	if (detailQuery.isPending) return null;
	// A failed fetch is an error, not a missing lesson (see loader above:
	// genuine 404s and empty lessons never reach the component).
	if (detailQuery.isError) throw detailQuery.error;
	const detail = detailQuery.data;
	if (!detail) return null;

	return <PracticeInner key={detail.id} slug={slug} detail={detail} />;
}

/** Rehydrated per-question state for one checkable activity. */
interface QuestionSeed {
	answers: Record<number, string>;
	results: Record<number, CheckResult>;
}

function toQuestionSeed(list: CheckedQuestion[]): QuestionSeed {
	const answers: Record<number, string> = {};
	const results: Record<number, CheckResult> = {};
	for (const item of list) {
		answers[item.index] = item.key;
		results[item.index] = {
			correct: item.correct,
			correctKey: item.correctKey,
			explanation: item.explanation,
		};
	}
	return { answers, results };
}

function buildQuestionSeeds(
	progress: AttemptProgress,
): Record<string, QuestionSeed> {
	const seeds: Record<string, QuestionSeed> = {};
	for (const [activityId, list] of Object.entries(progress.checks)) {
		seeds[activityId] = toQuestionSeed(list);
	}
	return seeds;
}

/** Every part with a recorded server entry counts complete — the server's
 *  own finalize rule (any attached part covers it), so writing and speaking
 *  rehydrate too. Mid-activity answers still restore via `checks`. */
function markCompleteParts(
	lessonId: string,
	activities: Activity[],
	progress: AttemptProgress,
) {
	const completed = new Set(progress.completedParts ?? []);
	for (const activity of activities) {
		if (completed.has(activity.id)) {
			completePart(lessonId, activity.partNumber, activities.length);
		}
	}
}

function PracticeInner({
	slug,
	detail,
}: {
	slug: string;
	detail: LessonDetail;
}) {
	// lessonId below is the unit id: the store stays id-keyed, the slug is URL-only.
	const lessonId = detail.id;
	useBreadcrumbs([
		{ label: m["nav.item.lessons"](), to: APP_ROUTES.LESSONS.LIST },
		{ label: detail.title },
	]);
	const fallback = detail.activities[0];
	if (!fallback) throw new Error("practice: lesson has no activities");

	// Always-on refresh guard: browsers show their own generic prompt text,
	// so no message key exists for it. Cleanup detaches it on unmount so the
	// prompt never leaks onto other pages.
	useEffect(() => {
		const handler = (event: BeforeUnloadEvent) => {
			event.preventDefault();
		};
		window.addEventListener("beforeunload", handler);
		return () => window.removeEventListener("beforeunload", handler);
	}, []);

	const { isLoaded } = useAuth();
	// Read-only mount: the run is opened by the entry click (LessonHeader /
	// ActivityRow) or the fallback card below. Remounts are pure reads by
	// construction — no once-guards, no writes.
	// `enabled: isLoaded` prevents doomed fail-fast fetches: inside Clerk's
	// loading window getToken() yields null, so the request is a guaranteed
	// 401 and retry can only burn time on it — including seconds of SSR burn
	// on hard loads. In-flight token dips are covered by the
	// retry-except-404 in the query options instead.

	const { asking, withLanguage, confirm, dismiss, reopen } =
		useExplanationLanguage("writing");
	const openQuery = useQuery({
		...openAttemptQueryOptions(lessonId),
		enabled: isLoaded,
	});
	// A 404 means the run closed (or never opened). React Query keeps the
	// last data on a failed refetch, so the stale in-progress attempt has to
	// be dropped explicitly — otherwise checks hit the closed run and 409.
	const openRunClosed =
		openQuery.isError &&
		openQuery.error instanceof ApiError &&
		openQuery.error.status === 404;
	const [startedId, setStartedId] = useState<string | null>(null);
	const progress = openRunClosed ? null : (openQuery.data ?? null);
	const attemptId = startedId ?? progress?.attempt.id ?? null;
	const seeds = progress ? buildQuestionSeeds(progress) : {};
	useEffect(() => {
		if (progress) markCompleteParts(lessonId, detail.activities, progress);
	}, [progress, lessonId, detail]);

	const [pickedActivityId, setPickedActivityId] = useState<string | null>(null);
	const saveCurrent = useSaveCurrentActivity(lessonId);
	const resumeActivity = progress?.currentActivityId
		? detail.activities.find(
				(activity) => activity.id === progress.currentActivityId,
			)
		: undefined;
	const firstIncomplete = getFirstIncompleteActivity(
		lessonId,
		detail.activities,
		progress ? partNumbersFor(detail.activities, progress.completedParts) : [],
	);
	const currentActivityId: string =
		pickedActivityId ??
		resumeActivity?.id ??
		firstIncomplete?.id ??
		fallback.id;

	function selectActivity(activityId: string) {
		setPickedActivityId(activityId);
		const next = detail.activities.find(
			(activity) => activity.id === activityId,
		);
		if (next && attemptId) {
			saveCurrent.mutate({
				attemptId,
				activityId: next.id,
				partNumber: next.partNumber,
			});
		}
	}

	const activity = detail.activities.find(
		(item) => item.id === currentActivityId,
	);
	if (!activity)
		throw new Error(`practice: no activity for id ${currentActivityId}`);

	if (attemptId === null && !openQuery.isPending) {
		return (
			<PartShell
				lessonId={lessonId}
				detail={detail}
				activityId={currentActivityId}
				onSelect={selectActivity}
			>
				<NoOpenRunCard
					lessonId={lessonId}
					onStarted={(id) => {
						setStartedId(id);
						setPickedActivityId(null);
						void openQuery.refetch();
					}}
				/>
			</PartShell>
		);
	}

	return (
		<SelectionActions source={{ type: "lesson", id: lessonId }}>
			<PartShell
				lessonId={lessonId}
				detail={detail}
				activityId={currentActivityId}
				onSelect={selectActivity}
				headerExtra={
					<LanguagePicker
						open={asking}
						onOpenChange={(next) => {
							if (next) reopen();
							else dismiss();
						}}
						onConfirm={confirm}
					/>
				}
			>
				{activity.type === "reading" &&
				activity?.reading &&
				attemptId !== null ? (
					<ReadingActivity
						key={`${activity.id}:${attemptId}`}
						lessonId={lessonId}
						slug={slug}
						activity={activity}
						activities={detail.activities}
						onAdvance={selectActivity}
						attemptId={attemptId}
						seed={seeds[activity.id] ?? { answers: {}, results: {} }}
						activityState={progress?.activityStates?.[activity.id]}
					/>
				) : null}
				{activity.type === "listening" &&
				activity?.listening &&
				attemptId !== null ? (
					<ListeningActivity
						key={`${activity.id}:${attemptId}`}
						lessonId={lessonId}
						slug={slug}
						activity={activity}
						activities={detail.activities}
						onAdvance={selectActivity}
						attemptId={attemptId}
						seed={seeds[activity.id] ?? { answers: {}, results: {} }}
						activityState={progress?.activityStates?.[activity.id]}
					/>
				) : null}
				{activity.type === "writing" && activity?.writing ? (
					<WritingActivity
						key={`${activity.id}:${attemptId ?? "none"}`}
						withLanguage={withLanguage}
						lessonId={lessonId}
						slug={slug}
						activity={activity}
						activities={detail.activities}
						onAdvance={selectActivity}
						attemptId={attemptId}
						activityState={progress?.activityStates?.[activity.id]}
					/>
				) : null}
				{activity.type === "speaking" && activity?.speaking ? (
					<SpeakingBranch
						key={`${activity.id}:${attemptId}`}
						lessonId={lessonId}
						slug={slug}
						activity={activity}
						activities={detail.activities}
						onAdvance={selectActivity}
						attemptId={attemptId}
						activityState={progress?.activityStates?.[activity.id]}
						speakingState={progress?.speaking?.[activity.id]}
					/>
				) : null}
			</PartShell>
		</SelectionActions>
	);
}

function pendingAnswersToSeed(
	state: ActivityState | undefined,
): Record<number, string> {
	const out: Record<number, string> = {};
	for (const [key, value] of Object.entries(state?.answers ?? {})) {
		const index = Number(key);
		if (Number.isInteger(index)) out[index] = value;
	}
	return out;
}

/** Shared per-question check state: answers + locked results by index. The
 *  activity mounts only once the run (and therefore the seed) exists, so
 *  plain `useState` initializers do the whole job — no sync effect. */
function useCheckedQuestions(
	lessonId: string,
	activity: Activity,
	attemptId: string | null,
	seed: QuestionSeed,
	activityState: ActivityState | undefined,
) {
	const total =
		activity.reading?.questions.length ??
		activity.listening?.questions.length ??
		0;
	const initialAnswers = {
		...pendingAnswersToSeed(activityState),
		...seed.answers,
	};
	const [index, setIndex] = useState(() => {
		const saved = activityState?.questionIndex;
		const initial = saved ?? firstUnanswered(seed, activity);
		return Math.max(0, Math.min(initial, total - 1));
	});
	const [answers, setAnswers] = useState(initialAnswers);
	const [results, setResults] = useState(seed.results);
	const check = useCheckAnswer(lessonId);
	const save = useSaveActivityState(lessonId);
	const queryClient = useQueryClient();

	function firstUnanswered(seed: QuestionSeed, activity: Activity): number {
		const count =
			activity.reading?.questions.length ??
			activity.listening?.questions.length ??
			0;
		let target = 0;
		while (target < count && seed.results[target] !== undefined) target++;
		return Math.max(0, Math.min(target, count - 1));
	}

	function persist(nextIndex: number, nextAnswers: Record<number, string>) {
		if (!attemptId) return;
		const state = {
			questionIndex: nextIndex,
			answers: Object.fromEntries(
				Object.entries(nextAnswers).map(([key, value]) => [String(key), value]),
			),
		};
		save.mutate({ activityId: activity.id, attemptId, state });
	}

	function select(key: string) {
		const next = { ...answers, [index]: key };
		setAnswers(next);
		persist(index, next);
	}

	function goTo(nextIndex: number) {
		const clamped = Math.max(0, Math.min(nextIndex, total - 1));
		setIndex(clamped);
		persist(clamped, answers);
	}

	function handleCheck() {
		if (!attemptId) return;
		const key = answers[index];
		if (key === undefined || results[index] !== undefined || check.isPending)
			return;
		check.mutate(
			{ activityId: activity.id, attemptId, questionIndex: index, key },
			{
				onSuccess: (result) => {
					setResults((current) => ({ ...current, [index]: result }));
				},
				onError: (error) => {
					// Closed run: the learner's page still holds a completed
					// attempt (stale open-run cache). Refetching flips the page
					// to the start-a-new-run card instead of letting every check
					// retry into another 409.
					if (error instanceof ApiError && error.status === 409) {
						toast.error(m["lessons.attempt.closed"]());
						void queryClient.invalidateQueries({
							queryKey: lessonKeys.openAttempt(lessonId),
						});
						return;
					}
					toast.error(m["lessons.check.failed"]());
				},
			},
		);
	}

	return {
		index,
		answers,
		results,
		pending: check.isPending,
		select,
		goTo,
		handleCheck,
	};
}

function useContinue(
	lessonId: string,
	slug: string,
	attemptId: string | null,
	activity: Activity,
	activities: Activity[],
	onAdvance: (activityId: string) => void,
) {
	const navigate = useNavigate();
	const index = activities.findIndex((item) => item.id === activity.id);
	const next = index >= 0 ? activities[index + 1] : undefined;
	const continueLabel = next
		? m["lessons.step.continueTo"]({ part: PART_META[next.type].label() })
		: m["lessons.step.finishLesson"]();

	function handleContinue() {
		completePart(lessonId, activity.partNumber, activities.length);
		if (next) {
			onAdvance(next.id);
			return;
		}
		if (attemptId) {
			navigate({
				to: APP_ROUTES.LESSONS.SUMMARY_ATTEMPT,
				params: { slug, attemptId },
			});
			return;
		}
		navigate({ to: APP_ROUTES.LESSONS.SUMMARY, params: { slug } });
	}

	return { continueLabel, handleContinue };
}

function NoOpenRunCard({
	lessonId,
	onStarted,
}: {
	lessonId: string;
	onStarted: (id: string) => void;
}) {
	const start = useStartLessonAttempt();
	return (
		<div className="surface-card flex flex-col items-start gap-3 p-5">
			<h2 className="text-lg font-bold text-foreground">
				{m["lessons.practice.noRunTitle"]()}
			</h2>
			<p className="text-[15px] font-medium text-muted-foreground">
				{m["lessons.practice.noRunBody"]()}
			</p>
			<SubmitButton
				type="button"
				className="btn btn-primary"
				pending={start.isPending}
				onClick={() =>
					start.mutate(lessonId, {
						onSuccess: (attempt) => onStarted(attempt.id),
						onError: () => {
							toast.error(m["lessons.attempt.failed"]());
						},
					})
				}
			>
				{m["lessons.practice.noRunAction"]()}
			</SubmitButton>
		</div>
	);
}

function ReadingActivity({
	lessonId,
	slug,
	activity,
	activities,
	onAdvance,
	attemptId,
	seed,
	activityState,
}: {
	lessonId: string;
	slug: string;
	activity: Activity;
	activities: Activity[];
	onAdvance: (activityId: string) => void;
	attemptId: string | null;
	seed: QuestionSeed;
	activityState: ActivityState | undefined;
}) {
	const payload = activity.reading;
	const checked = useCheckedQuestions(
		lessonId,
		activity,
		attemptId,
		seed,
		activityState,
	);
	const { handleContinue } = useContinue(
		lessonId,
		slug,
		attemptId,
		activity,
		activities,
		onAdvance,
	);

	if (!payload) throw new Error("practice: activity payload missing");
	const question = payload.questions[checked.index];
	if (!question)
		throw new Error(`practice: question index ${checked.index} out of range`);
	const isLast = checked.index === payload.questions.length - 1;

	return (
		<PageSplit
			main={
				<PassagePanel
					kicker={PART_META.reading.label()}
					title={activity.title}
					passage={payload.text}
				/>
			}
			aside={
				<CheckQuestionPanel
					question={question}
					questionNumber={checked.index + 1}
					totalQuestions={payload.questions.length}
					selectedKey={checked.answers[checked.index]}
					result={checked.results[checked.index]}
					onSelect={checked.select}
					onCheck={() => checked.handleCheck()}
					onPrev={() => checked.goTo(checked.index - 1)}
					onNext={() => checked.goTo(checked.index + 1)}
					isLast={isLast}
					onContinue={handleContinue}
					pending={checked.pending || attemptId === null}
				/>
			}
		/>
	);
}

function ListeningActivity({
	lessonId,
	slug,
	activity,
	activities,
	onAdvance,
	attemptId,
	seed,
	activityState,
}: {
	lessonId: string;
	slug: string;
	activity: Activity;
	activities: Activity[];
	onAdvance: (activityId: string) => void;
	attemptId: string | null;
	seed: QuestionSeed;
	activityState: ActivityState | undefined;
}) {
	const payload = activity.listening;
	const checked = useCheckedQuestions(
		lessonId,
		activity,
		attemptId,
		seed,
		activityState,
	);
	const { handleContinue } = useContinue(
		lessonId,
		slug,
		attemptId,
		activity,
		activities,
		onAdvance,
	);

	if (!payload) throw new Error("practice: activity payload missing");
	const question = payload.questions[checked.index];
	if (!question)
		throw new Error(`practice: question index ${checked.index} out of range`);
	const isLast = checked.index === payload.questions.length - 1;

	return (
		<PageSplit
			main={
				<ListeningBriefCard
					title={activity.title}
					description={activity.description}
					audioUrl={payload.audioUrl}
					transcript={payload.transcript}
					revealed={checked.results[checked.index] !== undefined}
				/>
			}
			aside={
				<CheckQuestionPanel
					question={question}
					questionNumber={checked.index + 1}
					totalQuestions={payload.questions.length}
					selectedKey={checked.answers[checked.index]}
					result={checked.results[checked.index]}
					onSelect={checked.select}
					onCheck={() => checked.handleCheck()}
					onPrev={() => checked.goTo(checked.index - 1)}
					onNext={() => checked.goTo(checked.index + 1)}
					isLast={isLast}
					onContinue={handleContinue}
					pending={checked.pending || attemptId === null}
				/>
			}
		/>
	);
}

function WritingActivity({
	withLanguage,
	lessonId,
	slug,
	activity,
	activities,
	onAdvance,
	attemptId,
	activityState,
}: {
	withLanguage: (action: () => void) => void;
	lessonId: string;
	slug: string;
	activity: Activity;
	activities: Activity[];
	onAdvance: (activityId: string) => void;
	attemptId: string | null;
	activityState: ActivityState | undefined;
}) {
	const payload = activity.writing;
	const score = useScoreWriting(lessonId);
	const redact = useRedactWriting();
	const saveState = useSaveActivityState(lessonId);
	const queryClient = useQueryClient();
	const stateQuery = useWritingState(activity.id, attemptId);
	const currentLanguageCode = useExplanationLanguageValue();
	const currentLanguage = languageDisplayName(currentLanguageCode);
	const currentLanguageName = languageNameEnglish(currentLanguageCode);
	// Server state seeds the draft and the cards; local overrides win only
	// after the learner types, submits or deletes. That keeps a late query
	// response from clobbering an in-progress edit without a sync effect.
	// Precedence: local draft → open-run server draft (even "") → scored text.
	const [draft, setDraft] = useState<string | null>(null);
	const [sessionResult, setSessionResult] = useState<
		WritingScoreResponse | null | undefined
	>(undefined);
	const [sessionStored, setSessionStored] = useState<boolean | null>(null);
	const hydrated = stateQuery.data ?? null;
	const text = draft ?? activityState?.draft ?? hydrated?.text ?? "";
	const result =
		sessionResult !== undefined ? sessionResult : (hydrated?.latest ?? null);
	const tries = hydrated?.tries ?? [];
	const hasStoredText = sessionStored ?? Boolean(hydrated?.text);

	useEffect(() => {
		if (draft === null || !attemptId || result !== null || score.isPending)
			return;
		const timer = window.setTimeout(() => {
			saveState.mutate({
				activityId: activity.id,
				attemptId,
				state: { draft },
			});
		}, 700);
		return () => window.clearTimeout(timer);
	}, [
		draft,
		attemptId,
		activity.id,
		result,
		score.isPending,
		saveState.mutate,
	]);

	// The first Check writing on this browser picks the explanation language
	// first; later submits run straight through.
	function handleSubmit() {
		if (!attemptId || score.isPending) return;
		withLanguage(() =>
			score.mutate(
				{ activityId: activity.id, attemptId, text },
				{
					onSuccess: (value) => {
						setSessionResult(value);
						setSessionStored(true);
						saveState.mutate({
							activityId: activity.id,
							attemptId,
							state: {},
						});
					},
					onError: () => {
						toast.error(m["lessons.writing.score.failed"]());
					},
				},
			),
		);
	}

	function handleDelete() {
		if (!attemptId || redact.isPending) return;
		redact.mutate(attemptId, {
			onSuccess: () => {
				// The server receipt is gone; clear the local copy and let the
				// learner start a fresh response rather than resurrect it.
				setDraft("");
				setSessionResult(null);
				setSessionStored(false);
				saveState.mutate({
					activityId: activity.id,
					attemptId,
					state: {},
				});
				toast.success(m["lessons.writing.textDeleted"]());
				// Archived rows lose their draft text too, so refresh them.
				void queryClient.invalidateQueries({
					queryKey: lessonKeys.writingState(activity.id, attemptId),
				});
			},
			onError: () => toast.error(m["lessons.writing.deleteFailed"]()),
		});
	}
	const { continueLabel, handleContinue } = useContinue(
		lessonId,
		slug,
		attemptId,
		activity,
		activities,
		onAdvance,
	);
	const partCount = activities.length;

	if (!payload) throw new Error("practice: writing payload missing");

	return (
		<PageSplit
			main={
				<div className="flex flex-col gap-4">
					<WritingPromptBanner
						partNumber={activity.partNumber}
						partCount={partCount}
						task={payload.task}
						instructions={payload.instructions}
						stimulus={payload.stimulus}
						minWords={payload.minWords}
						maxWords={payload.maxWords}
					/>
					{result ? (
						<ModelAnswerCard
							modelAnswer={payload.modelAnswer}
							checklist={payload.checklist}
						/>
					) : null}
				</div>
			}
			aside={
				<div className="flex flex-col gap-4">
					<WritingEditorCard
						value={text}
						onChange={(next) => {
							setDraft(next);
							if (result !== null) setSessionResult(null);
						}}
						maxWords={payload.maxWords}
						onClear={() => {
							setDraft("");
							setSessionResult(null);
						}}
						onDelete={handleDelete}
						hasStoredText={hasStoredText}
						deletePending={redact.isPending}
						onSubmit={handleSubmit}
						onRevise={() => setSessionResult(null)}
						submitted={result !== null || score.isPending}
						pending={score.isPending}
					/>
					{result ? (
						<ScoreCard
							score={result}
							continueLabel={continueLabel}
							onContinue={handleContinue}
							currentLanguage={currentLanguage}
							currentLanguageName={currentLanguageName}
							onRegenerate={handleSubmit}
							regenerating={score.isPending}
						/>
					) : null}
					<WritingTryHistory tries={tries} />
				</div>
			}
		/>
	);
}

function SpeakingBranch({
	lessonId,
	slug,
	activity,
	activities,
	onAdvance,
	attemptId,
	activityState,
	speakingState,
}: {
	lessonId: string;
	slug: string;
	activity: Activity;
	activities: Activity[];
	onAdvance: (activityId: string) => void;
	attemptId: string | null;
	activityState: ActivityState | undefined;
	speakingState: SpeakingPartState | undefined;
}) {
	const { handleContinue } = useContinue(
		lessonId,
		slug,
		attemptId,
		activity,
		activities,
		onAdvance,
	);

	function handleComplete() {
		handleContinue();
	}

	return (
		<div className="flex flex-col gap-4">
			<SpeakingActivity
				lessonId={lessonId}
				activity={activity}
				attemptId={attemptId}
				activityState={activityState}
				speakingState={speakingState}
				onComplete={handleComplete}
			/>
			<MinimalPairsCard />
		</div>
	);
}
