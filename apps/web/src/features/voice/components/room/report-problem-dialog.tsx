import {
	CONVERSATION_REPORT_CATEGORY_VALUES,
	type ConversationReportCategory,
} from "@engflex/contracts";
import { Flag } from "lucide-react";
import { type ReactNode, useState } from "react";
import { SubmitButton } from "#/components/common/submit-button";
import { Button } from "#/components/ui/button";
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
	DialogTrigger,
} from "#/components/ui/dialog";
import { Field, FieldLabel } from "#/components/ui/field";
import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "#/components/ui/select";
import { Textarea } from "#/components/ui/textarea";
import { env } from "#/env";
import { useReportOutbox } from "#/features/voice/reports/use-report-outbox";
import { enumOptions } from "#/lib/enum-options";
import { m } from "#/paraglide/messages";

const CATEGORY_LABELS: Record<ConversationReportCategory, () => string> = {
	session_error: () => m["voice.room.report.category.sessionError"](),
	audio_problem: () => m["voice.room.report.category.audioProblem"](),
	billing: () => m["voice.room.report.category.billing"](),
	other: () => m["voice.room.report.category.other"](),
};

export function ReportProblemDialog({
	conversationId,
	clientErrorCode = "",
	trigger,
	open: openProp,
	onOpenChange,
}: {
	conversationId: string;
	clientErrorCode?: string;
	trigger?: ReactNode | null;
	open?: boolean;
	onOpenChange?: (open: boolean) => void;
}) {
	const [localOpen, setLocalOpen] = useState(false);
	const controlled = openProp !== undefined;
	const open = controlled ? openProp : localOpen;
	const setOpen = (next: boolean) => {
		onOpenChange?.(next);
		if (!controlled) setLocalOpen(next);
	};
	const [category, setCategory] =
		useState<ConversationReportCategory>("session_error");
	const [message, setMessage] = useState("");
	const [done, setDone] = useState<"sent" | "queued" | "failed" | null>(null);
	const [submitting, setSubmitting] = useState(false);
	const { report, flushing } = useReportOutbox();
	const options = enumOptions(
		CONVERSATION_REPORT_CATEGORY_VALUES,
		CATEGORY_LABELS,
	);

	async function submit() {
		if (submitting) return;
		setSubmitting(true);
		try {
			const result = await report({
				conversationId,
				category,
				message,
				clientErrorCode,
			});
			if (result.sent > 0) {
				setDone("sent");
			} else if (result.kept > 0) {
				setDone("queued");
			} else {
				setDone("failed");
			}
		} catch {
			setDone("failed");
		} finally {
			setSubmitting(false);
		}
	}

	const supportEmail = env.VITE_SUPPORT_EMAIL;
	const mailto = supportEmail
		? `mailto:${supportEmail}?subject=${encodeURIComponent(
				"Engflex session report",
			)}&body=${encodeURIComponent(
				`Session: ${conversationId}\nError: ${clientErrorCode}\n\n`,
			)}`
		: null;

	return (
		<Dialog
			open={open}
			onOpenChange={(next) => {
				setOpen(next);
				if (!next) setDone(null);
			}}
		>
			{trigger !== null ? (
				<DialogTrigger asChild>
					{trigger ?? (
						<Button type="button" variant="outline">
							<Flag data-icon="inline-start" />
							{m["voice.room.report.action"]()}
						</Button>
					)}
				</DialogTrigger>
			) : null}
			<DialogContent>
				<DialogHeader>
					<DialogTitle>{m["voice.room.report.title"]()}</DialogTitle>
					<DialogDescription>
						{m["voice.room.report.description"]()}
					</DialogDescription>
				</DialogHeader>
				{done ? (
					<div className="flex flex-col gap-3">
						<p className="text-sm text-foreground">
							{done === "sent"
								? m["voice.room.report.sent"]()
								: done === "queued"
									? m["voice.room.report.queued"]()
									: m["voice.room.report.failed"]()}
						</p>
						<p className="text-xs text-muted-foreground">
							{m["voice.room.report.reference"]({ id: conversationId })}
						</p>
						{mailto ? (
							<a className="text-sm font-bold underline" href={mailto}>
								{m["voice.room.report.support"]()}
							</a>
						) : null}
					</div>
				) : (
					<div className="flex flex-col gap-4">
						<Field>
							<FieldLabel>{m["voice.room.report.categoryLabel"]()}</FieldLabel>
							<Select
								value={category}
								onValueChange={(value) =>
									setCategory(value as ConversationReportCategory)
								}
							>
								<SelectTrigger>
									<SelectValue />
								</SelectTrigger>
								<SelectContent>
									{options.map((option) => (
										<SelectItem key={option.value} value={option.value}>
											{option.label()}
										</SelectItem>
									))}
								</SelectContent>
							</Select>
						</Field>
						<Field>
							<FieldLabel htmlFor="report-message">
								{m["voice.room.report.messageLabel"]()}
							</FieldLabel>
							<Textarea
								id="report-message"
								value={message}
								onChange={(event) => setMessage(event.target.value)}
								maxLength={2000}
								placeholder={m["voice.room.report.messagePlaceholder"]()}
							/>
						</Field>
						<DialogFooter>
							<SubmitButton
								type="button"
								pending={flushing || submitting}
								disabled={message.trim().length === 0}
								onClick={() => void submit()}
							>
								{m["voice.room.report.submit"]()}
							</SubmitButton>
						</DialogFooter>
					</div>
				)}
			</DialogContent>
		</Dialog>
	);
}
