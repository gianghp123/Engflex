import { useQuery } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { GraduationCap } from "lucide-react";
import { useState } from "react";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { ExamHub } from "#/features/exams/components/list/exam-hub";
import { examCategoriesQueryOptions } from "#/features/exams/queries";
import { m } from "#/paraglide/messages";

export const Route = createFileRoute("/_app/exams/ielts/")({
	component: IeltsHubPage,
});

function IeltsHubPage() {
	useBreadcrumbs([{ label: m["exams.ielts.hub.title"]() }]);
	const [subTypeFilter, setSubTypeFilter] = useState("all");

	const {
		data: categories,
		isLoading,
		isError,
		isFetching,
		refetch,
	} = useQuery(examCategoriesQueryOptions({ type: "ielts" }));

	const filteredCategories = (categories ?? []).filter((category) => {
		if (subTypeFilter !== "all" && category.subType !== subTypeFilter) {
			return false;
		}
		return true;
	});

	return (
		<ExamHub
			examType="ielts"
			copy={{
				title: m["exams.ielts.hub.title"](),
				description: m["exams.ielts.hub.description"](),
				historyLabel: m["exams.ielts.hub.historyButton"](),
				loadFailed: m["exams.ielts.hub.loadFailed"](),
				retryLabel: m["exams.ielts.hub.retry"](),
				emptyTitle: m["exams.ielts.hub.emptyTitle"](),
				emptyDesc: m["exams.ielts.hub.emptyDesc"](),
			}}
			filters={{
				value: subTypeFilter,
				options: [
					{ value: "all", label: m["exams.ielts.hub.filterAll"]() },
					{ value: "academic", label: m["exams.ielts.hub.filterAcademic"]() },
					{
						value: "general_training",
						label: m["exams.ielts.hub.filterGeneral"](),
					},
				],
				onChange: setSubTypeFilter,
			}}
			categories={filteredCategories}
			buildItem={(category, iconBgColor) => ({
				slug: category.slug,
				title: category.title,
				badges: [
					...(category.subType
						? [{ label: category.subType, tone: "primary" as const }]
						: []),
					{ label: "IELTS", tone: "muted" as const },
				],
				testsCountLabel: m["exams.ielts.hub.testsCount"]({
					count: category.testsCount ?? 0,
				}),
				startLabel: m["exams.ielts.hub.startPractice"](),
				icon: <GraduationCap className="size-7 md:size-8" />,
				iconBgColor,
			})}
			isLoading={isLoading}
			isError={isError}
			retryPending={isFetching}
			onRetry={() => void refetch()}
		/>
	);
}
