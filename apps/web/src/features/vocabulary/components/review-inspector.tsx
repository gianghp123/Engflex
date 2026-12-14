import type { ReviewLog, UserVocabularyState } from "@engflex/contracts";
import { RotateCcw } from "lucide-react";
import { SubmitButton } from "#/components/common/submit-button";
import { ReviewStateChip } from "#/features/vocabulary/components/review-summary";
import { m } from "#/paraglide/messages";

const GRADE_LABELS: Record<ReviewLog["grade"], () => string> = {
	again: () => m["vocabulary.review.grades.again"](),
	hard: () => m["vocabulary.review.grades.hard"](),
	good: () => m["vocabulary.review.grades.good"](),
	easy: () => m["vocabulary.review.grades.easy"](),
};

/**
 * The card inspector: the FSRS scheduling state the review loop owns, read
 * only. Grading happens in the review session — this panel exists so the
 * learner can see WHY a word is (or is not) due.
 */
export function ReviewInspector({
	userState,
	history,
	historyPending,
	forgetPending,
	onForget,
}: {
	userState: UserVocabularyState;
	history: ReviewLog[];
	historyPending: boolean;
	forgetPending: boolean;
	onForget: () => void;
}) {
	const stabilityDays = userState.stability.toFixed(1);
	// FSRS difficulty already lives on a 1–10 scale; render it as-is.
	const difficultyTen = userState.difficulty.toFixed(1);
	return (
		<section className="surface-card flex flex-col gap-3 p-5">
			<div className="flex items-center justify-between gap-2">
				<ReviewStateChip state={userState.state} />
				<span className="text-xs font-medium text-muted-foreground">
					{userState.srsDueAt
						? `${m["vocabulary.card.dueToday"]()}: ${userState.srsDueAt.slice(0, 10)}`
						: null}
				</span>
			</div>

			<dl className="grid grid-cols-2 gap-x-4 gap-y-1 text-xs sm:grid-cols-4">
				<div className="flex flex-col">
					<dt className="font-semibold text-muted-foreground">
						{m["vocabulary.inspector.stability"]()}
					</dt>
					<dd className="font-bold text-foreground">
						{m["vocabulary.inspector.days"]({ count: stabilityDays })}
					</dd>
				</div>
				<div className="flex flex-col">
					<dt className="font-semibold text-muted-foreground">
						{m["vocabulary.inspector.difficulty"]()}
					</dt>
					<dd className="font-bold text-foreground">{difficultyTen}/10</dd>
				</div>
				<div className="flex flex-col">
					<dt className="font-semibold text-muted-foreground">
						{m["vocabulary.inspector.reps"]()}
					</dt>
					<dd className="font-bold text-foreground">
						{userState.reps} ({userState.lapses})
					</dd>
				</div>
				<div className="flex flex-col">
					<dt className="font-semibold text-muted-foreground">
						{m["vocabulary.inspector.lastReviewed"]()}
					</dt>
					<dd className="font-bold text-foreground">
						{userState.lastReviewedAt
							? userState.lastReviewedAt.slice(0, 10)
							: "—"}
					</dd>
				</div>
			</dl>

			{historyPending ? (
				<div className="skeleton h-8 w-full" />
			) : history.length > 0 ? (
				<ul className="flex flex-col gap-1">
					{history.slice(0, 5).map((log) => (
						<li
							key={log.id}
							className="flex items-center justify-between gap-2 text-xs text-muted-foreground"
						>
							<span className="font-semibold text-foreground">
								{GRADE_LABELS[log.grade]()}
							</span>
							<span>
								{m["vocabulary.inspector.intervalDays"]({
									count: log.scheduledDays,
								})}
							</span>
							<span>{log.reviewedAt.slice(0, 10)}</span>
						</li>
					))}
				</ul>
			) : null}

			<SubmitButton
				pending={forgetPending}
				variant="outline"
				className="btn btn-outline w-fit"
				onClick={onForget}
			>
				<RotateCcw data-icon="inline-start" />
				{m["vocabulary.inspector.forget"]()}
			</SubmitButton>
		</section>
	);
}
