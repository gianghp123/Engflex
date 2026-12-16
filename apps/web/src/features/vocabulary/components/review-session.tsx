import type {
	ReviewCard,
	ReviewGrade,
	ReviewQueue,
	UserVocabularyState,
} from "@engflex/contracts";
import { useEffect, useState } from "react";
import { toast } from "sonner";
import { AudioButton } from "#/components/common/audio-button";
import { CardShell } from "#/components/common/card-shell";
import { Kbd } from "#/components/common/kbd";
import { QueryErrorCard } from "#/components/common/query-error-card";
import { Button } from "#/components/ui/button";
import { useVoicedSpan } from "#/features/vocabulary/articulation/use-voiced-span";
import { vocabAudioSrc } from "#/features/vocabulary/audio";
import { ArticulationPlate } from "#/features/vocabulary/components/articulation-plate";
import { ReviewEmptyState } from "#/features/vocabulary/components/review-empty-state";
import { ReviewGradeButtons } from "#/features/vocabulary/components/review-grade-buttons";
import { ReviewSummary } from "#/features/vocabulary/components/review-summary";
import { dueInMinutes } from "#/features/vocabulary/dates";
import {
	pickDefinition,
	useDefinitionLanguage,
} from "#/features/vocabulary/definition-language";
import {
	useReviewQueue,
	useReviewToday,
	useSubmitReview,
} from "#/features/vocabulary/queries";
import { ensureVocabularyAudio } from "#/features/vocabulary/service";
import { m } from "#/paraglide/messages";

/** A grade whose new due lands within this window re-enters the session
 *  (FSRS learning steps). The server is already committed; the local queue
 *  only reorders. */
const REQUEUE_MINUTES = 15;

const GRADE_BY_KEY: Record<string, ReviewGrade> = {
	"1": "again",
	"2": "hard",
	"3": "good",
	"4": "easy",
};

/** The review session's dispatch: pending/error frames, then the runner. */
export function ReviewSession() {
	const queue = useReviewQueue();
	const submit = useSubmitReview();

	if (queue.isError) {
		return (
			<QueryErrorCard
				title={m["vocabulary.hub.loadError"]()}
				onRetry={() => void queue.refetch()}
				pending={queue.isFetching}
			/>
		);
	}
	if (queue.isPending) {
		return (
			<CardShell
				pending
				skeleton={
					<div className="mx-auto flex w-full max-w-2xl flex-col gap-5 py-6">
						<div className="flex items-center justify-between">
							<div className="skeleton h-5 w-24" />
							<div className="skeleton h-5 w-16" />
						</div>
						<div className="flex flex-col items-center gap-4">
							<div className="skeleton h-10 w-52" />
							<div className="skeleton h-4 w-24" />
							<div className="skeleton h-40 w-64" />
							<div className="grid w-full grid-cols-2 gap-2 sm:grid-cols-4">
								{[0, 1, 2, 3].map((slot) => (
									<div key={slot} className="skeleton h-12 w-full" />
								))}
							</div>
						</div>
					</div>
				}
			/>
		);
	}
	return (
		<SessionRunner
			cards={queue.data.items}
			counts={queue.data.counts}
			submit={submit}
		/>
	);
}

type SessionCard = {
	item: NonNullable<ReviewCard["item"]>;
	userState: NonNullable<ReviewCard["userState"]>;
	previews: ReviewCard["previews"];
};

/**
 * The runner owns the whole session flow once a queue is in hand. All hooks
 * sit above the early returns (empty state, summary) so their order is
 * unconditional.
 */
function SessionRunner({
	cards: queueCards,
	counts: queueCounts,
	submit,
}: {
	cards: ReviewCard[];
	counts: { new: number; learning: number; review: number };
	submit: ReturnType<typeof useSubmitReview>;
}) {
	const definitionLanguage = useDefinitionLanguage();
	const [index, setIndex] = useState(0);
	/** A relearn selection seeds a scoped session: those cards replace the
	 *  daily queue's payload for the rest of this mount. Null means the
	 *  mount-time queue is what is being served. */
	const [scoped, setScoped] = useState<{
		cards: ReviewCard[];
		counts: { new: number; learning: number; review: number };
	} | null>(null);
	const sessionCards = scoped?.cards ?? queueCards;
	const sessionCounts = scoped?.counts ?? queueCounts;
	/** The remaining trio, Anki-style: seeded from the server (learning
	 *  steps due later today already count red) and updated per grade —
	 *  the graded card leaves its old bucket; a learning step puts it
	 *  straight back into red, a same-day review due goes to green. */
	const [counts, setCounts] = useState(sessionCounts);
	// A new session seed (a fresh queue payload or a relearn selection) is
	// server truth: re-seed the trio, or a stale seed grades into negative
	// counts. Mid-session the seed never changes, so live per-grade updates
	// are untouched.
	useEffect(() => {
		setCounts(sessionCounts);
	}, [sessionCounts]);
	/** Re-serve occurrences: one per short learning-step due, in order. */
	const [requeued, setRequeued] = useState<string[]>([]);
	/** Latest known state per item id (the grade response's new state). */
	const [gradedStates, setGradedStates] = useState<
		Map<string, UserVocabularyState>
	>(new Map());
	const [tally, setTally] = useState<Partial<Record<ReviewGrade, number>>>({});
	/** Recall gate: the definition stays hidden until the learner has tried
	 *  to recall, and the grade buttons only appear after the reveal —
	 *  grading before recall is not a grade. */
	const [revealed, setRevealed] = useState(false);
	const [playId, setPlayId] = useState(0);

	/** Served cards: the queue's order, then re-queue occurrences appended
	 *  (content from the original entry, state from the grade response). */
	const cards: SessionCard[] = [
		...sessionCards.map((card) => ({
			item: card.item as NonNullable<ReviewCard["item"]>,
			userState: card.userState as NonNullable<ReviewCard["userState"]>,
			previews: card.previews,
		})),
		...requeued.flatMap((id) => {
			const found = sessionCards.find((card) => card.item?.id === id);
			if (!found?.item) return [];
			return [
				{
					item: found.item,
					userState:
						gradedStates.get(found.item.id) ??
						(found.userState as NonNullable<ReviewCard["userState"]>),
					previews: found.previews,
				},
			] satisfies SessionCard[];
		}),
	];
	const total = cards.length;
	const card: SessionCard | undefined = cards[index];
	const span = useVoicedSpan(card ? vocabAudioSrc(card.item) : undefined);
	// The empty-session's fast-forget list. Enabled whenever nothing is left
	// to serve — either the queue mounted empty or the session just finished
	// grading everything (the mount-time items list never shrinks, so this
	// condition must live on `cards`, not on the queue payload). All hooks
	// precede the early returns below.
	const today = useReviewToday(total === 0);

	async function grade(g: ReviewGrade) {
		if (!card || submit.isPending) return;
		try {
			const updated = await submit.mutateAsync({
				itemId: card.item.id,
				grade: g,
				tzOffsetMin: -new Date().getTimezoneOffset(),
			});
			setGradedStates((prev) => new Map(prev).set(card.item.id, updated));
			// Live trio, Anki-style: the graded card leaves its old bucket
			// (every served card was due), then lands where its new state puts
			// it — a learning/relearning step returns within minutes, so red
			// regains it; a review due later today goes green; anything due
			// beyond today leaves the trio entirely.
			setCounts((prev) => {
				const next = { ...prev };
				const oldState = card.userState.state;
				if (oldState === "new") next.new -= 1;
				else if (oldState === "learning" || oldState === "relearning")
					next.learning -= 1;
				else next.review -= 1;
				if (updated.state === "learning" || updated.state === "relearning")
					next.learning += 1;
				else if (
					updated.state === "review" &&
					updated.srsDueAt &&
					dueInMinutes(updated.srsDueAt) <= 0
				)
					next.review += 1;
				// Defensive floor: the trio is a counter of remaining cards —
				// it must never display negative even if local state and the
				// server seed briefly disagree.
				next.new = Math.max(0, next.new);
				next.learning = Math.max(0, next.learning);
				next.review = Math.max(0, next.review);
				return next;
			});
			if (
				updated.srsDueAt &&
				dueInMinutes(updated.srsDueAt) <= REQUEUE_MINUTES
			) {
				// Re-serve per occurrence: a card can pass several learning
				// steps in one session, each of them short-due.
				setRequeued((prev) => [...prev, card.item.id]);
			}
			setTally((prev) => ({ ...prev, [g]: (prev[g] ?? 0) + 1 }));
			setIndex((value) => value + 1);
			setRevealed(false); // the next card starts un-recalled
		} catch {
			toast.error(m["common.toast.error"]());
		}
	}

	/** Starts the scoped relearn session the server just built: reset every
	 *  local session counter so the selected cards are served from index 0. */
	function startRelearn(payload: ReviewQueue) {
		setScoped({ cards: payload.items, counts: payload.counts });
		setCounts(payload.counts);
		setIndex(0);
		setRequeued([]);
		setGradedStates(new Map());
		setTally({});
		setRevealed(false);
	}

	// Keyboard flow, Anki-style: Space/Enter reveals, 1–4 grades. Re-bound
	// every render so the closure sees the current card and revealed state.
	useEffect(() => {
		function onKey(event: KeyboardEvent) {
			if (event.repeat || event.metaKey || event.ctrlKey || event.altKey) {
				return;
			}
			if (!revealed && (event.key === " " || event.key === "Enter")) {
				event.preventDefault();
				setRevealed(true);
				return;
			}
			const gradeByKey = GRADE_BY_KEY[event.key];
			if (revealed && gradeByKey) {
				event.preventDefault();
				void grade(gradeByKey);
			}
		}
		window.addEventListener("keydown", onKey);
		return () => window.removeEventListener("keydown", onKey);
	});

	if (total === 0) {
		return <ReviewEmptyState today={today} onStart={startRelearn} />;
	}
	if (!card) {
		return <ReviewSummary tally={tally} />;
	}

	const definition = pickDefinition(definitionLanguage, card.item);
	const ipa = card.item.details?.ipa ?? "";
	const context = card.item.details?.contexts?.[0];
	const previews = gradedStates.has(card.item.id)
		? {}
		: Object.fromEntries(
				Object.entries(card.previews).map(([grade, due]) => [grade, due]),
			);

	return (
		/* Anki's review geometry: the question floats centered in the
		   viewport, the answer appears beneath it, and the bottom cluster —
		   Show Answer / the four grades with the remaining trio under them —
		   sits pinned at the bottom. No card chrome; the page is the card. */
		<div className="mx-auto flex min-h-[70vh] w-full max-w-2xl flex-col">
			<div className="flex flex-1 flex-col items-center justify-center gap-4 py-8 text-center">
				<h2 className="break-words text-4xl font-bold text-foreground sm:text-5xl">
					{card.item.term}
				</h2>
				<div className="flex items-center gap-2">
					{ipa ? (
						<p className="font-mono text-sm text-muted-foreground">/{ipa}/</p>
					) : null}
					<AudioButton
						label={m["vocabulary.card.playTerm"]({ term: card.item.term })}
						src={vocabAudioSrc(card.item)}
						word={card.item.term}
						onRequestSrc={() => ensureVocabularyAudio(card.item.id)}
						onPlay={() => setPlayId((value) => value + 1)}
					/>
				</div>

				{/* The mouth UI: how this word is physically shaped — the
				    audio drives the plate clock. */}
				<ArticulationPlate
					ipa={ipa}
					playId={playId}
					delayMs={span?.delayMs}
					className="w-full max-w-[18rem]"
				/>

				{revealed ? (
					<div className="flex flex-col items-center gap-3">
						<p className="text-xl font-medium text-foreground">{definition}</p>
						{context ? (
							<div className="bubble bubble-partner text-left text-[15px]">
								“{context.quote}”
							</div>
						) : null}
					</div>
				) : null}
			</div>

			<div className="flex flex-col items-center gap-4 pb-6">
				{revealed ? (
					<ReviewGradeButtons
						previews={previews as Partial<Record<ReviewGrade, string>>}
						pending={submit.isPending}
						onGrade={(g) => void grade(g)}
					/>
				) : (
					<Button
						type="button"
						className="btn btn-primary min-w-40"
						onClick={() => setRevealed(true)}
					>
						{m["vocabulary.review.reveal"]()}
						<Kbd>␣</Kbd>
					</Button>
				)}

				{/* The remaining trio, Anki's bottom-center scoreboard —
				    rendered once. Colors reuse the app's own system (accuracy
				    blue / coral red / primary violet) instead of importing a
				    green it doesn't own. */}
				<span className="font-mono text-sm font-semibold">
					<span className="text-accuracy">{counts.new}</span>
					<span className="text-muted-foreground"> + </span>
					<span className="text-ai-coral">{counts.learning}</span>
					<span className="text-muted-foreground"> + </span>
					<span className="text-primary">{counts.review}</span>
				</span>
			</div>
		</div>
	);
}
