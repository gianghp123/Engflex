import type {
	AdminUsageCounter,
	AdminUsageEvent,
	PaymentTransaction,
	PaymentTransactionStatus,
	Subscription,
	SubscriptionStatus,
} from "@engflex/contracts";
import { Link } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import { APP_ROUTES } from "#/app/app-route";
import { Badge } from "#/components/ui/badge";
import { Button } from "#/components/ui/button";
import {
	DataTable,
	type DataTableColumn,
} from "#/features/admin/components/data-table";
import { useSubscriptionDetail } from "#/features/admin/users/queries";
import { m } from "#/paraglide/messages";

function formatDate(iso: string | undefined | null): string {
	if (!iso) return "—";
	return new Date(iso).toLocaleString();
}

function formatAmount(amount: number, currency: string): string {
	return `${new Intl.NumberFormat("vi-VN").format(amount)} ${currency}`;
}

function subscriptionStatusVariant(status: SubscriptionStatus) {
	if (status === "active") return "default" as const;
	if (status === "failed" || status === "cancelled")
		return "destructive" as const;
	return "secondary" as const;
}

function transactionStatusVariant(status: PaymentTransactionStatus) {
	if (status === "succeeded") return "default" as const;
	if (status === "failed") return "destructive" as const;
	return "secondary" as const;
}

/** A payment attempt flattened out of its parent subscription, tagged with
 *  that subscription's plan — the detail page shows every attempt across
 *  every subscription in one audit-trail table rather than nesting a table
 *  inside each subscription row (DataTable has no row-expansion). */
interface FlatTransaction extends PaymentTransaction {
	plan: Subscription["plan"];
}

export function UserSubscriptionDetail({ userId }: { userId: string }) {
	const query = useSubscriptionDetail(userId);
	const detail = query.data;

	const subscriptionColumns: DataTableColumn<Subscription>[] = [
		{
			id: "plan",
			header: m["admin.users.subscriptionDetail.columns.plan"](),
			cell: (row) => row.plan,
		},
		{
			id: "status",
			header: m["admin.users.subscriptionDetail.columns.status"](),
			cell: (row) => (
				<Badge variant={subscriptionStatusVariant(row.status)}>
					{row.status}
				</Badge>
			),
		},
		{
			id: "amount",
			header: m["admin.users.subscriptionDetail.columns.amount"](),
			cell: (row) => formatAmount(row.amount, row.currency),
		},
		{
			id: "startedAt",
			header: m["admin.users.subscriptionDetail.columns.started"](),
			cell: (row) => formatDate(row.startedAt),
		},
		{
			id: "expiresAt",
			header: m["admin.users.subscriptionDetail.columns.expires"](),
			cell: (row) => formatDate(row.expiresAt),
		},
		{
			id: "note",
			header: m["admin.users.subscriptionDetail.columns.note"](),
			wrap: true,
			cell: (row) =>
				row.note ? (
					<span title={row.note}>{row.note}</span>
				) : (
					<span className="text-muted-foreground">—</span>
				),
		},
		{
			id: "createdAt",
			header: m["admin.users.subscriptionDetail.columns.created"](),
			cell: (row) => formatDate(row.createdAt),
		},
	];

	const transactionColumns: DataTableColumn<FlatTransaction>[] = [
		{
			id: "plan",
			header: m["admin.users.subscriptionDetail.columns.plan"](),
			cell: (row) => row.plan,
		},
		{
			id: "provider",
			header: m["admin.users.subscriptionDetail.columns.provider"](),
			cell: (row) => row.provider,
		},
		{
			id: "providerTxnRef",
			header: m["admin.users.subscriptionDetail.columns.reference"](),
			wrap: true,
			cell: (row) => row.providerTxnRef,
		},
		{
			id: "amount",
			header: m["admin.users.subscriptionDetail.columns.amount"](),
			cell: (row) => formatAmount(row.amount, "VND"),
		},
		{
			id: "status",
			header: m["admin.users.subscriptionDetail.columns.status"](),
			cell: (row) => (
				<Badge variant={transactionStatusVariant(row.status)}>
					{row.status}
				</Badge>
			),
		},
		{
			id: "createdAt",
			header: m["admin.users.subscriptionDetail.columns.created"](),
			cell: (row) => formatDate(row.createdAt),
		},
	];

	const counterColumns: DataTableColumn<AdminUsageCounter>[] = [
		{
			id: "counterKey",
			header: m["admin.users.subscriptionDetail.columns.counter"](),
			cell: (row) => row.counterKey,
		},
		{
			id: "periodKey",
			header: m["admin.users.subscriptionDetail.columns.period"](),
			cell: (row) => row.periodKey,
		},
		{
			id: "used",
			header: m["admin.users.subscriptionDetail.columns.used"](),
			cell: (row) => row.used,
		},
		{
			id: "reserved",
			header: m["admin.users.subscriptionDetail.columns.reserved"](),
			cell: (row) => row.reserved,
		},
		{
			id: "updatedAt",
			header: m["admin.users.subscriptionDetail.columns.updated"](),
			cell: (row) => formatDate(row.updatedAt),
		},
	];

	const eventColumns: DataTableColumn<AdminUsageEvent>[] = [
		{
			id: "action",
			header: m["admin.users.subscriptionDetail.columns.action"](),
			cell: (row) => row.action,
		},
		{
			id: "credits",
			header: m["admin.users.subscriptionDetail.columns.credits"](),
			cell: (row) => row.amount,
		},
		{
			id: "status",
			header: m["admin.users.subscriptionDetail.columns.status"](),
			cell: (row) => <Badge variant="secondary">{row.status}</Badge>,
		},
		{
			id: "refType",
			header: m["admin.users.subscriptionDetail.columns.refType"](),
			cell: (row) => row.refType,
		},
		{
			id: "createdAt",
			header: m["admin.users.subscriptionDetail.columns.created"](),
			cell: (row) => formatDate(row.createdAt),
		},
	];

	const subscriptions: Subscription[] =
		detail?.subscriptions
			.filter((s): s is NonNullable<typeof s> => s !== undefined)
			.map((s) => s.subscription) ?? [];

	const transactions: FlatTransaction[] =
		detail?.subscriptions
			.filter((s): s is NonNullable<typeof s> => s !== undefined)
			.flatMap((entry) =>
				entry.transactions
					.filter((t): t is PaymentTransaction => t !== undefined)
					.map((t) => ({ ...t, plan: entry.subscription.plan })),
			) ?? [];

	return (
		<div className="flex flex-col gap-6">
			<Button asChild variant="outline" size="sm" className="w-fit">
				<Link to={APP_ROUTES.ADMIN.USERS}>
					<ArrowLeft data-icon="inline-start" />
					{m["admin.users.subscriptionDetail.back"]()}
				</Link>
			</Button>

			{query.isError ? (
				<p className="text-sm text-destructive">
					{m["admin.users.subscriptionDetail.loadError"]()}
				</p>
			) : null}

			{detail?.user ? (
				<div className="flex flex-col gap-2 rounded-md border bg-card p-4">
					<div className="flex flex-wrap items-center gap-2">
						<span className="text-lg font-semibold">
							{[detail.user.firstName, detail.user.lastName]
								.filter(Boolean)
								.join(" ") || detail.user.email}
						</span>
						<Badge
							variant={detail.user.role === "admin" ? "default" : "secondary"}
						>
							{detail.user.role}
						</Badge>
						<Badge variant={detail.user.plan ? "default" : "secondary"}>
							{detail.user.plan ?? m["admin.users.plan.badgeNone"]()}
						</Badge>
					</div>
					<span className="text-sm text-muted-foreground">
						{detail.user.email}
					</span>
					<div className="flex flex-wrap gap-4 text-xs text-muted-foreground">
						<span>
							{m["admin.users.subscriptionDetail.createdLabel"]()}:{" "}
							{formatDate(detail.user.createdAt)}
						</span>
						<span>
							{m["admin.users.subscriptionDetail.lastActiveLabel"]()}:{" "}
							{formatDate(detail.user.lastActiveAt)}
						</span>
						{detail.user.planExpiresAt ? (
							<span>
								{m["admin.users.plan.expiresOn"]({
									date: formatDate(detail.user.planExpiresAt),
								})}
							</span>
						) : null}
					</div>
				</div>
			) : null}

			<section className="flex flex-col gap-2">
				<h2 className="text-lg font-semibold">
					{m["admin.users.subscriptionDetail.subscriptionsHeading"]()}
				</h2>
				<DataTable
					columns={subscriptionColumns}
					rows={subscriptions}
					rowKey={(row) => row.id}
					isLoading={query.isPending}
				/>
			</section>

			<section className="flex flex-col gap-2">
				<h2 className="text-lg font-semibold">
					{m["admin.users.subscriptionDetail.transactionsHeading"]()}
				</h2>
				<DataTable
					columns={transactionColumns}
					rows={transactions}
					rowKey={(row) => row.id}
					isLoading={query.isPending}
				/>
			</section>

			<section className="flex flex-col gap-2">
				<h2 className="text-lg font-semibold">
					{m["admin.users.subscriptionDetail.usageHeading"]()}
				</h2>
				<DataTable
					columns={counterColumns}
					rows={detail?.usage?.counters ?? []}
					rowKey={(row) => `${row.counterKey}-${row.periodKey}`}
					isLoading={query.isPending}
				/>
			</section>

			<section className="flex flex-col gap-2">
				<h2 className="text-lg font-semibold">
					{m["admin.users.subscriptionDetail.eventsHeading"]()}
				</h2>
				<DataTable
					columns={eventColumns}
					rows={detail?.usage?.events ?? []}
					rowKey={(row) => row.id}
					isLoading={query.isPending}
				/>
			</section>
		</div>
	);
}
