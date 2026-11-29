import { Loader2 } from "lucide-react";
import { useState } from "react";
import { Button } from "#/components/ui/button";
import { Textarea } from "#/components/ui/textarea";
import { m } from "#/paraglide/messages";

const MAX_LENGTH = 2000;

/**
 * The one editor used for new comments, replies, and edits — they differ
 * only in placeholder, initial text, and whether a cancel button shows.
 */
export function CommentForm({
	initialValue = "",
	placeholder,
	submitLabel,
	isPending,
	autoFocus,
	onSubmit,
	onCancel,
}: {
	initialValue?: string;
	placeholder: string;
	submitLabel: string;
	isPending: boolean;
	autoFocus?: boolean;
	onSubmit: (body: string) => void;
	onCancel?: () => void;
}) {
	const [value, setValue] = useState(initialValue);
	const trimmed = value.trim();
	const tooLong = value.length > MAX_LENGTH;
	const canSubmit = trimmed.length > 0 && !tooLong && !isPending;

	return (
		<form
			className="flex flex-col gap-2"
			onSubmit={(event) => {
				event.preventDefault();
				if (!canSubmit) return;
				onSubmit(trimmed);
				setValue("");
			}}
		>
			<Textarea
				value={value}
				autoFocus={autoFocus}
				placeholder={placeholder}
				rows={3}
				onChange={(event) => setValue(event.target.value)}
				// Enter sends, Shift+Enter breaks the line: the body is short
				// prose, so requiring a mouse trip to the button for every
				// comment is the wrong default.
				onKeyDown={(event) => {
					if (event.key !== "Enter" || event.shiftKey) return;
					event.preventDefault();
					if (!canSubmit) return;
					onSubmit(trimmed);
					setValue("");
				}}
			/>
			<div className="flex items-center justify-end gap-2">
				{tooLong ? (
					<span className="mr-auto text-xs text-destructive">
						{value.length} / {MAX_LENGTH}
					</span>
				) : null}
				{onCancel ? (
					<Button
						type="button"
						variant="ghost"
						size="sm"
						onClick={onCancel}
						disabled={isPending}
					>
						{m["comments.cancel"]()}
					</Button>
				) : null}
				<Button type="submit" size="sm" disabled={!canSubmit}>
					{isPending ? (
						<Loader2 className="size-4 animate-spin" />
					) : (
						submitLabel
					)}
				</Button>
			</div>
		</form>
	);
}
