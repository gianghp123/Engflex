import { cn } from "cn";
import { Check, Copy } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import { Button } from "#/components/ui/button";
import {
	Tooltip,
	TooltipContent,
	TooltipTrigger,
} from "#/components/ui/tooltip";
import { m } from "#/paraglide/messages";

/**
 * The app's one copy affordance: a borderless ghost icon that flips to a check
 * for a moment after a successful write. No visible label by default — the
 * tooltip and `aria-label` carry the action, and the name swaps to "copied"
 * while the check is showing, so pointer and assistive users get the same
 * confirmation. `showLabel` opts into the action-name toolbar form.
 * `value` empty or `disabled` turns it off (nothing to copy yet).
 */
export function CopyButton({
	value,
	disabled = false,
	size = "icon-sm",
	className,
	label = m["common.actions.copy"](),
	showLabel = false,
}: {
	value: string;
	disabled?: boolean;
	size?: "icon-xs" | "icon-sm" | "icon" | "sm";
	className?: string;
	label?: string;
	/** Render the action name beside the icon (detail-page toolbar). */
	showLabel?: boolean;
}) {
	const [copied, setCopied] = useState(false);
	const resetTimer = useRef<number | undefined>(undefined);

	useEffect(() => () => window.clearTimeout(resetTimer.current), []);

	async function handleCopy() {
		if (!value) return;
		try {
			await navigator.clipboard.writeText(value);
			setCopied(true);
			window.clearTimeout(resetTimer.current);
			resetTimer.current = window.setTimeout(() => setCopied(false), 1200);
		} catch {
			toast.error(m["common.toast.clipboardUnavailable"]());
		}
	}

	const activeLabel = copied ? m["common.toast.copiedClipboard"]() : label;

	return (
		<Tooltip>
			<TooltipTrigger asChild>
				<Button
					type="button"
					variant="ghost"
					size={showLabel ? "sm" : size}
					disabled={disabled || !value}
					aria-label={activeLabel}
					className={cn("shrink-0 text-muted-foreground", className)}
					onClick={handleCopy}
				>
					{copied ? <Check className="text-accuracy" /> : <Copy />}
					{showLabel ? <span>{activeLabel}</span> : null}
				</Button>
			</TooltipTrigger>
			<TooltipContent>{activeLabel}</TooltipContent>
		</Tooltip>
	);
}
