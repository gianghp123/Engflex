import { cn } from "cn";
import { Star } from "lucide-react";

/** Renders 1–3 earned stars (decorative; pair with a text label in a11y contexts). */
export function StarLine({
	stars,
	max = 3,
	className,
}: {
	stars: number;
	max?: number;
	className?: string;
}) {
	return (
		<span
			aria-hidden="true"
			className={cn("inline-flex items-center gap-0.5", className)}
		>
			{Array.from({ length: max }, (_, index) => (
				<Star
					// biome-ignore lint/suspicious/noArrayIndexKey: fixed star count, purely positional.
					key={index}
					className={cn(
						"size-4",
						index < stars
							? "fill-amber-400 stroke-amber-500"
							: "fill-transparent stroke-border",
					)}
				/>
			))}
		</span>
	);
}
