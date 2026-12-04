import type { LessonPartSummary, LessonRunSummary } from "@engflex/contracts";
import { createFileRoute, notFound, redirect } from "@tanstack/react-router";
import { Layers } from "lucide-react";
import { APP_ROUTES } from "#/app/app-route";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { BackButton } from "#/components/common/back-button";
import { MoMascot } from "#/components/common/mo-mascot";
import { PageLayout } from "#/components/common/page-layout";
import { ProgressBar } from "#/components/common/progress-bar";
import { ProgressRing, StatCard } from "#/components/common/stat-card";
import { SubmitButton } from "#/components/common/submit-button";
import { useStartPractice } from "#/features/lessons/hooks/use-start-practice";
import { PART_META } from "#/features/lessons/parts";
import {
	lessonDetailBySlugQueryOptions,
	lessonSummaryQueryOptions,
	useLessonDetailBySlug,
} from "#/features/lessons/queries";
import { ApiError } from "#/lib/api/api";
import { loadOr404 } from "#/lib/router/route-loader";
import { m } from "#/paraglide/messages";

export const Route = createFileRoute("/_app/lessons/$slug/summary")({
	// The just-finished run is read back from the server (the open-attempt
	// query 404s once a run closes). No completed run means the recap is not
	// a destination yet: send the learner back to the lesson, not a 404.
	loader: async ({ context: { queryClient }, params: { slug } }) => {
		const detail = await loadOr404(
			queryClient,
			lessonDetailBySlugQueryOptions(slug),
		);
		if (detail.activities.length === 0) throw notFound();
		try {
			return await queryClient.query(lessonSummaryQueryOptions(detail.id));
		} catch (error) {
			if (error instanceof ApiError && error.status === 404) {
				throw redirect({
					to: APP_ROUTES.LESSONS.DETAIL,
					params: { slug },
					replace: true,
				});
			}
			throw error;
		}
	},
	component: LessonSummaryPage,
});

function SummaryPartRow({ part }: { part: LessonPartSummary }) {
	const meta = PART_META[part.type];
	const Icon = meta.icon;
	const unavailable = part.status === "ai_unavailable";
	return (
		<div className="surface-card flex items-center gap-4 p-5">
			<span className="inline-flex size-11 shrink-0 items-center justify-center rounded-full bg-primary text-lg font-bold text-primary-foreground shadow-edge-primary-sm">
				{part.partNumber}
			</span>
			<div className="flex min-w-0 flex-1 flex-col gap-1.5">
				<div className="flex flex-wrap items-center gap-2">
					<span className="chip bg-accent px-2 py-0 text-[11px]">
						<Icon className="size-3.5" />
						{meta.label()}
					</span>
					<h3 className="text-base font-bold text-foreground">{part.title}</h3>
				</div>
				{unavailable ? (
					<p className="text-sm text-muted-foreground">
						{m["lessons.summary.unavailable"]()}
					</p>
				) : (
					<ProgressBar
						value={part.score}
						tone="accuracy"
						className="max-w-sm"
					/>
				)}
			</div>
			<span className="shrink-0 text-2xl font-bold text-foreground">
				{unavailable ? "—" : Math.round(part.score)}
			</span>
		</div>
	);
}

/** Post-lesson recap: the completed attempt read back from the server, one
 *  row per part, and a run-again action. Reached from the last part's
 *  "Finish lesson" and refreshable — the run is persisted, not local state. */
function LessonSummaryPage() {
	const summary: LessonRunSummary = Route.useLoaderData();
	const { slug } = Route.useParams();
	const detailQuery = useLessonDetailBySlug(slug);
	const detail = detailQuery.data;
	const starting = useStartPractice();
	useBreadcrumbs(
		detail
			? [
					{ label: m["nav.item.lessons"](), to: APP_ROUTES.LESSONS.LIST },
					{
						label: detail.title,
						to: APP_ROUTES.LESSONS.DETAIL,
						params: { slug },
					},
					{ label: m["lessons.summary.crumb"]() },
				]
			: [],
	);

	if (!detail) return null;

	const score = summary.score == null ? null : Math.round(summary.score);
	return (
		<PageLayout
			action={
				<BackButton
					to={APP_ROUTES.LESSONS.DETAIL}
					params={{ slug }}
					label={m["lessons.summary.backToLesson"]()}
				/>
			}
			hero={{
				icon: <MoMascot variant="cheer" size={84} />,
				title: m["lessons.summary.title"](),
				description: m["lessons.summary.subtitle"]({ title: detail.title }),
			}}
		>
			<div className="grid items-stretch gap-4 sm:grid-cols-2">
				<StatCard
					size="lg"
					title={m["lessons.summary.overall"]()}
					value={score === null ? "—" : String(score)}
					aside={<ProgressRing value={score ?? 0} tone="accuracy" />}
				>
					<p className="text-xs font-medium text-muted-foreground">
						{m["lessons.summary.outOf"]()}
					</p>
				</StatCard>
				<StatCard
					title={m["lessons.summary.parts"]()}
					value={m["lessons.summary.partsValue"]({
						done: summary.parts.length,
						total: detail.activities.length,
					})}
					aside={<Layers className="size-5 text-muted-foreground" />}
				>
					<p className="text-xs font-medium text-muted-foreground">
						{m["lessons.summary.partsHint"]()}
					</p>
				</StatCard>
			</div>

			<section className="flex flex-col gap-3">
				<h2 className="text-lg font-bold text-foreground">
					{m["lessons.summary.breakdown"]()}
				</h2>
				<div className="flex flex-col gap-3">
					{summary.parts.map((part) => (
						<SummaryPartRow key={part.activityId} part={part} />
					))}
				</div>
			</section>

			<div className="flex flex-wrap items-center gap-3">
				<SubmitButton
					type="button"
					className="btn btn-primary"
					pending={starting.pending}
					onClick={() => void starting.begin(detail.slug, detail.id)}
				>
					{m["lessons.summary.practiceAgain"]()}
				</SubmitButton>
			</div>
		</PageLayout>
	);
}
