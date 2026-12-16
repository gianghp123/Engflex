import type { ExamType, Pagination } from "@engflex/contracts";
import type { ReactNode } from "react";
import { APP_ROUTES } from "#/app/app-route";
import { BackButton } from "#/components/common/back-button";
import { CardShell } from "#/components/common/card-shell";
import { PageLayout } from "#/components/common/page-layout";
import { Pager } from "#/components/common/pager";
import {
	Empty,
	EmptyDescription,
	EmptyHeader,
	EmptyTitle,
} from "#/components/ui/empty";
import { Skeleton } from "#/components/ui/skeleton";
import { ExamTestCard, type ExamTestCardItem } from "./exam-test-card";

export function ExamTestListPending() {
	return (
		<PageLayout>
			<CardShell
				pending
				skeleton={<Skeleton className="h-36 w-full rounded-xl" />}
				className="p-6"
			/>
			<div className="flex flex-col gap-3">
				{[0, 1, 2, 3].map((card) => (
					<CardShell
						key={card}
						pending
						skeleton={
							<>
								<Skeleton className="h-5 w-3/4" />
								<Skeleton className="mt-4 h-4 w-1/2" />
								<Skeleton className="mt-4 ml-auto h-8 w-28" />
							</>
						}
						className="p-5"
					/>
				))}
			</div>
		</PageLayout>
	);
}

export function ExamTestList({
	examType,
	backLabel,
	title,
	badge,
	testsTitle,
	emptyTitle,
	emptyDesc,
	items,
	pagination,
	onPageChange,
	pagerSummary,
}: {
	examType: ExamType;
	backLabel: string;
	title: string;
	badge?: string | null;
	testsTitle: string;
	emptyTitle: string;
	emptyDesc: string;
	items: ExamTestCardItem[];
	pagination: Pagination;
	onPageChange: (page: number) => void;
	pagerSummary?: ReactNode;
}) {
	const listRoute =
		examType === "ielts"
			? APP_ROUTES.EXAMS.IELTS.LIST
			: APP_ROUTES.EXAMS.TOEIC.LIST;

	return (
		<PageLayout>
			<div className="flex flex-col gap-6">
				<div>
					<BackButton to={listRoute} label={backLabel} />
					<div className="mt-3 flex flex-wrap items-center gap-3">
						<h1 className="text-2xl font-bold tracking-tight text-foreground md:text-3xl">
							{title}
						</h1>
						{badge && (
							<span className="rounded-md bg-primary/10 px-2.5 py-0.5 text-xs font-bold text-primary uppercase">
								{badge}
							</span>
						)}
					</div>
				</div>

				<div className="flex flex-col gap-4">
					<h2 className="text-xs font-bold uppercase tracking-wider text-muted-foreground">
						{testsTitle}
					</h2>

					{items.length === 0 ? (
						<Empty>
							<EmptyHeader>
								<EmptyTitle>{emptyTitle}</EmptyTitle>
								<EmptyDescription>{emptyDesc}</EmptyDescription>
							</EmptyHeader>
						</Empty>
					) : (
						<>
							<div className="flex flex-col gap-3">
								{items.map((test) => (
									<ExamTestCard
										key={test.slug}
										examType={examType}
										item={test}
									/>
								))}
							</div>
							<Pager
								page={pagination.page}
								totalPages={pagination.totalPages}
								onPageChange={onPageChange}
								summary={pagerSummary}
							/>
						</>
					)}
				</div>
			</div>
		</PageLayout>
	);
}
