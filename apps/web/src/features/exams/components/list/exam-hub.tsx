import type { ExamCategory, ExamType } from "@engflex/contracts";
import { Link } from "@tanstack/react-router";
import { History } from "lucide-react";
import { APP_ROUTES } from "#/app/app-route";
import { MoMascot } from "#/components/common/mo-mascot";
import { PageLayout } from "#/components/common/page-layout";
import { SubmitButton } from "#/components/common/submit-button";
import { Button } from "#/components/ui/button";
import {
	EXAM_CATEGORY_COLORS,
	ExamCategoryCard,
	type ExamCategoryCardItem,
	ExamCategoryCardSkeleton,
} from "./exam-category-card";

export interface ExamHubCopy {
	title: string;
	description: string;
	historyLabel: string;
	loadFailed: string;
	retryLabel: string;
	emptyTitle: string;
	emptyDesc: string;
}

export interface ExamHubFilters {
	value: string;
	options: { value: string; label: string }[];
	onChange: (value: string) => void;
}

export function ExamHub({
	examType,
	copy,
	categories,
	buildItem,
	filters,
	isLoading,
	isError,
	retryPending,
	onRetry,
}: {
	examType: ExamType;
	copy: ExamHubCopy;
	categories: ExamCategory[];
	buildItem: (
		category: ExamCategory,
		iconBgColor: string,
	) => ExamCategoryCardItem;
	filters?: ExamHubFilters;
	isLoading: boolean;
	isError: boolean;
	retryPending: boolean;
	onRetry: () => void;
}) {
	const historyRoute =
		examType === "ielts"
			? APP_ROUTES.EXAMS.IELTS.HISTORY
			: APP_ROUTES.EXAMS.TOEIC.HISTORY;

	return (
		<PageLayout
			hero={{
				icon: <MoMascot variant="nice" size={84} />,
				title: copy.title,
				description: copy.description,
			}}
		>
			<div className="flex flex-wrap items-center gap-2 sm:justify-end">
				<Button asChild variant="outline">
					<Link to={historyRoute}>
						<History data-icon="inline-start" aria-hidden="true" />
						{copy.historyLabel}
					</Link>
				</Button>
			</div>

			{filters && (
				<div className="flex flex-wrap items-center gap-2 border-b border-border/60 pb-4">
					{filters.options.map((option) => (
						<Button
							key={option.value}
							variant={filters.value === option.value ? "default" : "outline"}
							size="sm"
							onClick={() => filters.onChange(option.value)}
							className="rounded-full"
						>
							{option.label}
						</Button>
					))}
					<div className="mx-2 h-4 w-px bg-border/80" />
				</div>
			)}

			{isLoading ? (
				<div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
					{[1, 2, 3, 4, 5, 6].map((i) => (
						<ExamCategoryCardSkeleton key={i} />
					))}
				</div>
			) : isError ? (
				<div className="flex flex-col items-center justify-center gap-3 rounded-2xl border border-border/80 bg-card p-10 text-center">
					<p className="text-sm font-medium text-destructive">
						{copy.loadFailed}
					</p>
					<SubmitButton
						variant="outline"
						size="sm"
						pending={retryPending}
						onClick={onRetry}
						className="rounded-lg"
					>
						{copy.retryLabel}
					</SubmitButton>
				</div>
			) : categories.length === 0 ? (
				<div className="flex flex-col items-center justify-center gap-4 rounded-3xl border border-dashed border-border/80 bg-card/50 p-12 text-center">
					<MoMascot variant="confused" className="size-24" />
					<div className="flex flex-col gap-1">
						<h3 className="text-lg font-bold text-foreground">
							{copy.emptyTitle}
						</h3>
						<p className="max-w-md text-sm text-muted-foreground">
							{copy.emptyDesc}
						</p>
					</div>
				</div>
			) : (
				<div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
					{categories.map((category, index) => (
						<ExamCategoryCard
							key={category.id}
							examType={examType}
							item={buildItem(
								category,
								EXAM_CATEGORY_COLORS[index % EXAM_CATEGORY_COLORS.length] ??
									"bg-primary",
							)}
						/>
					))}
				</div>
			)}
		</PageLayout>
	);
}
