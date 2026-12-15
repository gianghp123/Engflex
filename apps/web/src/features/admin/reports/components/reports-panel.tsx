import type {
	ConversationReport,
	ConversationReportCategory,
	ConversationReportStatus,
	ResolveConversationReport,
} from "@engflex/contracts";
import {
	CONVERSATION_REPORT_STATUS_VALUES,
	DefaultPageSize,
} from "@engflex/contracts";
import { useState } from "react";
import { toast } from "sonner";
import { SubmitButton } from "#/components/common/submit-button";
import { Badge } from "#/components/ui/badge";
import { Button } from "#/components/ui/button";
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from "#/components/ui/dialog";
import { Field, FieldLabel } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "#/components/ui/select";
import { Switch } from "#/components/ui/switch";
import { Textarea } from "#/components/ui/textarea";
import {
	DataTable,
	type DataTableColumn,
} from "#/features/admin/components/data-table";
import {
	useConversationReports,
	useRefundUserCredits,
	useResolveConversationReport,
} from "#/features/admin/reports/queries";
import { ApiError } from "#/lib/api";
import { enumOptions } from "#/lib/enum-options";
import { m } from "#/paraglide/messages";

const STATUS_LABELS: Record<ConversationReportStatus, () => string> = {
	open: () => m["admin.reports.status.open"](),
	resolved: () => m["admin.reports.status.resolved"](),
	dismissed: () => m["admin.reports.status.dismissed"](),
};

const CATEGORY_LABELS: Record<ConversationReportCategory, () => string> = {
	session_error: () => m["voice.room.report.category.sessionError"](),
	audio_problem: () => m["voice.room.report.category.audioProblem"](),
	billing: () => m["voice.room.report.category.billing"](),
	other: () => m["voice.room.report.category.other"](),
};

export function ReportsPanel() {
	const [page, setPage] = useState(1);
	const [status, setStatus] = useState<ConversationReportStatus | "">("open");
	const query = useConversationReports(page, DefaultPageSize, status);
	const resolveMutation = useResolveConversationReport();
	const refundMutation = useRefundUserCredits();

	const [target, setTarget] = useState<ConversationReport | null>(null);
	const [adminNote, setAdminNote] = useState("");
	const [doRefund, setDoRefund] = useState(false);
	const [userId, setUserId] = useState("");
	const [amount, setAmount] = useState("1");
	const [reason, setReason] = useState("");
	const [refundId, setRefundId] = useState(() => crypto.randomUUID());
	const parsedAmount = Number(amount);
	const refundAmountValid =
		Number.isInteger(parsedAmount) &&
		parsedAmount >= 1 &&
		parsedAmount <= 100000;

	const rows = query.data?.items ?? [];
	const columns: DataTableColumn<ConversationReport>[] = [
		{
			id: "created",
			header: m["admin.reports.columns.created"](),
			cell: (row) => new Date(row.createdAt).toLocaleString(),
		},
		{
			id: "user",
			header: m["admin.reports.columns.user"](),
			wrap: true,
			cell: (row) => row.userId,
		},
		{
			id: "conversation",
			header: m["admin.reports.columns.conversation"](),
			wrap: true,
			cell: (row) => (
				<span className="font-mono text-xs">{row.conversationId}</span>
			),
		},
		{
			id: "category",
			header: m["admin.reports.columns.category"](),
			cell: (row) => CATEGORY_LABELS[row.category](),
		},
		{
			id: "message",
			header: m["admin.reports.columns.message"](),
			wrap: true,
			cell: (row) => row.message,
		},
		{
			id: "status",
			header: m["admin.reports.columns.status"](),
			cell: (row) => (
				<Badge variant={row.status === "open" ? "default" : "secondary"}>
					{STATUS_LABELS[row.status]()}
				</Badge>
			),
		},
		{
			id: "refunded",
			header: m["admin.reports.columns.refunded"](),
			cell: (row) =>
				row.refundedCredits > 0 ? String(row.refundedCredits) : "—",
		},
		{
			id: "actions",
			header: "",
			cell: (row) =>
				row.status === "open" ? (
					<Button
						type="button"
						variant="outline"
						size="sm"
						onClick={() => {
							setTarget(row);
							setAdminNote("");
							setDoRefund(row.category === "billing");
						}}
					>
						{m["admin.reports.resolve"]()}
					</Button>
				) : null,
		},
	];

	function submitResolve() {
		if (!target) return;
		const body: ResolveConversationReport = {
			status: "resolved",
			adminNote,
			refund: doRefund,
		};
		resolveMutation.mutate(
			{ id: target.id, body },
			{
				onSuccess: (report) => {
					toast.success(
						m["admin.reports.refundedCredits"]({
							credits: report.refundedCredits,
						}),
					);
					setTarget(null);
				},
				onError: (error) =>
					toast.error(
						error instanceof Error ? error.message : m["admin.toast.error"](),
					),
			},
		);
	}

	function submitDirectRefund() {
		if (!refundAmountValid) return;
		refundMutation.mutate(
			{ userId: userId.trim(), amount: parsedAmount, reason, refundId },
			{
				onSuccess: (result) => {
					if (result.refundedCredits === 0) {
						toast.info(m["admin.reports.nothingToRefund"]());
					} else {
						toast.success(
							m["admin.reports.refundedCredits"]({
								credits: result.refundedCredits,
							}),
						);
					}
					setUserId("");
					setAmount("1");
					setReason("");
					setRefundId(crypto.randomUUID());
				},
				onError: (error) => {
					// A 409 consumed the idempotency key without refunding:
					// rotate it so the form can be reused for another user.
					// Other errors keep the key for a safe retry.
					if (error instanceof ApiError && error.status === 409) {
						setRefundId(crypto.randomUUID());
					}
					toast.error(
						error instanceof Error ? error.message : m["admin.toast.error"](),
					);
				},
			},
		);
	}

	return (
		<div className="flex flex-col gap-6">
			<div className="flex flex-wrap items-end gap-3">
				<Field className="w-52">
					<FieldLabel>{m["admin.reports.columns.status"]()}</FieldLabel>
					<Select
						value={status || "all"}
						onValueChange={(value) => {
							setStatus(
								value === "all" ? "" : (value as ConversationReportStatus),
							);
							setPage(1);
						}}
					>
						<SelectTrigger>
							<SelectValue />
						</SelectTrigger>
						<SelectContent>
							<SelectItem value="all">
								{m["admin.reports.tabs.all"]()}
							</SelectItem>
							{enumOptions(
								CONVERSATION_REPORT_STATUS_VALUES,
								STATUS_LABELS,
							).map((option) => (
								<SelectItem key={option.value} value={option.value}>
									{option.label()}
								</SelectItem>
							))}
						</SelectContent>
					</Select>
				</Field>
			</div>

			<DataTable
				columns={columns}
				rows={rows}
				rowKey={(row) => row.id}
				isLoading={query.isPending}
				isError={query.isError}
				isRetrying={query.isRefetching}
				onRetry={() => void query.refetch()}
				pagination={query.data?.pagination}
				onPageChange={setPage}
			/>

			<section className="surface-card flex flex-col gap-3 p-5">
				<div>
					<h2 className="text-base font-bold text-foreground">
						{m["admin.reports.directTitle"]()}
					</h2>
					<p className="text-sm text-muted-foreground">
						{m["admin.reports.directDescription"]()}
					</p>
				</div>
				<Field>
					<FieldLabel>{m["admin.reports.userId"]()}</FieldLabel>
					<Input
						value={userId}
						onChange={(event) => setUserId(event.target.value)}
						placeholder="user_..."
					/>
				</Field>
				<Field>
					<FieldLabel>{m["admin.reports.credits"]()}</FieldLabel>
					<Input
						type="number"
						min={1}
						max={100000}
						step={1}
						value={amount}
						onChange={(event) => setAmount(event.target.value)}
					/>
				</Field>
				<Field>
					<FieldLabel>{m["admin.reports.reason"]()}</FieldLabel>
					<Textarea
						value={reason}
						onChange={(event) => setReason(event.target.value)}
						maxLength={2000}
					/>
				</Field>
				<SubmitButton
					type="button"
					className="w-fit"
					pending={refundMutation.isPending}
					disabled={
						!userId.trim() || !refundAmountValid || reason.trim().length === 0
					}
					onClick={submitDirectRefund}
				>
					{m["admin.reports.refundSubmit"]()}
				</SubmitButton>
			</section>

			<Dialog
				open={target !== null}
				onOpenChange={(open) => !open && setTarget(null)}
			>
				<DialogContent>
					<DialogHeader>
						<DialogTitle>{m["admin.reports.resolve"]()}</DialogTitle>
						<DialogDescription>
							{m["admin.reports.columns.conversation"]()}:{" "}
							{target?.conversationId}
						</DialogDescription>
					</DialogHeader>
					<div className="flex flex-col gap-4">
						<Field>
							<FieldLabel>{m["admin.reports.adminNote"]()}</FieldLabel>
							<Textarea
								value={adminNote}
								onChange={(event) => setAdminNote(event.target.value)}
								maxLength={2000}
							/>
						</Field>
						<label
							htmlFor="report-refund"
							className="flex items-center gap-2 text-sm"
						>
							<Switch
								id="report-refund"
								checked={doRefund}
								onCheckedChange={setDoRefund}
							/>
							{m["admin.reports.refundLabel"]()}
						</label>
					</div>
					<DialogFooter>
						<SubmitButton
							type="button"
							pending={resolveMutation.isPending}
							onClick={submitResolve}
						>
							{m["admin.reports.resolve"]()}
						</SubmitButton>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</div>
	);
}
