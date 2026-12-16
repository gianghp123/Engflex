import type {
	SepayCheckoutSession,
	SubscriptionPlan,
} from "@engflex/contracts";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { CheckCircle2, Loader2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { APP_ROUTES } from "#/app/app-route";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { MoMascot } from "#/components/common/mo-mascot";
import { PageLayout } from "#/components/common/page-layout";
import { Button } from "#/components/ui/button";
import {
	Card,
	CardContent,
	CardFooter,
	CardHeader,
	CardTitle,
} from "#/components/ui/card";
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogHeader,
	DialogTitle,
} from "#/components/ui/dialog";
import { usageActionLabel } from "#/features/payments/components/usage/usage-history-list";
import { formatMoney } from "#/features/payments/format-money";
import {
	usePricingCatalog,
	useSepayStatus,
	useStartSepayCheckout,
} from "#/features/payments/queries";
import { m } from "#/paraglide/messages";
import { getLocale } from "#/paraglide/runtime";

export const Route = createFileRoute("/_app/payments/pricing")({
	component: PricingPage,
});

function planLabel(months: number): string {
	return months === 1
		? m["payments.pricing.planMonthsOne"]()
		: m["payments.pricing.planMonths"]({ months });
}

function SepayQrDialog({
	session,
	onOpenChange,
}: {
	session: SepayCheckoutSession;
	onOpenChange: (open: boolean) => void;
}) {
	const navigate = useNavigate();
	const statusQuery = useSepayStatus(session.reference, true);
	const status = statusQuery.data?.status ?? "pending";

	return (
		<Dialog open onOpenChange={onOpenChange}>
			<DialogContent className="sm:max-w-md">
				<DialogHeader>
					<DialogTitle>{m["payments.pricing.sepay.title"]()}</DialogTitle>
					<DialogDescription>
						{status === "succeeded"
							? m["payments.pricing.sepay.succeeded"]()
							: m["payments.pricing.sepay.body"]()}
					</DialogDescription>
				</DialogHeader>
				{status === "succeeded" ? (
					<div className="flex flex-col items-center gap-3 py-6">
						<CheckCircle2 className="size-16 text-primary" />
						<Button
							type="button"
							onClick={() => {
								onOpenChange(false);
								// Home, not the landing page: the buyer is signed in and
								// mid-session, so the marketing front door is the wrong
								// place to drop them after a purchase.
								void navigate({ to: APP_ROUTES.HOME });
							}}
						>
							{m["payments.pricing.sepay.done"]()}
						</Button>
					</div>
				) : (
					<div className="flex flex-col items-center gap-3">
						<img
							src={session.qrUrl}
							alt={m["payments.pricing.sepay.title"]()}
							className="h-auto w-full max-w-64 rounded-lg border"
						/>
						{session.activeUntil ? (
							<p className="text-sm text-muted-foreground">
								{m["payments.pricing.renewalNote"]({
									date: new Date(session.activeUntil).toLocaleDateString(
										getLocale(),
									),
								})}
							</p>
						) : null}
						<div className="flex w-full flex-col gap-1 text-sm">
							<div className="flex items-start justify-between gap-3">
								<span className="shrink-0 text-muted-foreground">
									{m["payments.pricing.sepay.bank"]()}
								</span>
								<span className="min-w-0 break-all text-right font-semibold">
									{session.bankShortName}
								</span>
							</div>
							<div className="flex items-start justify-between gap-3">
								<span className="shrink-0 text-muted-foreground">
									{m["payments.pricing.sepay.account"]()}
								</span>
								<span className="min-w-0 break-all text-right font-semibold">
									{session.bankAccountNumber}
								</span>
							</div>
							<div className="flex items-start justify-between gap-3">
								<span className="shrink-0 text-muted-foreground">
									{m["payments.pricing.sepay.holder"]()}
								</span>
								<span className="min-w-0 break-all text-right font-semibold">
									{session.accountHolderName}
								</span>
							</div>
							<div className="flex items-start justify-between gap-3">
								<span className="shrink-0 text-muted-foreground">
									{m["payments.pricing.sepay.amount"]()}
								</span>
								<span className="min-w-0 break-all text-right font-semibold">
									{formatMoney(session.amount, "VND")}
								</span>
							</div>
							<div className="flex items-start justify-between gap-3">
								<span className="shrink-0 text-muted-foreground">
									{m["payments.pricing.sepay.content"]()}
								</span>
								<span className="min-w-0 break-all text-right font-mono font-semibold">
									{session.reference}
								</span>
							</div>
						</div>
						<span className="inline-flex items-center gap-2 text-xs text-muted-foreground">
							<Loader2 className="size-3.5 animate-spin" />
							{m["payments.pricing.sepay.waiting"]()}
						</span>
					</div>
				)}
			</DialogContent>
		</Dialog>
	);
}

function PricingPage() {
	useBreadcrumbs([{ label: m["payments.pricing.crumb"]() }]);
	const { data: catalog, isPending, isError } = usePricingCatalog();
	const checkout = useStartSepayCheckout();
	const [pendingPlan, setPendingPlan] = useState<SubscriptionPlan | null>(null);
	const [session, setSession] = useState<SepayCheckoutSession | null>(null);

	function handleCheckout(plan: SubscriptionPlan) {
		setPendingPlan(plan);
		checkout.mutate(
			{ plan },
			{
				onSuccess: (newSession) => {
					setPendingPlan(null);
					setSession(newSession);
				},
				onError: (error) => {
					setPendingPlan(null);
					toast.error(
						error instanceof Error
							? error.message
							: m["payments.pricing.checkoutError"](),
					);
				},
			},
		);
	}

	return (
		<PageLayout
			hero={{
				icon: <MoMascot variant="heart" size={84} />,
				title: m["payments.pricing.title"](),
				description: m["payments.pricing.subtitle"](),
			}}
		>
			{isPending && (
				<p className="text-muted-foreground">
					{m["payments.pricing.loading"]()}
				</p>
			)}
			{isError && (
				<p className="text-destructive">{m["payments.pricing.error"]()}</p>
			)}
			{catalog && (
				<div className="flex flex-col gap-4">
					<div className="grid gap-4 md:grid-cols-3">
						{catalog.plans.map((plan) => {
							const perMonth = Math.round(plan.amount / plan.months);
							const isSubmitting =
								checkout.isPending && pendingPlan === plan.plan;
							return (
								<Card key={plan.plan}>
									<CardHeader>
										<CardTitle className="text-xl">
											{planLabel(plan.months)}
										</CardTitle>
									</CardHeader>
									<CardContent className="flex flex-col gap-1">
										<span className="text-3xl font-bold">
											{formatMoney(plan.amount, plan.currency)}
										</span>
										<span className="text-sm text-muted-foreground">
											{m["payments.pricing.perMonth"]({
												amount: formatMoney(perMonth, plan.currency),
											})}
										</span>
									</CardContent>
									<CardFooter>
										<Button
											type="button"
											className="w-full"
											disabled={checkout.isPending}
											onClick={() => handleCheckout(plan.plan)}
										>
											{isSubmitting ? (
												<Loader2 className="size-4 animate-spin" />
											) : (
												m["payments.pricing.cta"]()
											)}
										</Button>
									</CardFooter>
								</Card>
							);
						})}
					</div>
					<p className="text-sm text-muted-foreground">
						{m["payments.pricing.costs.title"]()}:{" "}
						{catalog.costs
							.map((cost) =>
								cost.credits === 0
									? m["payments.pricing.costs.freeItem"]({
											action: usageActionLabel(cost.action),
										})
									: m["payments.pricing.costs.item"]({
											action: usageActionLabel(cost.action),
											credits: cost.credits,
										}),
							)
							.join(" · ")}
					</p>
				</div>
			)}
			{session ? (
				<SepayQrDialog
					session={session}
					onOpenChange={(open) => {
						if (!open) setSession(null);
					}}
				/>
			) : null}
		</PageLayout>
	);
}
