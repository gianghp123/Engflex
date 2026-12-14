import type {
	ReviewCard,
	ReviewGrade,
	UserVocabularyState,
} from "@engflex/contracts";
import { Link } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { toast } from "sonner";
import { APP_ROUTES } from "#/app/app-route";
import { AudioButton } from "#/components/common/audio-button";
import { CardShell } from "#/components/common/card-shell";
import { CefrBadge } from "#/components/common/cefr-badge";
import { Kbd } from "#/components/common/kbd";
import { QueryErrorCard } from "#/components/common/query-error-card";
import { Button } from "#/components/ui/button";
import { useVoicedSpan } from "#/features/vocabulary/articulation/use-voiced-span";
import { vocabAudioSrc } from "#/features/vocabulary/audio";
import { ArticulationPlate } from "#/features/vocabulary/components/articulation-plate";
import { ReviewGradeButtons } from "#/features/vocabulary/components/review-grade-buttons";
import {
	ReviewStateChip,
	ReviewSummary,
} from "#/features/vocabulary/components/review-summary";
import { dueInMinutes } from "#/features/vocabulary/dates";
import {
	pickDefinition,
	useDefinitionLanguage,
} from "#/features/vocabulary/definition-language";
import { useReviewQueue, useSubmitReview } from "#/features/vocabulary/queries";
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
	counts: initialCounts,
	submit,
}: {
	cards: ReviewCard[];
	counts: { new: number; learning: number; review: number };
	submit: ReturnType<typeof useSubmitReview>;
}) {
	const definitionLanguage = useDefinitionLanguage();
	const [index, setIndex] = useState(0);
	/** The remaining trio, Anki-style: seeded from the server (learning
	 *  steps due later today already count red) and updated per grade —
	 *  the graded card leaves its old bucket; a learning step puts it
	 *  straight back into red, a same-day review due goes to green. */
	const [counts, setCounts] = useState(initialCounts);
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
		...queueCards.map((card) => ({
			item: card.item as NonNullable<ReviewCard["item"]>,
			userState: card.userState as NonNullable<ReviewCard["userState"]>,
			previews: card.previews,
		})),
		...requeued.flatMap((id) => {
			const found = queueCards.find((card) => card.item?.id === id);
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
		return (
			<div className="mx-auto flex max-w-md flex-col items-center gap-3 py-16 text-center">
				<h2 className="text-lg font-bold text-foreground">
					{m["vocabulary.review.empty"]()}
				</h2>
				<p className="text-sm font-medium text-muted-foreground">
					{m["vocabulary.review.emptyHint"]()}
				</p>
				<Button asChild className="btn btn-outline">
					<Link to={APP_ROUTES.VOCABULARY.LIST}>
						{m["vocabulary.review.back"]()}
					</Link>
				</Button>
			</div>
		);
	}
	if (!card) {
		return <ReviewSummary tally={tally} />;
	}

	// A re-queued card serves its graded state (the POST response), so the
	// chip reflects what the server recorded, not the stale queue copy.
	const state = gradedStates.get(card.item.id) ?? card.userState;
	const definition = pickDefinition(definitionLanguage, card.item);
	const ipa = card.item.details?.ipa ?? "";
	const context = card.item.details?.contexts?.[0];
	const previews = gradedStates.has(card.item.id)
		? {}
		: Object.fromEntries(
				Object.entries(card.previews).map(([grade, due]) => [grade, due]),
			);

	return (
		<div className="mx-auto flex w-full max-w-2xl flex-col gap-6">
			{/* Stats row: the Anki-style remaining trio (new + learning +
			    review) — the session's whole scoreboard, updated live per
			    grade. The colors reuse the app's own system (accuracy blue /
			    coral red / primary violet) instead of importing a green it
			    doesn't own. */}
			<div className="flex items-center justify-end">
				<span className="font-mono text-sm font-semibold">
					<span className="text-accuracy">{counts.new}</span>
					<span className="text-muted-foreground"> + </span>
					<span className="text-ai-coral">{counts.learning}</span>
					<span className="text-muted-foreground"> + </span>
					<span className="text-primary">{counts.review}</span>
				</span>
			</div>

			{/* The study surface sits directly on the page — no card chrome.
			    The term is the whole screen's job, the way Anki keeps the
			    question area bare. */}
			<div className="flex flex-col items-center gap-5 py-6">
				<div className="flex flex-col items-center gap-2">
					<h2 className="break-words text-center text-4xl font-bold text-foreground sm:text-5xl">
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
					<div className="flex items-center gap-2">
						<ReviewStateChip state={state.state} />
						{card.item.partOfSpeech ? (
							<span className="chip bg-accent px-1.5 py-0 text-[11px]">
								{card.item.partOfSpeech}
							</span>
						) : null}
						{card.item.cefr ? <CefrBadge value={card.item.cefr} /> : null}
					</div>
				</div>

				{/* The mouth UI: how this word is physically shaped, always on
				    the card — the audio drives the plate clock. */}
				<ArticulationPlate
					ipa={ipa}
					playId={playId}
					delayMs={span?.delayMs}
					className="w-full max-w-[18rem]"
				/>

				<span className="font-mono text-sm font-semibold">
					<span className="text-accuracy">{counts.new}</span>
					<span className="text-muted-foreground"> + </span>
					<span className="text-ai-coral">{counts.learning}</span>
					<span className="text-muted-foreground"> + </span>
					<span className="text-primary">{counts.review}</span>
				</span>

				{revealed ? (
					<div className="flex w-full flex-col items-center gap-4">
						<p className="text-center text-xl font-medium text-foreground">
							{definition}
						</p>
						{context ? (
							<div className="bubble bubble-partner text-left text-[15px]">
								“{context.quote}”
							</div>
						) : null}
						<ReviewGradeButtons
							previews={previews as Partial<Record<ReviewGrade, string>>}
							pending={submit.isPending}
							onGrade={(g) => void grade(g)}
						/>
					</div>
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
			</div>
		</div>
	);
}
