import type {
	ReviewCard,
	ReviewGrade,
	UserVocabularyState,
} from "@engflex/contracts";
import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { toast } from "sonner";
import { APP_ROUTES } from "#/app/app-route";
import { AudioButton } from "#/components/common/audio-button";
import { CardShell } from "#/components/common/card-shell";
import { CefrBadge } from "#/components/common/cefr-badge";
import { QueryErrorCard } from "#/components/common/query-error-card";
import { Button } from "#/components/ui/button";
import { vocabAudioSrc } from "#/features/vocabulary/audio";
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

/**
 * The review session: one card at a time — recall, reveal, grade — over the
 * due queue. Every grade commits immediately (the POST response carries the
 * card's new state), so leaving mid-session never loses a review.
 */
export function ReviewSession() {
	const queue = useReviewQueue();
	const submit = useSubmitReview();
	const [index, setIndex] = useState(0);
	/** Item ids served again after a short learning-step due. */
	const [requeued, setRequeued] = useState<string[]>([]);
	/** Latest known state per item id (the grade response's new state). */
	const [gradedStates, setGradedStates] = useState<
		Map<string, UserVocabularyState>
	>(new Map());
	const [tally, setTally] = useState<Partial<Record<ReviewGrade, number>>>({});
	const definitionLanguage = useDefinitionLanguage();
	/** Recall gate: the definition stays hidden until the learner has tried
	 *  to recall, and the grade buttons only appear after the reveal —
	 *  grading before recall is not a grade. */
	const [revealed, setRevealed] = useState(false);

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
					<div className="mx-auto flex max-w-md flex-col gap-4">
						<div className="surface-card flex flex-col gap-3 p-6">
							<div className="skeleton h-6 w-40" />
							<div className="skeleton h-4 w-24" />
							<div className="skeleton h-16 w-full" />
							<div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
								{[0, 1, 2, 3].map((slot) => (
									<div key={slot} className="skeleton h-10 w-full" />
								))}
							</div>
						</div>
					</div>
				}
			/>
		);
	}

	const items = queue.data.items;
	if (items.length === 0) {
		return (
			<article className="surface-card mx-auto flex max-w-md flex-col items-center gap-3 p-8 text-center">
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
			</article>
		);
	}

	/** Served cards: the queue's order, then re-queued ids appended (their
	 *  content comes from the original queue entry, state from the grade
	 *  response). */
	const cards: Array<{
		item: NonNullable<ReviewCard["item"]>;
		userState: NonNullable<ReviewCard["userState"]>;
		previews: ReviewCard["previews"];
	}> = [
		...items.map((card) => ({
			item: card.item as NonNullable<ReviewCard["item"]>,
			userState: card.userState as NonNullable<ReviewCard["userState"]>,
			previews: card.previews,
		})),
		...requeued
			.map((id) => items.find((card) => card.item?.id === id))
			.filter(
				(
					card,
				): card is {
					item: NonNullable<ReviewCard["item"]>;
					userState: NonNullable<ReviewCard["userState"]>;
					previews: ReviewCard["previews"];
				} => card !== undefined,
			),
	];
	const total = cards.length;
	if (index >= total) {
		return <ReviewSummary tally={tally} />;
	}

	const card = cards[index];
	// A re-queued card serves its graded state (the POST response), so the
	// chip reflects what the server recorded, not the stale queue copy.
	const state = gradedStates.get(card.item.id) ?? card.userState;
	const definition = pickDefinition(definitionLanguage, card.item);
	const previews = gradedStates.has(card.item.id)
		? {}
		: Object.fromEntries(
				Object.entries(card.previews).map(([grade, due]) => [grade, due]),
			);

	async function grade(g: ReviewGrade) {
		if (submit.isPending) return;
		try {
			const updated = await submit.mutateAsync({
				itemId: card.item.id,
				grade: g,
				tzOffsetMin: -new Date().getTimezoneOffset(),
			});
			setGradedStates((prev) => new Map(prev).set(card.item.id, updated));
			if (
				updated.srsDueAt &&
				dueInMinutes(updated.srsDueAt) <= REQUEUE_MINUTES
			) {
				// Re-serve per occurrence: a card can go through several
				// learning steps in one session, each of them short-due.
				setRequeued((prev) => [...prev, card.item.id]);
			}
			setTally((prev) => ({ ...prev, [g]: (prev[g] ?? 0) + 1 }));
			setIndex((value) => value + 1);
			setRevealed(false); // the next card starts un-recalled
		} catch {
			toast.error(m["common.toast.error"]());
		}
	}

	return (
		<article className="surface-card mx-auto flex max-w-md flex-col gap-4 p-6">
			<div className="flex items-center justify-between gap-2">
				<ReviewStateChip state={state?.state ?? card.userState.state} />
				<span className="text-xs font-semibold text-muted-foreground">
					{m["vocabulary.review.progress"]({ done: index, total })}
				</span>
			</div>

			<div className="flex flex-col gap-1">
				<div className="flex items-center gap-2">
					<h2 className="break-words text-2xl font-bold text-foreground">
						{card.item.term}
					</h2>
					<AudioButton
						label={m["vocabulary.card.playTerm"]({ term: card.item.term })}
						src={vocabAudioSrc(card.item)}
						word={card.item.term}
						onRequestSrc={() => ensureVocabularyAudio(card.item.id)}
					/>
				</div>
				{card.item.details?.ipa ? (
					<p className="font-mono text-xs text-muted-foreground">
						/{card.item.details.ipa}/
					</p>
				) : null}
			</div>

			<div className="flex items-center gap-2">
				{card.item.partOfSpeech ? (
					<span className="chip bg-accent px-1.5 py-0 text-[11px]">
						{card.item.partOfSpeech}
					</span>
				) : null}
				{card.item.cefr ? <CefrBadge value={card.item.cefr} /> : null}
			</div>

			{revealed ? (
				<>
					<p className="text-[15px] font-medium text-muted-foreground">
						{definition}
					</p>
					{card.item.details?.contexts?.[0] ? (
						<div className="bubble bubble-partner text-[15px]">
							“{card.item.details.contexts[0].quote}”
						</div>
					) : null}
					<ReviewGradeButtons
						previews={previews as Partial<Record<ReviewGrade, string>>}
						pending={submit.isPending}
						onGrade={(g) => void grade(g)}
					/>
				</>
			) : (
				<Button
					type="button"
					className="btn btn-primary"
					onClick={() => setRevealed(true)}
				>
					{m["vocabulary.review.reveal"]()}
				</Button>
			)}
		</article>
	);
}
