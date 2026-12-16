import { useAuth } from "@clerk/tanstack-react-start";
import { useQuery } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { BookOpen } from "lucide-react";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { ExamHub } from "#/features/exams/components/list/exam-hub";
import { examCategoriesQueryOptions } from "#/features/exams/queries";
import { ApiError } from "#/lib/api/api";
import { m } from "#/paraglide/messages";

export const Route = createFileRoute("/_app/exams/toeic/")({
	component: ToeicHubPage,
});

function retryHubRead(count: number, error: unknown) {
	return (
		!(error instanceof ApiError && [401, 404, 409].includes(error.status)) &&
		count < 3
	);
}

function ToeicHubPage() {
	useBreadcrumbs([{ label: m["exams.toeic.hub.title"]() }]);
	const { isLoaded } = useAuth();
	const {
		data: categories,
		isLoading,
		isError,
		isFetching,
		refetch,
	} = useQuery({
		...examCategoriesQueryOptions({ type: "toeic" }),
		enabled: isLoaded,
		retry: retryHubRead,
	});

	return (
		<ExamHub
			examType="toeic"
			copy={{
				title: m["exams.toeic.hub.title"](),
				description: m["exams.toeic.hub.description"](),
				historyLabel: m["exams.toeic.hub.historyButton"](),
				loadFailed: m["exams.toeic.hub.load.categoriesFailed"](),
				retryLabel: m["exams.toeic.hub.load.retry"](),
				emptyTitle: m["exams.toeic.hub.emptyTitle"](),
				emptyDesc: m["exams.toeic.hub.emptyDesc"](),
			}}
			categories={categories ?? []}
			buildItem={(category, iconBgColor) => ({
				slug: category.slug,
				title: category.title,
				badges: [
					{ label: category.type.toUpperCase(), tone: "muted" as const },
				],
				testsCountLabel: m["exams.toeic.hub.testsCount"]({
					count: category.testsCount,
				}),
				attemptsCountLabel: m["exams.toeic.hub.attemptsCount"]({
					count: category.attemptsCount,
				}),
				startLabel: m["exams.toeic.hub.startPractice"](),
				icon: <BookOpen className="size-7 md:size-8" />,
				iconBgColor,
			})}
			isLoading={isLoading}
			isError={isError}
			retryPending={isFetching}
			onRetry={() => void refetch()}
		/>
	);
}
