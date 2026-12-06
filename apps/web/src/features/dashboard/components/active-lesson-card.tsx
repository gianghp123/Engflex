import type { LessonProgressSummary } from "@engflex/contracts";
import { Link } from "@tanstack/react-router";
import { useStore } from "@tanstack/react-store";
import { useMemo } from "react";
import { APP_ROUTES } from "#/app/app-route";
import { CardShell } from "#/components/common/card-shell";
import { ProgressBar } from "#/components/common/progress-bar";
import { Badge } from "#/components/ui/badge";
import { Button } from "#/components/ui/button";
import { Skeleton } from "#/components/ui/skeleton";
import {
	useLessonProgress,
	useLessonSections,
} from "#/features/lessons/queries";
import {
	lessonsStore,
	partNumbersFor,
	progressFrom,
} from "#/features/lessons/store";
import { m } from "#/paraglide/messages";

export function ActiveLessonCard() {
	const sectionsQuery = useLessonSections();
	const units = sectionsQuery.data?.flatMap((section) => section.units) ?? [];
	const storeState = useStore(lessonsStore);
	const progressQuery = useLessonProgress();
	const serverById = useMemo(() => {
		const byId: Record<string, LessonProgressSummary | undefined> = {};
		for (const item of progressQuery.data ?? []) byId[item.lessonId] = item;
		return byId;
	}, [progressQuery.data]);
	const lesson =
		units.find((unit) => {
			const server = serverById[unit.id];
			// Filter through the summary refs so a stale server id cannot
			// inflate the count (a removed activity must not count).
			const count = partNumbersFor(
				unit.activities ?? [],
				server?.completedActivityIds ?? [],
			).length;
			return (
				progressFrom(storeState, unit.id, unit.partsTotal, {
					count,
					completed: server?.status === "completed",
					inProgress: server?.status === "in_progress",
				}).status === "in_progress"
			);
		}) ?? units[0];
	// The section list already returns the activity summary, so no detail
	// fetch is needed. A zero total renders a 0% card, not an empty state.
	const server = lesson ? serverById[lesson.id] : undefined;
	const serverParts = lesson
		? partNumbersFor(
				lesson.activities ?? [],
				server?.completedActivityIds ?? [],
			).length
		: 0;
	const progress = lesson
		? progressFrom(storeState, lesson.id, lesson.partsTotal, {
				count: serverParts,
				completed: server?.status === "completed",
				inProgress: server?.status === "in_progress",
			})
		: null;

	if (sectionsQuery.isPending) {
		return (
			<CardShell
				pending
				surface="surface-hero"
				className="flex h-full flex-col gap-4 p-5"
				skeleton={
					<>
						<Skeleton className="h-6 w-28 rounded-full" />
						<div className="flex flex-col gap-2">
							<Skeleton className="h-5 w-3/4" />
							<Skeleton className="h-4 w-full" />
						</div>
						<div className="mt-auto flex flex-col gap-2">
							<Skeleton className="h-3 w-40" />
							<Skeleton className="h-2 w-full rounded-full" />
						</div>
						<Skeleton className="h-9 w-36 rounded-lg" />
					</>
				}
			/>
		);
	}

	if (!lesson || !progress) return null;

	return (
		<CardShell
			surface="surface-hero"
			className="flex h-full flex-col gap-4 p-5"
		>
			<Badge variant="outline" className="chip w-fit">
				{m["dashboard.activeLesson.label"]()}
				{lesson.section?.title ? ` · ${lesson.section.title}` : null}
			</Badge>
			<div>
				<h3 className="text-lg font-bold text-foreground">{lesson.title}</h3>
				<p className="mt-1 text-[15px] font-medium text-muted-foreground">
					{lesson.description}
				</p>
			</div>
			<div className="mt-auto flex flex-col gap-2">
				<div className="flex items-center justify-between text-xs text-muted-foreground">
					<span>
						{m["dashboard.activeLesson.progress"]({
							done: progress.partsCompleted,
							total: progress.partsTotal,
						})}
					</span>
					<span className="font-semibold text-foreground">
						{progress.percent}%
					</span>
				</div>
				<ProgressBar value={progress.percent} />
			</div>
			<Button asChild className="btn btn-primary w-fit">
				<Link to={APP_ROUTES.LESSONS.DETAIL} params={{ slug: lesson.slug }}>
					{m["dashboard.activeLesson.continue"]()}
				</Link>
			</Button>
		</CardShell>
	);
}
