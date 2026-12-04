import type { AccessAction } from "@engflex/contracts";
import { useEffect, useState } from "react";
import { toast } from "sonner";
import { SubmitButton } from "#/components/common/submit-button";
import { Input } from "#/components/ui/input";
import { Skeleton } from "#/components/ui/skeleton";
import {
	DataTable,
	type DataTableColumn,
} from "#/features/admin/components/data-table";
import {
	useAdminActionCosts,
	useUpdateActionCosts,
} from "#/features/admin/premium/queries";
import type { ActionCostInput } from "#/features/admin/premium/service";
import { m } from "#/paraglide/messages";

const PAID_ACTIONS = [
	"free_talk_start",
	"scenario_start",
	"exam_ai_review",
	"study_plan",
] as const satisfies readonly AccessAction[];

const ACTION_LABELS: Record<(typeof PAID_ACTIONS)[number], () => string> = {
	free_talk_start: () => m["admin.premium.costs.freeTalk"](),
	scenario_start: () => m["admin.premium.costs.scenario"](),
	exam_ai_review: () => m["admin.premium.costs.examReview"](),
	study_plan: () => m["admin.premium.costs.studyPlan"](),
};

function formatUpdated(iso: string | undefined): string {
	if (!iso) return "—";
	const date = new Date(iso);
	return Number.isNaN(date.getTime()) ? "—" : date.toLocaleString();
}

export function PricingPanel() {
	const costsQuery = useAdminActionCosts();
	const saveCosts = useUpdateActionCosts();
	const [costs, setCosts] = useState<ActionCostInput[]>([]);

	useEffect(() => {
		if (costsQuery.data) {
			const byAction = new Map(
				costsQuery.data.map((row) => [row.action, row.credits]),
			);
			setCosts(
				PAID_ACTIONS.map((action) => ({
					action,
					credits: byAction.get(action) ?? 0,
				})),
			);
		}
	}, [costsQuery.data]);

	if (costsQuery.isPending) {
		return <Skeleton className="h-64 w-full" />;
	}
	if (costsQuery.isError) {
		return (
			<p className="text-sm text-destructive">
				{m["admin.premium.loadError"]()}
			</p>
		);
	}

	const costRows = PAID_ACTIONS.map((action) => {
		const draft = costs.find((row) => row.action === action);
		const meta = costsQuery.data?.find((row) => row.action === action);
		return {
			action,
			credits: draft?.credits ?? 0,
			updatedAt: meta?.updatedAt,
		};
	});

	function updateCost(action: AccessAction, credits: number) {
		setCosts((current) =>
			current.map((row) => (row.action === action ? { ...row, credits } : row)),
		);
	}

	const costColumns: DataTableColumn<(typeof costRows)[number]>[] = [
		{
			id: "action",
			header: m["admin.premium.costs.action"](),
			cell: (row) => (
				<span className="font-medium">{ACTION_LABELS[row.action]()}</span>
			),
		},
		{
			id: "credits",
			header: m["admin.premium.costs.credits"](),
			className: "w-40",
			cell: (row) => (
				<Input
					aria-label={`${ACTION_LABELS[row.action]()} ${m["admin.premium.costs.credits"]()}`}
					type="number"
					min={0}
					max={100000}
					className="w-28"
					value={row.credits}
					onChange={(event) =>
						updateCost(row.action, Number(event.target.value))
					}
				/>
			),
		},
		{
			id: "updated",
			header: m["admin.premium.costs.updated"](),
			className: "w-56",
			cell: (row) => (
				<span className="text-muted-foreground">
					{formatUpdated(row.updatedAt)}
				</span>
			),
		},
	];

	return (
		<div className="flex flex-col gap-6">
			<section className="flex flex-col gap-3">
				<div>
					<h2 className="text-sm font-bold">
						{m["admin.premium.costs.title"]()}
					</h2>
					<p className="text-xs text-muted-foreground">
						{m["admin.premium.costs.hint"]()}
					</p>
				</div>
				<DataTable
					columns={costColumns}
					rows={costRows}
					rowKey={(row) => row.action}
				/>
				<div className="flex justify-end">
					<SubmitButton
						type="button"
						pending={saveCosts.isPending}
						onClick={() => {
							saveCosts.mutate(
								{ costs },
								{
									onSuccess: () =>
										toast.success(m["admin.premium.costs.saved"]()),
									onError: () => toast.error(m["admin.toast.error"]()),
								},
							);
						}}
					>
						{m["admin.premium.costs.save"]()}
					</SubmitButton>
				</div>
			</section>
		</div>
	);
}
