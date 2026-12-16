import type { ExamType } from "@engflex/contracts";
import { createFileRoute } from "@tanstack/react-router";
import { APP_ROUTES } from "#/app/app-route";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { AdminExams } from "#/features/admin/exams/components/admin-exams";
import { parsePage } from "#/lib/router/search-params";
import { m } from "#/paraglide/messages";

export const Route = createFileRoute("/admin/exams")({
	validateSearch: (
		search: Record<string, unknown>,
	): { type: ExamType; categoryId?: string; page?: number } => ({
		type: search.type === "ielts" ? "ielts" : "toeic",
		categoryId:
			typeof search.categoryId === "string" ? search.categoryId : undefined,
		page: parsePage(search.page),
	}),
	component: AdminExamsPage,
});

function AdminExamsPage() {
	useBreadcrumbs([
		{ label: m["admin.nav.overview"](), to: APP_ROUTES.ADMIN.OVERVIEW },
		{ label: m["admin.nav.exams"]() },
	]);
	const { type, categoryId, page } = Route.useSearch();
	const navigate = Route.useNavigate();
	return (
		<AdminExams
			examType={type}
			categoryId={categoryId}
			page={page ?? 1}
			onNavigate={(next) => {
				void navigate({
					search: {
						type: next.type ?? type,
						categoryId: next.categoryId,
						page: next.page ?? 1,
					},
				});
			}}
		/>
	);
}
