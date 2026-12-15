import type { ExamType } from "@engflex/contracts";
import { Link } from "@tanstack/react-router";
import { Clock, FileText, Users } from "lucide-react";
import { APP_ROUTES } from "#/app/app-route";

export interface ExamTestCardItem {
	slug: string;
	categorySlug: string;
	title: string;
	badge?: string | null;
	questionsCountLabel: string;
	durationMinutesLabel: string;
	attemptsCountLabel?: string;
	viewDetailLabel: string;
}

export function ExamTestCard({
	examType,
	item,
}: {
	examType: ExamType;
	item: ExamTestCardItem;
}) {
	const testRoute =
		examType === "ielts"
			? APP_ROUTES.EXAMS.IELTS.TEST
			: APP_ROUTES.EXAMS.TOEIC.TEST;

	return (
		<div className="flex flex-col gap-3 rounded-2xl border border-border/80 bg-card p-4 shadow-sm transition-all hover:border-primary/40 hover:shadow-md sm:flex-row sm:items-center sm:justify-between md:p-5">
			<div className="flex min-w-0 flex-1 flex-col gap-2.5">
				<div className="flex flex-wrap items-center gap-2">
					<h3 className="truncate text-sm font-bold text-card-foreground md:text-base">
						{item.title}
					</h3>
					{item.badge && (
						<span className="inline-flex items-center rounded-md bg-sky-500/10 px-2 py-0.5 text-xs font-semibold text-sky-600 capitalize dark:text-sky-400">
							{item.badge}
						</span>
					)}
				</div>

				<div className="flex flex-wrap items-center gap-3 text-xs text-muted-foreground md:gap-4">
					<span className="inline-flex items-center gap-1.5">
						<FileText className="size-3.5" aria-hidden="true" />
						{item.questionsCountLabel}
					</span>
					{item.attemptsCountLabel && (
						<span className="inline-flex items-center gap-1.5">
							<Users className="size-3.5" aria-hidden="true" />
							{item.attemptsCountLabel}
						</span>
					)}
					<span className="inline-flex items-center gap-1.5">
						<Clock className="size-3.5" aria-hidden="true" />
						{item.durationMinutesLabel}
					</span>
				</div>
			</div>

			<div className="shrink-0 self-end sm:self-center">
				<Link
					to={testRoute}
					params={{ categorySlug: item.categorySlug, testSlug: item.slug }}
					className="inline-flex items-center justify-center rounded-xl border border-border/80 bg-background px-4 py-2 text-xs font-bold text-foreground transition-colors hover:bg-muted"
				>
					{item.viewDetailLabel}
				</Link>
			</div>
		</div>
	);
}
