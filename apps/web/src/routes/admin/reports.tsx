import { createFileRoute } from "@tanstack/react-router";
import { APP_ROUTES } from "#/app/app-route";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { ReportsPanel } from "#/features/admin/reports/components/reports-panel";
import { m } from "#/paraglide/messages";

export const Route = createFileRoute("/admin/reports")({
	component: AdminReports,
});

function AdminReports() {
	useBreadcrumbs([
		{ label: m["admin.nav.overview"](), to: APP_ROUTES.ADMIN.OVERVIEW },
		{ label: m["admin.nav.reports"]() },
	]);
	return (
		<div className="container-content flex flex-col gap-4 py-8">
			<div>
				<h1 className="text-[28px] leading-[36px] font-bold text-foreground">
					{m["admin.reports.title"]()}
				</h1>
				<p className="text-sm text-muted-foreground">
					{m["admin.reports.description"]()}
				</p>
			</div>
			<ReportsPanel />
		</div>
	);
}
