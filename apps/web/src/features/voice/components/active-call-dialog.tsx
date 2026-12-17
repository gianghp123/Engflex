import { Button } from "#/components/ui/button";
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from "#/components/ui/dialog";
import { m } from "#/paraglide/messages";

/** 409 active_conversation dialog for conversation-create entry points:
 *  the account already has a call in progress on another device/session. */
export function ActiveCallDialog({
	open,
	onClose,
}: {
	open: boolean;
	onClose: () => void;
}) {
	return (
		<Dialog open={open} onOpenChange={(next) => !next && onClose()}>
			<DialogContent>
				<DialogHeader>
					<DialogTitle>{m["voice.create.active.title"]()}</DialogTitle>
					<DialogDescription>
						{m["voice.create.active.body"]()}
					</DialogDescription>
				</DialogHeader>
				<DialogFooter>
					<Button type="button" variant="outline" onClick={onClose}>
						{m["voice.create.active.close"]()}
					</Button>
				</DialogFooter>
			</DialogContent>
		</Dialog>
	);
}
