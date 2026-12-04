import type { CounterKind, PlanKey, UsagePeriod } from "@engflex/contracts";
import {
	COUNTER_KIND_VALUES,
	PLAN_KEY_VALUES,
	USAGE_PERIOD_VALUES,
} from "@engflex/contracts";
import { Pencil } from "lucide-react";
import { useMemo, useState } from "react";
import { toast } from "sonner";
import { Badge } from "#/components/ui/badge";
import { Button } from "#/components/ui/button";
import { Field, FieldLabel } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "#/components/ui/select";
import { Skeleton } from "#/components/ui/skeleton";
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
import {
	useAdminLimits,
	useUpdatePlanLimits,
} from "#/features/admin/premium/queries";
import type { PlanLimitInput } from "#/features/admin/premium/service";
import { enumOptions } from "#/lib/enum-options";
import { m } from "#/paraglide/messages";

const COUNTER_LABELS: Record<CounterKind, () => string> = {
	ai_credit: () => m["admin.premium.limits.aiCredit"](),
};

const PERIOD_LABELS: Record<UsagePeriod, () => string> = {
	day: () => m["admin.premium.limits.periodDay"](),
	month: () => m["admin.premium.limits.periodMonth"](),
	total: () => m["admin.premium.limits.periodTotal"](),
};

type LimitRow = PlanLimitInput & { planKey: PlanKey };

export function LimitsPanel() {
	const query = useAdminLimits();
	const updateMutation = useUpdatePlanLimits();

	const [editing, setEditing] = useState<LimitRow | null>(null);
	const [form, setForm] = useState<PlanLimitInput | null>(null);

	const rows = useMemo(() => {
		const byKey = new Map(
			(query.data ?? []).map((row) => [
				`${row.planKey}:${row.counterKey}`,
				row,
			]),
		);
		const next: LimitRow[] = [];
		// Every counter the catalog knows about renders, even when a plan has
		// no row for it yet — the PUT upserts the counter sent to it.
		for (const planKey of PLAN_KEY_VALUES) {
			for (const counterKey of COUNTER_KIND_VALUES) {
				const existing = byKey.get(`${planKey}:${counterKey}`);
				next.push({
					planKey,
					counterKey,
					isEnabled: existing?.isEnabled ?? true,
					limitValue: existing?.limitValue ?? 0,
					period: existing?.period ?? "month",
				});
			}
		}
		return next;
	}, [query.data]);

	function openEdit(row: LimitRow) {
		setEditing(row);
		setForm({
			counterKey: row.counterKey,
			isEnabled: row.isEnabled,
			limitValue: row.limitValue,
			period: row.period,
		});
	}

	function closeEdit(open: boolean) {
		if (!open) {
			setEditing(null);
			setForm(null);
		}
	}

	function submit() {
		if (!editing || !form) return;
		updateMutation.mutate(
			{ plan: editing.planKey, payload: { counters: [form] } },
			{
				onSuccess: () => {
					toast.success(m["admin.premium.limits.saved"]());
					closeEdit(false);
				},
				onError: () => toast.error(m["admin.toast.error"]()),
			},
		);
	}

	if (query.isPending) {
		return <Skeleton className="h-64 w-full" />;
	}
	if (query.isError) {
		return (
			<p className="text-sm text-destructive">
				{m["admin.premium.loadError"]()}
			</p>
		);
	}

	const columns: DataTableColumn<LimitRow>[] = [
		{
			id: "plan",
			header: m["admin.premium.plans.plan"](),
			className: "w-28",
			cell: (row) => row.planKey,
		},
		{
			id: "counter",
			header: m["admin.premium.limits.counter"](),
			cell: (row) => COUNTER_LABELS[row.counterKey](),
		},
		{
			id: "limit",
			header: m["admin.premium.limits.limit"](),
			className: "w-32",
			cell: (row) => row.limitValue,
		},
		{
			id: "period",
			header: m["admin.premium.limits.period"](),
			className: "w-32",
			cell: (row) => PERIOD_LABELS[row.period](),
		},
		{
			id: "enabled",
			header: m["admin.premium.limits.enabled"](),
			className: "w-28",
			cell: (row) => (
				<Badge variant={row.isEnabled ? "default" : "secondary"}>
					{row.isEnabled
						? m["admin.premium.limits.enabled"]()
						: m["admin.premium.limits.disabled"]()}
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
				rows={rows}
				rowKey={(row) => `${row.planKey}:${row.counterKey}`}
			/>
			<ResourceFormDialog
				open={Boolean(editing)}
				onOpenChange={closeEdit}
				title={
					editing
						? m["admin.premium.limits.plan"]({ plan: editing.planKey })
						: ""
				}
				description={editing ? COUNTER_LABELS[editing.counterKey]() : undefined}
				onSubmit={submit}
				pending={updateMutation.isPending}
			>
				{form && (
					<>
						<Field>
							<FieldLabel htmlFor="limit-value">
								{m["admin.premium.limits.limit"]()}
							</FieldLabel>
							<Input
								id="limit-value"
								type="number"
								min={0}
								max={100000}
								value={form.limitValue}
								onChange={(event) =>
									setForm((current) =>
										current
											? {
													...current,
													limitValue: Number(event.target.value),
												}
											: current,
									)
								}
							/>
						</Field>
						<Field>
							<FieldLabel htmlFor="limit-period">
								{m["admin.premium.limits.period"]()}
							</FieldLabel>
							<Select
								value={form.period}
								onValueChange={(value) =>
									setForm((current) =>
										current
											? { ...current, period: value as UsagePeriod }
											: current,
									)
								}
							>
								<SelectTrigger id="limit-period" className="w-full">
									<SelectValue />
								</SelectTrigger>
								<SelectContent>
									{enumOptions<UsagePeriod>(
										USAGE_PERIOD_VALUES,
										PERIOD_LABELS,
									).map((option) => (
										<SelectItem key={option.value} value={option.value}>
											{option.label()}
										</SelectItem>
									))}
								</SelectContent>
							</Select>
						</Field>
						<Field className="flex-row items-center justify-between">
							<FieldLabel htmlFor="limit-enabled">
								{m["admin.premium.limits.enabled"]()}
							</FieldLabel>
							<Switch
								id="limit-enabled"
								checked={form.isEnabled}
								onCheckedChange={(checked) =>
									setForm((current) =>
										current ? { ...current, isEnabled: checked } : current,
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
