import { createFileRoute } from "@tanstack/react-router";
import { APP_ROUTES } from "#/app/app-route";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { BackButton } from "#/components/common/back-button";
import { PageLayout } from "#/components/common/page-layout";
import { ReviewSession } from "#/features/vocabulary/components/review-session";
import { m } from "#/paraglide/messages";

export const Route = createFileRoute("/_app/vocabulary/review")({
	component: ReviewPage,
});

function ReviewPage() {
	useBreadcrumbs([
		{ label: m["nav.item.vocabulary"](), to: APP_ROUTES.VOCABULARY.LIST },
		{ label: m["vocabulary.review.title"]() },
	]);
	return (
		<PageLayout
			action={
				<BackButton
					to={APP_ROUTES.VOCABULARY.LIST}
					label={m["common.actions.back"]()}
				/>
			}
		>
			<ReviewSession />
		</PageLayout>
	);
}
