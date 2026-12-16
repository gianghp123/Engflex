import type { SubscriptionPlan, User } from "@engflex/contracts";
import { DefaultPageSize } from "@engflex/contracts";
import { Link } from "@tanstack/react-router";
import { Coins, Crown, Receipt, ShieldMinus, ShieldPlus } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { APP_ROUTES } from "#/app/app-route";
import {
	AlertDialog,
	AlertDialogAction,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
} from "#/components/ui/alert-dialog";
import { Badge } from "#/components/ui/badge";
import { Button, buttonVariants } from "#/components/ui/button";
import { Field, FieldLabel } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "#/components/ui/select";
import { Textarea } from "#/components/ui/textarea";
import {
	Tooltip,
	TooltipContent,
	TooltipTrigger,
} from "#/components/ui/tooltip";
import {
	DataTable,
	type DataTableColumn,
} from "#/features/admin/components/data-table";
import { ResourceFormDialog } from "#/features/admin/components/resource-form-dialog";
import {
	useAdminUsers,
	useGrantSubscription,
	useGrantUserCredits,
	useRevokeSubscription,
	useUpdateUserRole,
} from "#/features/admin/users/queries";
import { ApiError } from "#/lib/api";
import { m } from "#/paraglide/messages";

type GrantPlanChoice = SubscriptionPlan | "none";

function planLabel(plan: GrantPlanChoice): string {
	switch (plan) {
		case "1m":
			return m["payments.pricing.plan.1m"]();
		case "3m":
			return m["payments.pricing.plan.3m"]();
		case "12m":
			return m["payments.pricing.plan.12m"]();
		case "none":
			return m["admin.users.plan.planNone"]();
	}
}

function formatDate(iso: string | undefined): string {
	if (!iso) return "—";
	return new Date(iso).toLocaleDateString();
}

export function UsersPanel() {
	const [page, setPage] = useState(1);
	const [search, setSearch] = useState("");
	const pageSize = DefaultPageSize;
	const query = useAdminUsers(page, pageSize, search);
	const updateRoleMutation = useUpdateUserRole();
	const grantMutation = useGrantSubscription();
	const revokeMutation = useRevokeSubscription();
	const creditGrantMutation = useGrantUserCredits();

	const [roleTarget, setRoleTarget] = useState<{
		user: User;
		nextRole: "admin" | "user";
	} | null>(null);

	const [grantTarget, setGrantTarget] = useState<User | null>(null);
	const [grantPlan, setGrantPlan] = useState<GrantPlanChoice>("1m");
	const [grantNote, setGrantNote] = useState("");

	const [creditGrantTarget, setCreditGrantTarget] = useState<User | null>(null);
	const [grantAmount, setGrantAmount] = useState("1");
	const [grantReason, setGrantReason] = useState("");
	const [creditGrantId, setCreditGrantId] = useState(() => crypto.randomUUID());
	const parsedGrantAmount = Number(grantAmount);
	const grantAmountValid =
		Number.isInteger(parsedGrantAmount) &&
		parsedGrantAmount >= 1 &&
		parsedGrantAmount <= 100000;

	function confirmRoleChange() {
		if (!roleTarget) return;
		updateRoleMutation.mutate(
			{ id: roleTarget.user.id, role: roleTarget.nextRole },
			{
				onSuccess: () => {
					toast.success(m["admin.toast.updated"]());
					setRoleTarget(null);
				},
				onError: (error) => {
					toast.error(
						error instanceof Error ? error.message : m["admin.toast.error"](),
					);
				},
			},
		);
	}

	function openGrantDialog(user: User) {
		setGrantTarget(user);
		setGrantPlan("1m");
		setGrantNote("");
	}

	function confirmGrant() {
		if (!grantTarget) return;
		const onSettled = {
			onSuccess: () => {
				toast.success(m["admin.toast.updated"]());
				setGrantTarget(null);
			},
			onError: (error: unknown) => {
				toast.error(
					error instanceof Error ? error.message : m["admin.toast.error"](),
				);
			},
		};
		if (grantPlan === "none") {
			revokeMutation.mutate(grantTarget.id, onSettled);
			return;
		}
		grantMutation.mutate(
			{
				userId: grantTarget.id,
				body: { plan: grantPlan, note: grantNote },
			},
			onSettled,
		);
	}

	function openCreditsDialog(user: User) {
		setCreditGrantTarget(user);
		setGrantAmount("1");
		setGrantReason("");
		setCreditGrantId(crypto.randomUUID());
	}

	function confirmCreditGrant() {
		if (
			!creditGrantTarget ||
			!grantAmountValid ||
			grantReason.trim().length === 0
		) {
			return;
		}
		creditGrantMutation.mutate(
			{
				userId: creditGrantTarget.id,
				body: {
					amount: parsedGrantAmount,
					reason: grantReason.trim(),
					grantId: creditGrantId,
				},
			},
			{
				onSuccess: (result) => {
					toast.success(
						m["admin.users.grant.grantedCredits"]({
							credits: result.grantedCredits,
						}),
					);
					setCreditGrantTarget(null);
				},
				onError: (error) => {
					// A 409 consumed the idempotency key without granting:
					// rotate it so the dialog can be used for another attempt.
					// Other errors keep the key for a safe retry.
					if (error instanceof ApiError && error.status === 409) {
						setCreditGrantId(crypto.randomUUID());
					}
					toast.error(
						error instanceof Error ? error.message : m["admin.toast.error"](),
					);
				},
			},
		);
	}

	const columns: DataTableColumn<User>[] = [
		{
			id: "email",
			header: "Email",
			wrap: true,
			cell: (row) => row.email || "—",
		},
		{
			id: "name",
			header: "Name",
			className: "w-36",
			cell: (row) =>
				[row.firstName, row.lastName].filter(Boolean).join(" ") || "—",
		},
		{
			id: "role",
			header: "Role",
			className: "w-24",
			cell: (row) => (
				<Badge variant={row.role === "admin" ? "default" : "secondary"}>
					{row.role}
				</Badge>
			),
		},
		{
			id: "created",
			header: "Created",
			className: "w-28",
			cell: (row) => formatDate(row.createdAt),
		},
		{
			id: "lastActive",
			header: "Last active",
			className: "w-28",
			cell: (row) => formatDate(row.lastActiveAt),
		},
		{
			id: "plan",
			header: m["admin.users.plan.column"](),
			className: "w-36",
			cell: (row) => (
				<div className="flex flex-col gap-1">
					<Badge variant={row.plan ? "default" : "secondary"}>
						{row.plan ? planLabel(row.plan) : m["admin.users.plan.badgeNone"]()}
					</Badge>
					{row.plan && row.planExpiresAt ? (
						<span className="text-xs text-muted-foreground">
							{m["admin.users.plan.expiresOn"]({
								date: formatDate(row.planExpiresAt),
							})}
						</span>
					) : null}
				</div>
			),
		},
		{
			id: "actions",
			header: m["admin.table.actions"](),
			className: "w-36",
			cell: (row) => (
				<div className="flex gap-1">
					<Tooltip>
						<TooltipTrigger asChild>
							<Button
								type="button"
								variant="outline"
								size="icon-sm"
								aria-label={
									row.role === "admin" ? "Remove admin" : "Make admin"
								}
								onClick={() =>
									setRoleTarget({
										user: row,
										nextRole: row.role === "admin" ? "user" : "admin",
									})
								}
							>
								{row.role === "admin" ? <ShieldMinus /> : <ShieldPlus />}
							</Button>
						</TooltipTrigger>
						<TooltipContent>
							{row.role === "admin" ? "Remove admin" : "Make admin"}
						</TooltipContent>
					</Tooltip>
					<Tooltip>
						<TooltipTrigger asChild>
							<Button
								type="button"
								variant="outline"
								size="icon-sm"
								aria-label={m["admin.users.plan.grantAction"]()}
								onClick={() => openGrantDialog(row)}
							>
								<Crown />
							</Button>
						</TooltipTrigger>
						<TooltipContent>
							{m["admin.users.plan.grantAction"]()}
						</TooltipContent>
					</Tooltip>
					<Tooltip>
						<TooltipTrigger asChild>
							<Link
								to={APP_ROUTES.ADMIN.USER_DETAIL}
								params={{ userId: row.id }}
								aria-label={m["admin.users.subscriptionDetail.action"]()}
								className={buttonVariants({
									variant: "outline",
									size: "icon-sm",
								})}
							>
								<Receipt />
							</Link>
						</TooltipTrigger>
						<TooltipContent>
							{m["admin.users.subscriptionDetail.action"]()}
						</TooltipContent>
					</Tooltip>
					<Tooltip>
						<TooltipTrigger asChild>
							<Button
								type="button"
								variant="outline"
								size="icon-sm"
								aria-label={m["admin.users.grant.action"]()}
								onClick={() => openCreditsDialog(row)}
							>
								<Coins />
							</Button>
						</TooltipTrigger>
						<TooltipContent>{m["admin.users.grant.action"]()}</TooltipContent>
					</Tooltip>
				</div>
			),
		},
	];

	return (
		<div className="flex flex-col gap-4">
			<Input
				placeholder="Search by name, email or username"
				value={search}
				onChange={(event) => {
					setSearch(event.target.value);
					setPage(1);
				}}
				className="max-w-sm"
			/>
			<DataTable
				columns={columns}
				rows={query.data?.items ?? []}
				rowKey={(row) => row.id}
				isLoading={query.isPending}
				isError={query.isError}
				isRetrying={query.isFetching}
				onRetry={() => void query.refetch()}
				pagination={query.data?.pagination}
				onPageChange={setPage}
			/>
			<AlertDialog
				open={Boolean(roleTarget)}
				onOpenChange={(open) => !open && setRoleTarget(null)}
			>
				<AlertDialogContent>
					<AlertDialogHeader>
						<AlertDialogTitle>
							{roleTarget?.nextRole === "admin"
								? "Grant admin access?"
								: "Remove admin access?"}
						</AlertDialogTitle>
						<AlertDialogDescription>
							{roleTarget?.user.email} will become {roleTarget?.nextRole}.
						</AlertDialogDescription>
					</AlertDialogHeader>
					<AlertDialogFooter>
						<AlertDialogCancel>{m["admin.actions.cancel"]()}</AlertDialogCancel>
						<AlertDialogAction
							disabled={updateRoleMutation.isPending}
							onClick={confirmRoleChange}
						>
							{m["admin.actions.save"]()}
						</AlertDialogAction>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>
			<ResourceFormDialog
				open={Boolean(grantTarget)}
				onOpenChange={(open) => !open && setGrantTarget(null)}
				title={
					grantPlan === "none"
						? m["admin.users.plan.revokeTitle"]({
								email: grantTarget?.email ?? "",
							})
						: m["admin.users.plan.grantTitle"]({
								email: grantTarget?.email ?? "",
							})
				}
				description={
					grantPlan === "none"
						? m["admin.users.plan.revokeDescription"]()
						: m["admin.users.plan.grantDescription"]()
				}
				onSubmit={confirmGrant}
				pending={grantMutation.isPending || revokeMutation.isPending}
			>
				<Field>
					<FieldLabel>{m["admin.users.plan.planLabel"]()}</FieldLabel>
					<Select
						value={grantPlan}
						onValueChange={(value) => setGrantPlan(value as GrantPlanChoice)}
					>
						<SelectTrigger className="w-full">
							<SelectValue />
						</SelectTrigger>
						<SelectContent>
							{(["none", "1m", "3m", "12m"] as const).map((plan) => (
								<SelectItem key={plan} value={plan}>
									{planLabel(plan)}
								</SelectItem>
							))}
						</SelectContent>
					</Select>
				</Field>
				{grantPlan === "none" ? null : (
					<Field>
						<FieldLabel htmlFor="grant-note">
							{m["admin.users.plan.noteLabel"]()}
						</FieldLabel>
						<Textarea
							id="grant-note"
							value={grantNote}
							onChange={(event) => setGrantNote(event.target.value)}
						/>
					</Field>
				)}
			</ResourceFormDialog>
			<ResourceFormDialog
				open={Boolean(creditGrantTarget)}
				onOpenChange={(open) => !open && setCreditGrantTarget(null)}
				title={m["admin.users.grant.title"]({
					email: creditGrantTarget?.email || creditGrantTarget?.id || "",
				})}
				description={m["admin.users.grant.description"]()}
				onSubmit={confirmCreditGrant}
				pending={creditGrantMutation.isPending}
				submitDisabled={!grantAmountValid || grantReason.trim().length === 0}
			>
				<Field>
					<FieldLabel htmlFor="add-credits-amount">
						{m["admin.users.grant.credits"]()}
					</FieldLabel>
					<Input
						id="add-credits-amount"
						type="number"
						min={1}
						max={100000}
						step={1}
						value={grantAmount}
						onChange={(event) => setGrantAmount(event.target.value)}
					/>
				</Field>
				<Field>
					<FieldLabel htmlFor="add-credits-reason">
						{m["admin.users.grant.reason"]()}
					</FieldLabel>
					<Textarea
						id="add-credits-reason"
						value={grantReason}
						onChange={(event) => setGrantReason(event.target.value)}
						maxLength={2000}
					/>
				</Field>
			</ResourceFormDialog>
		</div>
	);
}
