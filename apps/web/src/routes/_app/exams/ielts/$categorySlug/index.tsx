import { createFileRoute, notFound, redirect } from "@tanstack/react-router";
import { APP_ROUTES } from "#/app/app-route";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import {
	ExamTestList,
	ExamTestListPending,
} from "#/features/exams/components/list/exam-test-list";
import {
	examCategoriesQueryOptions,
	examTestsQueryOptions,
} from "#/features/exams/queries";
import { loadOr404 } from "#/lib/router/route-loader";
import { parsePage } from "#/lib/router/search-params";
import { m } from "#/paraglide/messages";

const PAGE_SIZE = 10;

export const Route = createFileRoute("/_app/exams/ielts/$categorySlug/")({
	validateSearch: (search: Record<string, unknown>): { page?: number } => ({
		page: parsePage(search.page),
	}),
	loaderDeps: ({ search }) => ({ page: search.page ?? 1 }),
	loader: async ({
		context: { queryClient },
		params: { categorySlug },
		deps: { page },
	}) => {
		const categories = await loadOr404(
			queryClient,
			examCategoriesQueryOptions({ type: "ielts" }),
		);
		const category = categories.find((item) => item.slug === categorySlug);
		if (!category) throw notFound();

		const tests = await loadOr404(
			queryClient,
			examTestsQueryOptions(category.id, { page, pageSize: PAGE_SIZE }),
		);
		const lastPage = Math.max(1, tests.pagination.totalPages);
		if (page > lastPage) {
			throw redirect({
				to: APP_ROUTES.EXAMS.IELTS.CATEGORY,
				params: { categorySlug },
				search: { page: lastPage },
				replace: true,
			});
		}
		return { category, tests };
	},
	pendingComponent: ExamTestListPending,
	component: IeltsCategoryDetailPage,
});

function IeltsCategoryDetailPage() {
	const { category, tests } = Route.useLoaderData();
	const navigate = Route.useNavigate();
	const { pagination, items } = tests;
	useBreadcrumbs([
		{ label: m["exams.ielts.hub.title"](), to: APP_ROUTES.EXAMS.IELTS.LIST },
		{ label: category.title },
	]);

	return (
		<ExamTestList
			examType="ielts"
			backLabel={m["exams.ielts.category.back"]()}
			title={category.title}
			badge={category.subType}
			testsTitle={m["exams.ielts.category.testsListTitle"]()}
			emptyTitle={m["exams.ielts.category.emptyTitle"]()}
			emptyDesc={m["exams.ielts.category.emptyDesc"]()}
			items={items.map((test) => ({
				slug: test.slug,
				categorySlug: category.slug,
				title: test.title,
				badge: test.skill,
				questionsCountLabel: m["exams.ielts.category.questionsCount"]({
					count:
						test.ieltsContent?.sections.reduce(
							(sum, section) => sum + section.questionCount,
							0,
						) ?? 40,
				}),
				durationMinutesLabel: m["exams.ielts.category.durationMinutes"]({
					count: test.skill === "listening" ? 40 : 60,
				}),
				viewDetailLabel: m["exams.ielts.category.viewDetail"](),
			}))}
			pagination={pagination}
			onPageChange={(page) => {
				void navigate({ search: { page } });
			}}
			pagerSummary={
				pagination.totalPages > 1
					? m["exams.ielts.category.pagination.range"]({
							from: (pagination.page - 1) * PAGE_SIZE + 1,
							to: Math.min(pagination.page * PAGE_SIZE, pagination.total),
							total: pagination.total,
						})
					: m["exams.ielts.category.pagination.all"]({
							count: pagination.total,
						})
			}
		/>
	);
}
