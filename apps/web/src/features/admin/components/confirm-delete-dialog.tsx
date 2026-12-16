import type { UsageItem } from "@engflex/contracts";
import { SubmitButton } from "#/components/common/submit-button";
import {
	AlertDialog,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
} from "#/components/ui/alert-dialog";
import { m } from "#/paraglide/messages";

export function ConfirmDeleteDialog({
	open,
	onOpenChange,
	onConfirm,
	pending = false,
	title,
	description,
	usage,
}: {
	open: boolean;
	onOpenChange: (open: boolean) => void;
	onConfirm: () => void;
	pending?: boolean;
	title?: string;
	description?: string;
	// The admin delete-impact block: dependent-row counts ("3 bookmarks",
	// "0 comments") fetched alongside the row being deleted. A zero count is
	// still shown — its absence would read as "not checked".
	usage?: UsageItem[] | null;
}) {
	return (
		<AlertDialog open={open} onOpenChange={onOpenChange}>
			<AlertDialogContent>
				<AlertDialogHeader>
					<AlertDialogTitle>
						{title ?? m["admin.confirm.deleteTitle"]()}
					</AlertDialogTitle>
					<AlertDialogDescription>
						{description ?? m["admin.confirm.deleteDescription"]()}
					</AlertDialogDescription>
				</AlertDialogHeader>
				{usage && usage.length > 0 && (
					<div className="text-muted-foreground text-sm">
						<p>{m["admin.confirm.usageIntro"]()}</p>
						<ul className="mt-1 list-inside list-disc">
							{usage.map((item) => (
								<li key={item.label}>
									{item.count} {item.label}
								</li>
							))}
						</ul>
					</div>
				)}
				<AlertDialogFooter>
					<AlertDialogCancel>{m["admin.actions.cancel"]()}</AlertDialogCancel>
					<SubmitButton
						type="button"
						variant="destructive"
						pending={pending}
						onClick={onConfirm}
					>
						{m["admin.actions.delete"]()}
					</SubmitButton>
				</AlertDialogFooter>
			</AlertDialogContent>
		</AlertDialog>
	);
}
