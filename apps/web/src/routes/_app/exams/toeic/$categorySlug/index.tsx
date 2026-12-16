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

export const Route = createFileRoute("/_app/exams/toeic/$categorySlug/")({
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
			examCategoriesQueryOptions({ type: "toeic" }),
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
				to: APP_ROUTES.EXAMS.TOEIC.CATEGORY,
				params: { categorySlug },
				search: { page: lastPage },
				replace: true,
			});
		}
		return { category, tests };
	},
	pendingComponent: ExamTestListPending,
	component: ToeicCategoryDetailPage,
});

function ToeicCategoryDetailPage() {
	const { category, tests } = Route.useLoaderData();
	const navigate = Route.useNavigate();
	const { pagination, items } = tests;
	useBreadcrumbs([
		{ label: m["exams.toeic.hub.title"](), to: APP_ROUTES.EXAMS.TOEIC.LIST },
		{ label: category.title },
	]);

	return (
		<ExamTestList
			examType="toeic"
			backLabel={m["exams.toeic.category.back"]()}
			title={category.title}
			badge={category.type.toUpperCase()}
			testsTitle={m["exams.toeic.category.testsListTitle"]()}
			emptyTitle={m["exams.toeic.category.empty.title"]()}
			emptyDesc={m["exams.toeic.category.empty.body"]()}
			items={items.map((test) => ({
				slug: test.slug,
				categorySlug: category.slug,
				title: test.title,
				questionsCountLabel: m["exams.toeic.category.questionsCount"]({
					count: (test.content?.parts ?? []).reduce(
						(total, part) => total + part.questionCount,
						0,
					),
				}),
				attemptsCountLabel: m["exams.toeic.hub.attemptsCount"]({
					count: test.attemptsCount,
				}),
				durationMinutesLabel: m["exams.toeic.category.durationMinutes"]({
					count: test.durationMinutes,
				}),
				viewDetailLabel: m["exams.toeic.category.viewDetail"](),
			}))}
			pagination={pagination}
			onPageChange={(page) => {
				void navigate({ search: { page } });
			}}
			pagerSummary={
				pagination.totalPages > 1
					? m["exams.toeic.category.pagination.range"]({
							from: (pagination.page - 1) * PAGE_SIZE + 1,
							to: Math.min(pagination.page * PAGE_SIZE, pagination.total),
							total: pagination.total,
						})
					: m["exams.toeic.category.pagination.all"]({
							count: pagination.total,
						})
			}
		/>
	);
}
