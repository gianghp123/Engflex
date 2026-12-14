import type { ReviewGrade } from "@engflex/contracts";
import { Button } from "#/components/ui/button";
import { dueInMinutes } from "#/features/vocabulary/dates";
import { m } from "#/paraglide/messages";

const GRADE_ORDER: readonly ReviewGrade[] = ["again", "hard", "good", "easy"];

const GRADE_LABELS: Record<ReviewGrade, () => string> = {
	again: () => m["vocabulary.review.grades.again"](),
	hard: () => m["vocabulary.review.grades.hard"](),
	good: () => m["vocabulary.review.grades.good"](),
	easy: () => m["vocabulary.review.grades.easy"](),
};

/** Human caption for one grade's preview due: minutes while the FSRS
 *  learning steps run, days afterwards. A re-queued card has no preview
 *  (the grade POST response carries only the new state), so captions are
 *  optional by design. */
function caption(due: string | undefined): string {
	if (!due) return "";
	const minutes = dueInMinutes(due);
	if (minutes < 90) {
		return m["vocabulary.review.dueInMinutes"]({ count: Math.max(minutes, 1) });
	}
	return m["vocabulary.review.dueInDays"]({
		count: Math.round(minutes / 1440),
	});
}

/**
 * The four FSRS grade buttons, captioned with their candidate dues.
 * Documented exception to the SubmitButton rule: these are a four-way
 * *choice* group sharing one mutation, not a single submit action — the
 * whole group disables while the grade commits, so no label ever shifts.
 */
export function ReviewGradeButtons({
	previews,
	pending,
	onGrade,
}: {
	previews: Partial<Record<ReviewGrade, string>>;
	pending: boolean;
	onGrade: (grade: ReviewGrade) => void;
}) {
	return (
		<div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
			{GRADE_ORDER.map((grade) => (
				<Button
					key={grade}
					type="button"
					variant={grade === "again" ? "outline" : "default"}
					disabled={pending}
					onClick={() => onGrade(grade)}
					className={grade === "again" ? "btn btn-outline" : "btn btn-primary"}
				>
					<span className="flex flex-col items-center leading-tight">
						<span>{GRADE_LABELS[grade]()}</span>
						{previews[grade] ? (
							<span className="text-[11px] font-medium opacity-80">
								→ {caption(previews[grade])}
							</span>
						) : null}
					</span>
				</Button>
			))}
		</div>
	);
}
