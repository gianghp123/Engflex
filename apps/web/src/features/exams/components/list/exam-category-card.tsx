import type { ExamType } from "@engflex/contracts";
import { Link } from "@tanstack/react-router";
import { ArrowRight, BookOpen, Users } from "lucide-react";
import type { ReactNode } from "react";
import { APP_ROUTES } from "#/app/app-route";
import { Skeleton } from "#/components/ui/skeleton";

export const EXAM_CATEGORY_COLORS = [
	"bg-[#0284c7]",
	"bg-[#ea580c]",
	"bg-[#9333ea]",
	"bg-[#2563eb]",
];

export interface ExamCategoryCardBadge {
	label: string;
	tone?: "primary" | "muted";
}

export interface ExamCategoryCardItem {
	slug: string;
	title: string;
	badges: ExamCategoryCardBadge[];
	testsCountLabel: string;
	attemptsCountLabel?: string;
	startLabel: string;
	icon: ReactNode;
	iconBgColor: string;
}

export function ExamCategoryCard({
	examType,
	item,
}: {
	examType: ExamType;
	item: ExamCategoryCardItem;
}) {
	const categoryRoute =
		examType === "ielts"
			? APP_ROUTES.EXAMS.IELTS.CATEGORY
			: APP_ROUTES.EXAMS.TOEIC.CATEGORY;

	return (
		<div className="relative flex items-center justify-between gap-4 rounded-2xl border border-border/80 bg-card p-5 shadow-sm transition-all hover:border-primary/40 hover:shadow-md">
			<div className="flex min-w-0 flex-1 flex-col gap-3">
				<h3 className="truncate text-base font-bold text-card-foreground md:text-lg">
					{item.title}
				</h3>

				<div className="flex flex-wrap items-center gap-1.5">
					{item.badges.map((badge) => (
						<span
							key={badge.label}
							className={
								badge.tone === "primary"
									? "inline-flex items-center rounded-md bg-primary/10 px-2 py-0.5 text-xs font-semibold text-primary uppercase"
									: "inline-flex items-center rounded-md bg-muted px-2 py-0.5 text-xs font-semibold text-muted-foreground uppercase"
							}
						>
							{badge.label}
						</span>
					))}
				</div>

				<div className="flex flex-wrap items-center gap-4 text-xs text-muted-foreground md:text-sm">
					<span className="inline-flex items-center gap-1.5">
						<BookOpen className="size-4" aria-hidden="true" />
						{item.testsCountLabel}
					</span>
					{item.attemptsCountLabel && (
						<span className="inline-flex items-center gap-1.5">
							<Users className="size-4" aria-hidden="true" />
							{item.attemptsCountLabel}
						</span>
					)}
				</div>

				<div className="pt-1">
					<Link
						to={categoryRoute}
						params={{ categorySlug: item.slug }}
						className="inline-flex items-center gap-1.5 text-sm font-bold text-foreground transition-colors hover:text-primary"
					>
						<span>{item.startLabel}</span>
						<ArrowRight className="size-4" aria-hidden="true" />
					</Link>
				</div>
			</div>

			<div
				className={`flex size-14 shrink-0 items-center justify-center rounded-2xl text-white shadow-sm md:size-16 ${item.iconBgColor}`}
				aria-hidden="true"
			>
				{item.icon}
			</div>
		</div>
	);
}

export function ExamCategoryCardSkeleton() {
	return (
		<div className="flex items-center justify-between gap-4 rounded-2xl border border-border/80 bg-card p-5 shadow-sm">
			<div className="flex min-w-0 flex-1 flex-col gap-3">
				<Skeleton className="h-6 w-3/4 rounded-md" />
				<div className="flex gap-1.5">
					<Skeleton className="h-4 w-14 rounded-md" />
					<Skeleton className="h-4 w-14 rounded-md" />
				</div>
				<div className="flex gap-4">
					<Skeleton className="h-4 w-20 rounded-md" />
					<Skeleton className="h-4 w-24 rounded-md" />
				</div>
				<Skeleton className="h-4 w-28 rounded-md" />
			</div>
			<Skeleton className="size-14 shrink-0 rounded-2xl md:size-16" />
		</div>
	);
}
