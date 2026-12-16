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
import { parseValidDate } from "#/lib/parse-date";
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

interface SubscriptionWindow {
	/** Days-remaining caption, floored at "expires today"/"expired" rather
	 *  than going negative. */
	caption: string;
	dateLabel: string | null;
	/** % of the plan window still left (ring fullness, "drains toward empty"
	 *  like the AI-credits ring). Null when either edge is missing — the
	 *  card then renders without a ring at all, never a guessed shape. */
	remainingPct: number | null;
}

function subscriptionWindow(
	startedAt?: string,
	expiresAt?: string,
): SubscriptionWindow {
	const start = parseValidDate(startedAt);
	const expires = parseValidDate(expiresAt);

	let caption: string;
	if (!expires) {
		caption = m["payments.usage.subscription.noExpiry"]();
	} else {
		const daysLeft = Math.ceil(
			(expires.getTime() - Date.now()) / (1000 * 60 * 60 * 24),
		);
		if (daysLeft < 0) caption = m["payments.usage.subscription.expired"]();
		else if (daysLeft === 0)
			caption = m["payments.usage.subscription.expiresToday"]();
		else
			caption = m["payments.usage.subscription.daysLeft"]({ days: daysLeft });
	}

	const dateLabel = expires
		? m["payments.usage.subscription.expiresOn"]({
				date: expires.toLocaleDateString(getLocale()),
			})
		: null;

	const remainingPct =
		!start || !expires || expires.getTime() <= start.getTime()
			? null
			: Math.min(
					100,
					Math.max(
						0,
						((expires.getTime() - Date.now()) /
							(expires.getTime() - start.getTime())) *
							100,
					),
				);

	return { caption, dateLabel, remainingPct };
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
	const unlimited = query.data?.plan === "admin";
	const subscription = query.data
		? subscriptionWindow(query.data.startedAt, query.data.expiresAt)
		: null;
	const paidThroughDate = parseValidDate(query.data?.paidThrough);
	const expiryDate = parseValidDate(query.data?.expiresAt);
	const showPaidThrough = Boolean(
		paidThroughDate &&
			(!expiryDate || paidThroughDate.getTime() > expiryDate.getTime()),
	);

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
								subscription?.remainingPct == null ? null : (
									<ProgressRing
										tone="accuracy"
										value={subscription.remainingPct}
									/>
								)
							}
						>
							<span className="text-xs text-muted-foreground">
								{subscription?.caption}
								{subscription?.dateLabel ? ` · ${subscription.dateLabel}` : ""}
								{showPaidThrough && paidThroughDate
									? ` · ${m["payments.usage.plan.paidThrough"]({
											date: paidThroughDate.toLocaleDateString(getLocale()),
										})}`
									: ""}
							</span>
						</StatCard>
						<StatCard
							title={m["payments.usage.balance.creditsTitle"]()}
							value={
								unlimited
									? m["payments.usage.balance.unlimited"]()
									: credits
										? m["payments.usage.balance.creditsValue"]({
												remaining: credits.remaining,
												limit: credits.limit,
											})
										: "–"
							}
							aside={
								unlimited ? (
									<ProgressRing value={100} />
								) : credits ? (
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
							{unlimited ? null : (
								<span className="text-xs text-muted-foreground">
									{resetLabel(credits?.resetAt)}
								</span>
							)}
						</StatCard>
					</div>
					{query.data.upcoming && query.data.upcoming.length > 0 ? (
						<section className="flex flex-col gap-3">
							<h2 className="text-base font-bold">
								{m["payments.usage.upcoming.title"]()}
							</h2>
							<CardShell className="p-4 sm:p-6">
								<ul className="flex flex-col gap-2">
									{query.data.upcoming.map((window) => {
										const start = parseValidDate(window.startedAt);
										const end = parseValidDate(window.expiresAt);
										return (
											<li
												key={`${window.plan}-${window.startedAt ?? ""}`}
												className="flex flex-wrap items-center justify-between gap-2 text-sm"
											>
												<span className="font-medium">
													{planLabel(window.plan)}
												</span>
												<span className="text-muted-foreground">
													{m["payments.usage.upcoming.window"]({
														start: start
															? start.toLocaleDateString(getLocale())
															: "–",
														end: end
															? end.toLocaleDateString(getLocale())
															: "–",
													})}
												</span>
											</li>
										);
									})}
								</ul>
							</CardShell>
						</section>
					) : null}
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
