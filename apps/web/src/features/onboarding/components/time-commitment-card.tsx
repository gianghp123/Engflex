import { cn } from "cn";
import { Badge } from "#/components/ui/badge";
import { m } from "#/paraglide/messages";

export function TimeCommitmentCard({
	minutes,
	label,
	sub,
	recommended = false,
	selected,
	onSelect,
}: {
	minutes: number;
	label: string;
	sub: string;
	recommended?: boolean;
	selected: boolean;
	onSelect: (minutes: number) => void;
}) {
	return (
		<div
			className={cn(
				"relative rounded-[14px] border-2 border-border bg-card transition hover:border-primary/40",
				selected && "energy-card",
			)}
		>
			{recommended ? (
				<Badge className="absolute -top-2.5 right-2.5 z-10" variant="secondary">
					{m["onboarding.time.recommended"]()}
				</Badge>
			) : null}
			<button
				type="button"
				onClick={() => onSelect(minutes)}
				aria-pressed={selected}
				className="flex h-full w-full flex-col items-start gap-1 p-4 text-left"
			>
				<span className="text-lg font-extrabold tracking-tight">
					{m["onboarding.time.minutesUnit"]({ count: minutes })}
				</span>
				<span className="text-xs font-semibold">{label}</span>
				<span className="text-[11px] text-muted-foreground">{sub}</span>
			</button>
		</div>
	);
}
