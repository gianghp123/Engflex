import { createFileRoute } from "@tanstack/react-router";
import { APP_ROUTES } from "#/app/app-route";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { UserSubscriptionDetail } from "#/features/admin/users/components/user-subscription-detail";
import { m } from "#/paraglide/messages";

export const Route = createFileRoute("/admin/users/$userId")({
	component: AdminUserSubscriptionDetail,
});

function AdminUserSubscriptionDetail() {
	const { userId } = Route.useParams();
	useBreadcrumbs([
		{ label: m["admin.nav.overview"](), to: APP_ROUTES.ADMIN.OVERVIEW },
		{ label: m["admin.nav.users"](), to: APP_ROUTES.ADMIN.USERS },
		{ label: m["admin.users.subscriptionDetail.title"]() },
	]);
	return (
		<div className="container-content flex flex-col gap-4 py-8">
			<h1 className="text-[28px] leading-[36px] font-bold text-foreground">
				{m["admin.users.subscriptionDetail.title"]()}
			</h1>
			<UserSubscriptionDetail userId={userId} />
		</div>
	);
}
