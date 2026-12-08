import type { StoryItem } from "@engflex/contracts";
import { m } from "#/paraglide/messages";

export function ShelfCaption({ story }: { story: StoryItem | undefined }) {
	if (!story) return null;
	return (
		<div
			className="relative h-[140px] px-6 py-2 text-center"
			aria-live="polite"
			aria-atomic="true"
		>
			<div className="overflow-hidden">
				<div
					key={story.id}
					className="motion-safe:animate-[story-caption-rise_650ms_cubic-bezier(0.2,0.8,0.2,1)]"
				>
					<h2 className="line-clamp-2 overflow-hidden text-[clamp(22px,3vw,34px)] font-[650] leading-[1.2] tracking-[-0.03em]">
						{story.title}
					</h2>
					{story.titleVietnamese ? (
						<p className="mt-1.5 truncate text-sm text-muted-foreground">
							{story.titleVietnamese}
						</p>
					) : null}
					<p className="mt-1.5 truncate text-[11px] tracking-[0.05em] text-muted-foreground">
						{story.cefrLevel} · {story.topic} ·{" "}
						{m["stories.card.minutes"]({
							count: Math.max(1, Math.round(story.duration / 60)),
						})}
					</p>
				</div>
			</div>
		</div>
	);
}
