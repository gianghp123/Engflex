import type {
	AccessAction,
	PlanKey,
	UsageEventStatus,
} from "@engflex/contracts";
import { ACCESS_ACTION_VALUES } from "@engflex/contracts";
import { useEffect } from "react";
import { CardShell } from "#/components/common/card-shell";
import { ProgressRing, StatCard } from "#/components/common/stat-card";
import { Button } from "#/components/ui/button";
import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "#/components/ui/select";
import { Skeleton } from "#/components/ui/skeleton";
import {
	Table,
	TableBody,
	TableCell,
	TableHead,
	TableHeader,
	TableRow,
} from "#/components/ui/table";
import {
	CreditGuideButton,
	CreditGuideDialog,
} from "#/features/payments/components/credit-guide-dialog";
import {
	UsageHistoryList,
	usageActionLabel,
} from "#/features/payments/components/usage/usage-history-list";
import {
	type UsageFilters,
	useMyUsage,
} from "#/features/payments/entitlements";
import { useCreditGuide } from "#/features/payments/hooks/use-credit-guide";
import { RANGE_VALUES, type RangeParam } from "#/lib/date-range";
import { m } from "#/paraglide/messages";
import { getLocale } from "#/paraglide/runtime";

const PAGE_SIZE = 10;

const RANGE_LABEL: Record<RangeParam, () => string> = {
	all: m["payments.usage.filters.rangeAll"],
	"7d": m["payments.usage.filters.range7d"],
	"30d": m["payments.usage.filters.range30d"],
	"90d": m["payments.usage.filters.range90d"],
};

/** Shape-matched pending frame for a balance card: title, metric, caption,
 *  and the ring the loaded card carries in its aside slot. */
function BalanceSkeleton() {
	return (
		<>
			<div className="flex min-w-0 flex-1 flex-col gap-2">
				<Skeleton className="h-3 w-20" />
				<Skeleton className="h-7 w-24" />
				<Skeleton className="h-3 w-28" />
			</div>
			<Skeleton className="size-16 rounded-full" />
		</>
	);
}

/** The one place an ISO date string from the wire gets parsed-and-validated
 *  for display — every date-ish label below calls this instead of repeating
 *  `new Date(...)` + `Number.isNaN` on its own. */
function parseValidDate(value?: string): Date | null {
	if (!value) return null;
	const date = new Date(value);
	return Number.isNaN(date.getTime()) ? null : date;
}

function resetLabel(resetAt?: string): string {
	const date = parseValidDate(resetAt);
	if (!date) return m["payments.usage.balance.noReset"]();
	return m["payments.usage.balance.resetOn"]({
		date: date.toLocaleDateString(getLocale()),
	});
}

function planLabel(plan: PlanKey): string {
	switch (plan) {
		case "free":
			return m["payments.usage.plan.free"]();
		case "1m":
			return m["payments.pricing.plan.1m"]();
		case "3m":
			return m["payments.pricing.plan.3m"]();
		case "12m":
			return m["payments.pricing.plan.12m"]();
		case "admin":
			return m["payments.usage.plan.admin"]();
	}
}

/** Days remaining caption, floored at "expires today"/"expired" rather than
 *  going negative — same rounding the countdown bar below uses. */
function subscriptionCaption(expiresAt?: string): string {
	const expires = parseValidDate(expiresAt);
	if (!expires) return m["payments.usage.subscription.noExpiry"]();
	const daysLeft = Math.ceil(
		(expires.getTime() - Date.now()) / (1000 * 60 * 60 * 24),
	);
	if (daysLeft < 0) return m["payments.usage.subscription.expired"]();
	if (daysLeft === 0) return m["payments.usage.subscription.expiresToday"]();
	return m["payments.usage.subscription.daysLeft"]({ days: daysLeft });
}

function subscriptionDateLabel(expiresAt?: string): string | null {
	const expires = parseValidDate(expiresAt);
	if (!expires) return null;
	return m["payments.usage.subscription.expiresOn"]({
		date: expires.toLocaleDateString(getLocale()),
	});
}

/** % of the plan window still left (ring fullness), the same "drains toward
 *  empty" convention the AI-credits ring uses. Null when either edge of the
 *  window is missing — the card then renders without a ring at all, never a
 *  guessed shape. */
function subscriptionRemainingPct(
	startedAt?: string,
	expiresAt?: string,
): number | null {
	const start = parseValidDate(startedAt);
	const end = parseValidDate(expiresAt);
	if (!start || !end || end.getTime() <= start.getTime()) return null;
	const pct =
		((end.getTime() - Date.now()) / (end.getTime() - start.getTime())) * 100;
	return Math.min(100, Math.max(0, pct));
}

function UsagePending() {
	return (
		<>
			<div className="grid gap-4 md:grid-cols-2">
				{[0, 1].map((card) => (
					<StatCard
						key={card}
						title=""
						value=""
						pending
						skeleton={<BalanceSkeleton />}
					/>
				))}
			</div>
			<CardShell
				pending
				className="p-4 sm:p-6"
				skeleton={<Skeleton className="h-40 w-full" />}
			/>
			<CardShell
				pending
				className="p-4 sm:p-6"
				skeleton={<Skeleton className="h-64 w-full" />}
			/>
		</>
	);
}

/** The caller's usage surface: the balance card, the per-action costs
 *  table (numbers always from the response, never hardcoded), and the
 *  paginated charge history. Errors render inline with a retry — the same
 *  convention as the sibling authed pages (pricing, notes). */
export function UsagePage({
	page,
	range,
	filters,
	onPageChange,
	onFiltersChange,
}: {
	page: number;
	range: RangeParam;
	filters: UsageFilters;
	onPageChange: (page: number, opts?: { replace?: boolean }) => void;
	onFiltersChange: (range: RangeParam, filters: UsageFilters) => void;
}) {
	const query = useMyUsage(page, PAGE_SIZE, filters);
	const guide = useCreditGuide();
	const total = query.data?.history.total ?? 0;
	const historyPageSize = query.data?.history.pageSize ?? PAGE_SIZE;
	const lastPage = Math.max(1, Math.ceil(total / historyPageSize));

	useEffect(() => {
		if (query.data && page > lastPage) {
			onPageChange(lastPage, { replace: true });
		}
	}, [query.data, page, lastPage, onPageChange]);

	const counters = query.data?.counters ?? [];
	const credits = counters.find((counter) => counter.counter === "ai_credit");
	const subscriptionPct = query.data
		? subscriptionRemainingPct(query.data.startedAt, query.data.expiresAt)
		: null;
	const subscriptionDate = query.data
		? subscriptionDateLabel(query.data.expiresAt)
		: null;

	return (
		<div className="flex flex-col gap-6">
			<div className="flex items-start justify-between gap-3">
				<div>
					<h1 className="text-2xl font-bold">{m["payments.usage.title"]()}</h1>
					<p className="mt-1 text-muted-foreground">
						{m["payments.usage.subtitle"]()}
					</p>
				</div>
				{query.data ? (
					<CreditGuideButton onClick={() => guide.setOpen(true)} />
				) : null}
			</div>
			<div className="flex flex-wrap items-center gap-3">
				<Select
					value={filters.action ?? "all"}
					onValueChange={(value) =>
						onFiltersChange(range, {
							...filters,
							action: value === "all" ? undefined : (value as AccessAction),
						})
					}
				>
					<SelectTrigger className="w-48">
						<SelectValue />
					</SelectTrigger>
					<SelectContent>
						<SelectItem value="all">
							{m["payments.usage.filters.allActions"]()}
						</SelectItem>
						{ACCESS_ACTION_VALUES.map((action) => (
							<SelectItem key={action} value={action}>
								{usageActionLabel(action)}
							</SelectItem>
						))}
					</SelectContent>
				</Select>
				<Select
					value={filters.status ?? "all"}
					onValueChange={(value) =>
						onFiltersChange(range, {
							...filters,
							status: value === "all" ? undefined : (value as UsageEventStatus),
						})
					}
				>
					<SelectTrigger className="w-40">
						<SelectValue />
					</SelectTrigger>
					<SelectContent>
						<SelectItem value="all">
							{m["payments.usage.filters.allStatuses"]()}
						</SelectItem>
						<SelectItem value="committed">
							{m["payments.usage.filters.committed"]()}
						</SelectItem>
						<SelectItem value="reserved">
							{m["payments.usage.filters.reserved"]()}
						</SelectItem>
					</SelectContent>
				</Select>
				<Select
					value={range}
					onValueChange={(value) =>
						onFiltersChange(value as RangeParam, filters)
					}
				>
					<SelectTrigger className="w-40">
						<SelectValue />
					</SelectTrigger>
					<SelectContent>
						{RANGE_VALUES.map((value) => (
							<SelectItem key={value} value={value}>
								{RANGE_LABEL[value]()}
							</SelectItem>
						))}
					</SelectContent>
				</Select>
			</div>
			{query.isPending ? (
				<UsagePending />
			) : query.isError || !query.data ? (
				<CardShell className="flex flex-col items-start gap-3 p-5">
					<p role="alert" className="text-destructive">
						{m["payments.usage.error"]()}
					</p>
					<Button
						type="button"
						variant="outline"
						disabled={query.isFetching}
						onClick={() => void query.refetch()}
					>
						{m["payments.usage.retry"]()}
					</Button>
				</CardShell>
			) : (
				<>
					<div className="grid gap-4 md:grid-cols-2">
						<StatCard
							title={m["payments.usage.plan.title"]()}
							value={planLabel(query.data.plan)}
							aside={
								subscriptionPct === null ? null : (
									<ProgressRing tone="accuracy" value={subscriptionPct} />
								)
							}
						>
							<span className="text-xs text-muted-foreground">
								{subscriptionCaption(query.data.expiresAt)}
								{subscriptionDate ? ` · ${subscriptionDate}` : ""}
							</span>
						</StatCard>
						<StatCard
							title={m["payments.usage.balance.creditsTitle"]()}
							value={
								credits
									? m["payments.usage.balance.creditsValue"]({
											remaining: credits.remaining,
											limit: credits.limit,
										})
									: "–"
							}
							aside={
								credits ? (
									<ProgressRing
										value={
											credits.limit > 0
												? (credits.remaining / credits.limit) * 100
												: 0
										}
									/>
								) : null
							}
						>
							<span className="text-xs text-muted-foreground">
								{resetLabel(credits?.resetAt)}
							</span>
						</StatCard>
					</div>
					<section className="flex flex-col gap-3">
						<h2 className="text-base font-bold">
							{m["payments.usage.costs.title"]()}
						</h2>
						<CardShell className="p-4 sm:p-6">
							<Table>
								<TableHeader>
									<TableRow>
										<TableHead>{m["payments.usage.costs.action"]()}</TableHead>
										<TableHead className="text-right">
											{m["payments.usage.costs.credits"]()}
										</TableHead>
									</TableRow>
								</TableHeader>
								<TableBody>
									{query.data.costs.map((cost) => (
										<TableRow key={cost.action}>
											<TableCell>{usageActionLabel(cost.action)}</TableCell>
											<TableCell className="text-right tabular-nums">
												{cost.credits}
											</TableCell>
										</TableRow>
									))}
								</TableBody>
							</Table>
						</CardShell>
					</section>
					<UsageHistoryList
						items={query.data.history.items}
						page={page}
						pageSize={historyPageSize}
						total={total}
						onPageChange={(next) => onPageChange(next)}
					/>
				</>
			)}
			{query.data ? (
				<CreditGuideDialog
					open={guide.open}
					onClose={guide.close}
					costs={query.data.costs}
				/>
			) : null}
		</div>
	);
}
