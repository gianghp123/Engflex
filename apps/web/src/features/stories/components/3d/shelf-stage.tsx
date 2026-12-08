import type { StoryItem } from "@engflex/contracts";
import { ShelfBook } from "./shelf-book";

export function ShelfStage({
	items,
	active,
	onSelect,
}: {
	items: StoryItem[];
	active: number;
	onSelect: (index: number, element: HTMLButtonElement) => void;
}) {
	return (
		<div className="absolute inset-0 [perspective:2200px] [perspective-origin:50%_50%]">
			<div className="absolute top-[calc(var(--book-height)/2+20px)] left-1/2 size-0 [transform-style:preserve-3d]">
				{items.map((story, index) => (
					<ShelfBook
						key={story.id}
						story={story}
						index={index}
						active={active === index}
						onSelect={onSelect}
					/>
				))}
			</div>
		</div>
	);
}
