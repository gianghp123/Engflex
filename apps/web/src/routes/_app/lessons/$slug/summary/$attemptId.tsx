import { createFileRoute, notFound, redirect } from "@tanstack/react-router";
import { APP_ROUTES } from "#/app/app-route";
import { LessonSummaryView } from "#/features/lessons/components/lesson-summary-view";
import {
	attemptSummaryQueryOptions,
	lessonDetailBySlugQueryOptions,
	useLessonDetailBySlug,
} from "#/features/lessons/queries";
import { ApiError } from "#/lib/api/api";
import { loadOr404 } from "#/lib/router/route-loader";

export const Route = createFileRoute("/_app/lessons/$slug/summary/$attemptId")({
	// One specific completed run: the history "View recap" link lands here so
	// an older run renders itself instead of the latest. Unknown ids are not
	// a destination: send the learner back to the lesson, not a 404.
	loader: async ({ context: { queryClient }, params: { slug, attemptId } }) => {
		const detail = await loadOr404(
			queryClient,
			lessonDetailBySlugQueryOptions(slug),
		);
		if (detail.activities.length === 0) throw notFound();
		try {
			return await queryClient.query(
				attemptSummaryQueryOptions(detail.id, attemptId),
			);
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
	component: AttemptSummaryRoute,
});

function AttemptSummaryRoute() {
	const { slug } = Route.useParams();
	const summary = Route.useLoaderData();
	const detail = useLessonDetailBySlug(slug).data;
	if (!detail) return null;
	return <LessonSummaryView slug={slug} detail={detail} summary={summary} />;
}
