import type { StoryItem } from "@engflex/contracts";
import type { CSSProperties } from "react";
import { m } from "#/paraglide/messages";
import { BookCover } from "./book-cover/book-cover";
import { ShelfSpine } from "./shelf-spine";

export function ShelfBook({
	story,
	index,
	active,
	onSelect,
}: {
	story: StoryItem;
	index: number;
	active: boolean;
	onSelect: (index: number, element: HTMLButtonElement) => void;
}) {
	const hue =
		Array.from(story.id).reduce(
			(value, char) => value + char.charCodeAt(0),
			0,
		) % 360;
	return (
		<button
			type="button"
			className="absolute top-[calc(var(--book-height)/-2)] left-[calc(var(--spine-width)/-2)] h-[var(--book-height)] w-[var(--spine-width)] cursor-pointer will-change-transform [transform-style:preserve-3d] focus-visible:outline-none focus-visible:[&>span]:outline-3 focus-visible:[&>span]:outline-primary focus-visible:[&>span]:outline-offset-[5px]"
			data-book-index={index}
			style={{ "--spine-hue": hue } as CSSProperties}
			tabIndex={active ? 0 : -1}
			aria-label={`${m["stories.shelf.openStory"]()}: ${story.title}`}
			onClick={(event) => onSelect(index, event.currentTarget)}
		>
			<ShelfSpine story={story} />
			<span className="absolute top-0 left-[calc((var(--spine-width)-var(--cover-width))/2)] block h-[var(--book-height)] w-[var(--cover-width)] rounded-[3px] shadow-[0_30px_60px_-28px_#14100a8c] [backface-visibility:hidden] [transform:rotateY(90deg)_translateZ(calc(var(--spine-width)/2))] after:pointer-events-none after:absolute after:inset-0 after:rounded-[inherit] after:bg-black after:content-[''] after:[opacity:var(--cover-shade,0)]">
				<BookCover>
					{story.thumbnailUrl ? (
						<img
							src={story.thumbnailUrl}
							alt=""
							draggable={false}
							loading="lazy"
						/>
					) : (
						<span className="grid h-full place-items-center p-[12%] text-center text-[#4a3827] text-2xl">
							{story.title}
						</span>
					)}
				</BookCover>
			</span>
		</button>
	);
}
