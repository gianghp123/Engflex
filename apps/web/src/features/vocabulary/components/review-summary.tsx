import type { ReviewGrade, UserVocabularyState } from "@engflex/contracts";
import { Link } from "@tanstack/react-router";
import { CircleCheck } from "lucide-react";
import { APP_ROUTES } from "#/app/app-route";
import { Button } from "#/components/ui/button";
import { m } from "#/paraglide/messages";

const GRADE_ORDER: readonly ReviewGrade[] = ["again", "hard", "good", "easy"];

const GRADE_LABELS: Record<ReviewGrade, () => string> = {
	again: () => m["vocabulary.review.grades.again"](),
	hard: () => m["vocabulary.review.grades.hard"](),
	good: () => m["vocabulary.review.grades.good"](),
	easy: () => m["vocabulary.review.grades.easy"](),
};

/**
 * End-of-session panel: what the learner just did, and the door back. The
 * graded tally is the session's own record (the durable history lives in
 * the review logs, rendered on each word's detail page).
 */
export function ReviewSummary({
	tally,
}: {
	tally: Partial<Record<ReviewGrade, number>>;
}) {
	const total = GRADE_ORDER.reduce(
		(sum, grade) => sum + (tally[grade] ?? 0),
		0,
	);
	return (
		<article className="surface-card mx-auto flex max-w-md flex-col items-center gap-4 p-8 text-center">
			<CircleCheck className="size-10 text-accuracy" />
			<h2 className="text-lg font-bold text-foreground">
				{m["vocabulary.review.sessionDone"]()}
			</h2>
			<p className="text-sm font-medium text-muted-foreground">
				{m["vocabulary.review.gradedAgain"]({ count: total })}
			</p>
			<ul className="flex flex-wrap justify-center gap-2">
				{GRADE_ORDER.map((grade) =>
					tally[grade] ? (
						<li key={grade} className="chip px-2 py-0.5 text-xs">
							{GRADE_LABELS[grade]()} · {tally[grade]}
						</li>
					) : null,
				)}
			</ul>
			<Button asChild className="btn btn-primary">
				<Link to={APP_ROUTES.VOCABULARY.LIST}>
					{m["vocabulary.review.back"]()}
				</Link>
			</Button>
		</article>
	);
}

/** The card's lifecycle chip, labeled per state. */
export function ReviewStateChip({
	state,
}: {
	state: UserVocabularyState["state"];
}) {
	const labels: Record<UserVocabularyState["state"], () => string> = {
		new: () => m["vocabulary.review.states.new"](),
		learning: () => m["vocabulary.review.states.learning"](),
		review: () => m["vocabulary.review.states.review"](),
		relearning: () => m["vocabulary.review.states.relearning"](),
	};
	return <span className="chip px-2 py-0.5 text-xs">{labels[state]()}</span>;
}
