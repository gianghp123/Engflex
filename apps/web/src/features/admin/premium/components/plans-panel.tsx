import type { Plan } from "@engflex/contracts";
import { Pencil } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { Badge } from "#/components/ui/badge";
import { Button } from "#/components/ui/button";
import { Field, FieldLabel } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { Switch } from "#/components/ui/switch";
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
import { useAdminPlans, useUpdatePlan } from "#/features/admin/premium/queries";
import { formatMoney } from "#/features/payments/format-money";
import { m } from "#/paraglide/messages";

interface PlanFormState {
	months: string;
	amount: string;
	currency: string;
	isActive: boolean;
}

function planLabel(months: number): string {
	return months === 1
		? m["payments.pricing.planMonthsOne"]()
		: m["payments.pricing.planMonths"]({ months });
}

export function PlansPanel() {
	const query = useAdminPlans();
	const updateMutation = useUpdatePlan();

	const [editing, setEditing] = useState<Plan | null>(null);
	const [form, setForm] = useState<PlanFormState | null>(null);

	function openEdit(plan: Plan) {
		setEditing(plan);
		setForm({
			months: String(plan.months),
			amount: String(plan.amount),
			currency: plan.currency,
			isActive: plan.isActive,
		});
	}

	function submit() {
		if (!editing || !form) return;
		updateMutation.mutate(
			{
				plan: editing.plan,
				payload: {
					months: Number(form.months),
					amount: Number(form.amount),
					currency: form.currency,
					isActive: form.isActive,
				},
			},
			{
				onSuccess: () => {
					toast.success(m["admin.toast.updated"]());
					setEditing(null);
				},
				onError: () => toast.error(m["admin.toast.error"]()),
			},
		);
	}

	const columns: DataTableColumn<Plan>[] = [
		{
			id: "plan",
			header: m["admin.premium.plans.plan"](),
			cell: (row) => planLabel(row.months),
		},
		{
			id: "months",
			header: m["admin.premium.plans.months"](),
			className: "w-24",
			cell: (row) => row.months,
		},
		{
			id: "amount",
			header: m["admin.premium.plans.amount"](),
			className: "w-32",
			cell: (row) => formatMoney(row.amount, row.currency),
		},
		{
			id: "isActive",
			header: m["admin.table.status"](),
			className: "w-28",
			cell: (row) => (
				<Badge variant={row.isActive ? "default" : "secondary"}>
					{row.isActive
						? m["admin.premium.plans.active"]()
						: m["admin.premium.plans.inactive"]()}
				</Badge>
			),
		},
		{
			id: "actions",
			header: m["admin.table.actions"](),
			className: "w-20",
			cell: (row) => (
				<Tooltip>
					<TooltipTrigger asChild>
						<Button
							type="button"
							variant="outline"
							size="icon-sm"
							aria-label={m["admin.actions.edit"]()}
							onClick={() => openEdit(row)}
						>
							<Pencil />
						</Button>
					</TooltipTrigger>
					<TooltipContent>{m["admin.actions.edit"]()}</TooltipContent>
				</Tooltip>
			),
		},
	];

	return (
		<div className="flex flex-col gap-4">
			<DataTable
				columns={columns}
				rows={query.data ?? []}
				rowKey={(row) => row.plan}
				isLoading={query.isPending}
				isError={query.isError}
				isRetrying={query.isFetching}
				onRetry={() => void query.refetch()}
			/>
			<ResourceFormDialog
				open={Boolean(editing)}
				onOpenChange={(open) => !open && setEditing(null)}
				title={editing ? planLabel(editing.months) : ""}
				onSubmit={submit}
				pending={updateMutation.isPending}
			>
				{form && (
					<>
						<Field>
							<FieldLabel htmlFor="plan-months">
								{m["admin.premium.plans.months"]()}
							</FieldLabel>
							<Input
								id="plan-months"
								type="number"
								min={1}
								max={36}
								value={form.months}
								onChange={(event) =>
									setForm((current) =>
										current
											? { ...current, months: event.target.value }
											: current,
									)
								}
							/>
						</Field>
						<Field>
							<FieldLabel htmlFor="plan-amount">
								{m["admin.premium.plans.amount"]()}
							</FieldLabel>
							<Input
								id="plan-amount"
								type="number"
								min={0}
								value={form.amount}
								onChange={(event) =>
									setForm((current) =>
										current
											? { ...current, amount: event.target.value }
											: current,
									)
								}
							/>
						</Field>
						<Field>
							<FieldLabel htmlFor="plan-currency">
								{m["admin.premium.plans.currency"]()}
							</FieldLabel>
							<Input
								id="plan-currency"
								value={form.currency}
								onChange={(event) =>
									setForm((current) =>
										current
											? {
													...current,
													currency: event.target.value.toUpperCase(),
												}
											: current,
									)
								}
							/>
						</Field>
						<Field className="flex-row items-center justify-between">
							<FieldLabel htmlFor="plan-active">
								{m["admin.premium.plans.active"]()}
							</FieldLabel>
							<Switch
								id="plan-active"
								checked={form.isActive}
								onCheckedChange={(checked) =>
									setForm((current) =>
										current ? { ...current, isActive: checked } : current,
									)
								}
							/>
						</Field>
					</>
				)}
			</ResourceFormDialog>
		</div>
	);
}
