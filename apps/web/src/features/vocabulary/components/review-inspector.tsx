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

/** A learning step schedules zero full days — it returns in minutes. */
function intervalLabel(days: number): string {
	return days === 0
		? m["vocabulary.inspector.instant"]()
		: m["vocabulary.inspector.intervalDays"]({ count: days });
}

/**
 * The card inspector: the FSRS scheduling state the review loop owns, read
 * only — compact enough to live in the detail rail. Grading happens in the
 * review session; this panel exists so the learner can see WHY a word is
 * (or is not) due, and reset it when the memory was a bluff.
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
	return (
		<section className="surface-card flex flex-col gap-3 p-4">
			<div className="flex items-center justify-between gap-2">
				<ReviewStateChip state={userState.state} />
				<span className="text-xs font-medium text-muted-foreground">
					{userState.srsDueAt ? userState.srsDueAt.slice(0, 10) : null}
				</span>
			</div>

			<dl className="grid grid-cols-2 gap-x-3 gap-y-2 text-xs">
				<div className="flex flex-col">
					<dt className="font-semibold text-muted-foreground">
						{m["vocabulary.inspector.stability"]()}
					</dt>
					<dd className="font-bold text-foreground">
						{m["vocabulary.inspector.days"]({
							count: userState.stability.toFixed(1),
						})}
					</dd>
				</div>
				<div className="flex flex-col">
					<dt className="font-semibold text-muted-foreground">
						{m["vocabulary.inspector.difficulty"]()}
					</dt>
					<dd className="font-bold text-foreground">
						{userState.difficulty.toFixed(1)}
					</dd>
				</div>
				<div className="flex flex-col">
					<dt className="font-semibold text-muted-foreground">
						{m["vocabulary.inspector.reps"]()}
					</dt>
					<dd className="font-bold text-foreground">
						{userState.reps} · {m["vocabulary.inspector.lapses"]()}{" "}
						{userState.lapses}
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
				<div className="skeleton h-16 w-full" />
			) : history.length > 0 ? (
				<ul className="flex flex-col gap-1 border-t-2 border-border/60 pt-2">
					{history.slice(0, 6).map((log) => (
						<li
							key={log.id}
							className="flex items-center justify-between gap-2 text-[11px] text-muted-foreground"
						>
							<span className="w-14 shrink-0 font-semibold text-foreground">
								{GRADE_LABELS[log.grade]()}
							</span>
							<span className="flex-1 truncate">
								{intervalLabel(log.scheduledDays)}
							</span>
							<span className="shrink-0">{log.reviewedAt.slice(0, 10)}</span>
						</li>
					))}
				</ul>
			) : null}

			<SubmitButton
				pending={forgetPending}
				variant="outline"
				className="btn btn-outline w-full"
				onClick={onForget}
			>
				<RotateCcw data-icon="inline-start" />
				{m["vocabulary.inspector.forget"]()}
			</SubmitButton>
		</section>
	);
}
