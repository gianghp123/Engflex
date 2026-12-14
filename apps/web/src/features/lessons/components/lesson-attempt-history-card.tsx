import type {
	LessonAttemptHistory,
	LessonAttemptRun,
	LessonDetail,
} from "@engflex/contracts";
import { Link } from "@tanstack/react-router";
import { CalendarDays } from "lucide-react";
import { APP_ROUTES } from "#/app/app-route";
import { SubmitButton } from "#/components/common/submit-button";
import { PART_META } from "#/features/lessons/parts";
import { m } from "#/paraglide/messages";
import { getLocale } from "#/paraglide/runtime";

function formatWhen(iso: string | undefined): string {
	if (!iso) return "—";
	const date = new Date(iso);
	if (Number.isNaN(date.getTime())) return "—";
	return new Intl.DateTimeFormat(getLocale(), {
		day: "numeric",
		month: "short",
		year: "numeric",
	}).format(date);
}

function CompletedRow({
	item,
	slug,
}: {
	item: LessonAttemptRun;
	slug: string;
}) {
	return (
		<div className="flex flex-wrap items-center gap-x-3 gap-y-1 border-t-2 border-border py-2 first:border-t-0">
			<span className="inline-flex items-center gap-1.5 text-xs font-bold text-muted-foreground">
				<CalendarDays aria-hidden="true" className="size-3.5" />
				{formatWhen(item.completedAt ?? item.createdAt)}
			</span>
			<span className="text-sm font-bold text-foreground">
				{item.score == null ? "—" : Math.round(item.score)}
			</span>
			<span className="text-xs font-medium text-muted-foreground">
				{m["lessons.card.stepOf"]({
					done: item.partsCompleted,
					total: item.partsTotal,
				})}
			</span>
			<Link
				to={APP_ROUTES.LESSONS.SUMMARY_ATTEMPT}
				params={{ slug, attemptId: item.attemptId }}
				className="ml-auto text-xs font-bold text-primary underline-offset-4 hover:underline"
			>
				{m["lessons.history.recap"]()}
			</Link>
		</div>
	);
}

export function LessonAttemptHistoryCard({
	slug,
	detail,
	history,
	starting,
}: {
	slug: string;
	detail: LessonDetail;
	history: LessonAttemptHistory | undefined;
	starting: {
		begin: (slug: string, lessonId: string) => Promise<void>;
		pending: boolean;
	};
}) {
	if (!history) return null;
	if (!history.open && history.completed.length === 0) return null;

	const open = history.open;
	const openPart = open?.currentActivityId
		? detail.activities.find(
				(activity) => activity.id === open.currentActivityId,
			)
		: undefined;

	return (
		<section className="flex flex-col gap-3">
			<h2 className="text-lg font-bold text-foreground">
				{m["lessons.history.title"]()}
			</h2>
			{open ? (
				<div className="surface-card flex flex-col gap-3 p-5">
					<div className="flex flex-wrap items-center justify-between gap-3">
						<div className="flex flex-col gap-1">
							<span className="chip bg-accent px-2 py-0 text-[11px]">
								{m["lessons.status.inProgress"]()}
							</span>
							<h3 className="text-base font-bold text-foreground">
								{m["lessons.history.openTitle"]()}
							</h3>
							<p className="text-sm font-medium text-muted-foreground">
								{openPart
									? m["lessons.history.currentPart"]({
											number: openPart.partNumber,
											part: PART_META[openPart.type].label(),
										})
									: m["lessons.history.continueHint"]()}
							</p>
						</div>
						<SubmitButton
							type="button"
							className="btn btn-primary"
							pending={starting.pending}
							onClick={() => void starting.begin(detail.slug, detail.id)}
						>
							{m["lessons.history.continue"]()}
						</SubmitButton>
					</div>
					<div className="text-xs font-bold text-muted-foreground">
						{m["lessons.card.stepOf"]({
							done: open.partsCompleted,
							total: open.partsTotal,
						})}
					</div>
				</div>
			) : null}
			{history.completed.length > 0 ? (
				<div className="surface-card flex flex-col gap-1 p-5">
					<h3 className="text-base font-bold text-foreground">
						{history.completed.length === 1
							? m["lessons.history.completedTitleOne"]()
							: m["lessons.history.completedTitle"]()}
					</h3>
					{history.completed.map((item) => (
						<CompletedRow key={item.attemptId} item={item} slug={slug} />
					))}
				</div>
			) : null}
		</section>
	);
}
