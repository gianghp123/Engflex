import type { LessonProgressSummary } from "@engflex/contracts";
import { createFileRoute } from "@tanstack/react-router";
import { useStore } from "@tanstack/react-store";
import { useMemo, useState } from "react";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { EmptyList } from "#/components/common/empty-list";
import { MoMascot } from "#/components/common/mo-mascot";
import { PageLayout } from "#/components/common/page-layout";
import { HubHeroCard } from "#/features/lessons/components/hub-hero-card";
import {
	DEFAULT_LESSON_FILTERS,
	LessonFilterBar,
	type LessonFilters,
} from "#/features/lessons/components/lesson-filter-bar";
import { UnitSection } from "#/features/lessons/components/unit-section";
import {
	lessonSectionsQueryOptions,
	useLessonProgress,
	useLessonSections,
} from "#/features/lessons/queries";
import {
	lessonsStore,
	partNumbersFor,
	progressFrom,
} from "#/features/lessons/store";
import { m } from "#/paraglide/messages";

export const Route = createFileRoute("/_app/lessons/")({
	// Preload so a failed fetch reaches errorComponent instead of rendering
	// the empty state below (which currently masquerades outages as "no lessons").
	loader: ({ context: { queryClient } }) =>
		queryClient.query(lessonSectionsQueryOptions()),
	component: LessonsPage,
});

function LessonsPage() {
	useBreadcrumbs([{ label: m["nav.item.lessons"]() }]);
	const [filters, setFilters] = useState<LessonFilters>(DEFAULT_LESSON_FILTERS);
	const storeState = useStore(lessonsStore);
	const sectionsQuery = useLessonSections();
	const progressQuery = useLessonProgress();
	const progressPending = progressQuery.isPending;
	const sections = sectionsQuery.data ?? [];

	const units = useMemo(
		() => sections.flatMap((section) => section.units),
		[sections],
	);

	const serverById = useMemo(() => {
		const byId: Record<string, LessonProgressSummary | undefined> = {};
		for (const item of progressQuery.data ?? []) byId[item.lessonId] = item;
		return byId;
	}, [progressQuery.data]);

	const progressById = useMemo(() => {
		return Object.fromEntries(
			units.map((lesson) => {
				const server = serverById[lesson.id];
				// Filter through the summary refs so a completed attempt that
				// references a removed activity cannot inflate the count.
				const count = partNumbersFor(
					lesson.activities ?? [],
					server?.completedActivityIds ?? [],
				).length;
				return [
					lesson.id,
					progressFrom(storeState, lesson.id, lesson.partsTotal, {
						count,
						completed: server?.status === "completed",
						inProgress: server?.status === "in_progress",
					}),
				];
			}),
		);
	}, [storeState, units, serverById]);

	const visible = useMemo(() => {
		const search = filters.search.trim().toLowerCase();
		return sections
			.map((section) => ({
				...section,
				units: section.units.filter((lesson) => {
					if (search) {
						const haystack =
							`${lesson.title} ${lesson.description}`.toLowerCase();
						if (!haystack.includes(search)) return false;
					}
					if (filters.level !== "all" && lesson.cefrLevel !== filters.level)
						return false;
					return true;
				}),
			}))
			.filter((section) => section.units.length > 0);
	}, [sections, filters]);

	const hero = useMemo(() => {
		for (const section of sections) {
			const target = section.units.find(
				(lesson) => progressById[lesson.id]?.status === "in_progress",
			);
			if (target) {
				const recommended = section.units.find(
					(lesson) => progressById[lesson.id]?.status === "unstarted",
				);
				return {
					section,
					target,
					status: "in_progress" as const,
					recommendedId: recommended?.id,
				};
			}
		}
		for (const section of sections) {
			const target = section.units.find(
				(lesson) => progressById[lesson.id]?.status === "unstarted",
			);
			if (target) {
				return {
					section,
					target,
					status: "unstarted" as const,
					recommendedId: target.id,
				};
			}
		}
		const first = sections[0];
		return {
			section: first,
			target: first?.units[0],
			status: "completed" as const,
			recommendedId: undefined,
		};
	}, [sections, progressById]);

	const unlocksAfterById = useMemo(() => {
		const unlocks: Record<string, string | undefined> = {};
		for (const section of sections) {
			let gate: string | undefined;
			for (const lesson of section.units) {
				if (progressById[lesson.id]?.status === "unstarted") {
					if (gate !== undefined) unlocks[lesson.id] = gate;
					gate ??= lesson.title;
				}
			}
		}
		return unlocks;
	}, [sections, progressById]);

	// A failed fetch is an error: without this the empty state below
	// masquerades every outage as "no lessons". Thrown after all hooks so
	// hook order stays stable across renders.
	if (sectionsQuery.isError) throw sectionsQuery.error;
	// Progress is load-bearing for status and lock gating: missing progress
	// looks like "all unstarted" and would disable later lessons. Surface the
	// outage instead of rendering a false locked hub.
	if (progressQuery.isError) throw progressQuery.error;

	return (
		<PageLayout
			hero={{
				icon: <MoMascot variant="open" size={84} />,
				title: m["lessons.hub.title"](),
				description: m["lessons.hub.moBody"](),
			}}
		>
			<LessonFilterBar filters={filters} onChange={setFilters} />
			{hero.section && hero.target ? (
				<HubHeroCard
					section={hero.section.title}
					lessons={hero.section.units}
					progressById={progressById}
					targetSlug={hero.target.slug}
					targetTitle={hero.target.title}
					targetStatus={hero.status}
					pending={progressPending}
				/>
			) : null}
			{sectionsQuery.isPending ? null : visible.length === 0 ? (
				<EmptyList
					title={m["lessons.hub.emptyTitle"]()}
					description={m["lessons.hub.emptyBody"]()}
					onReset={() => setFilters(DEFAULT_LESSON_FILTERS)}
				/>
			) : (
				visible.map((section) => (
					<UnitSection
						key={section.id}
						section={section}
						units={section.units}
						serverById={serverById}
						unlocksAfterById={unlocksAfterById}
						recommendedId={
							section.id === hero.section?.id ? hero.recommendedId : undefined
						}
						pending={progressPending}
					/>
				))
			)}
		</PageLayout>
	);
}
