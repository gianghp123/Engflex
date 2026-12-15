import { cn } from "cn";
import { Star } from "lucide-react";
import { m } from "#/paraglide/messages";

/** Five pass stars: yellow = a passed (correct) try, outline = remaining. */
export function PassStars({
	correct,
	max = 5,
	className,
}: {
	correct: number;
	max?: number;
	className?: string;
}) {
	const filled = Math.min(max, Math.max(0, correct));
	return (
		<span
			role="img"
			aria-label={m["wordgame.chapter.passStars"]({ correct: filled, max })}
			className={cn("inline-flex items-center gap-1", className)}
		>
			{Array.from({ length: max }, (_, index) => (
				<Star
					// biome-ignore lint/suspicious/noArrayIndexKey: fixed star count, purely positional.
					key={index}
					aria-hidden="true"
					className={cn(
						"size-6",
						index < filled
							? "fill-amber-400 stroke-amber-500"
							: "fill-transparent stroke-border",
					)}
				/>
			))}
		</span>
	);
}
