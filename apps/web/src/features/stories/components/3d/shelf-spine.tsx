import type { StoryItem } from "@engflex/contracts";
import { BookOpen } from "lucide-react";

export function ShelfSpine({ story }: { story: StoryItem }) {
	const initialLetter = story.title.trim().charAt(0).toUpperCase() || "★";

	return (
		<span
			className="absolute top-0 left-0 block h-[var(--book-height)] w-[var(--spine-width)] rounded-[3px] text-[#f2e8d0] [backface-visibility:hidden] [box-shadow:inset_0_0_0_1px_#20180f70] [transform:translateZ(calc(var(--cover-width)/2))] after:pointer-events-none after:absolute after:inset-0 after:rounded-[inherit] after:bg-black after:content-[''] after:[opacity:var(--spine-shade,0)]"
			style={{
				background:
					"linear-gradient(90deg, #0006, #fff2 8%, transparent 16%, #0002 80%, #fff3 93%, #0006), hsl(var(--spine-hue) 23% 34%)",
			}}
			aria-hidden="true"
		>
			<span className="absolute top-0 left-0 h-[clamp(52px,calc(var(--book-height)*0.22),82px)] w-full overflow-hidden rounded-t-[3px] border-b-2 border-black/45 bg-[#181410] [box-shadow:inset_0_-2px_5px_rgba(0,0,0,0.5),inset_0_1px_2px_rgba(255,255,255,0.15)]">
				{story.thumbnailUrl ? (
					<img
						src={story.thumbnailUrl}
						alt=""
						className="block size-full object-cover object-[center_20%] [filter:saturate(0.85)_sepia(0.2)_contrast(1.05)]"
						loading="lazy"
					/>
				) : (
					<span className="grid size-full place-items-center font-bold font-serif text-[#e8dcc4] text-[18px] [background:radial-gradient(circle_at_center,rgba(255,255,255,0.1),transparent_70%)]">
						{initialLetter}
					</span>
				)}
				<span
					className="pointer-events-none absolute inset-0"
					style={{
						background:
							"linear-gradient(90deg, rgba(0, 0, 0, 0.35), transparent 18%, rgba(255, 255, 255, 0.12) 85%, rgba(0, 0, 0, 0.35)), linear-gradient(180deg, transparent 80%, rgba(0, 0, 0, 0.5))",
					}}
				/>
			</span>
			<span className="pointer-events-none absolute inset-x-0 bottom-[38px] top-[calc(clamp(52px,calc(var(--book-height)*0.22),82px)+8px)] flex items-center justify-center">
				<span className="max-h-full truncate text-center font-bold tracking-[0.05em] text-[clamp(12.5px,calc(var(--book-height)*0.048),16.5px)] [text-orientation:mixed] [writing-mode:vertical-rl]">
					{story.title}
				</span>
			</span>
			<span className="pointer-events-none absolute bottom-1.5 left-0 flex w-full flex-col items-center justify-center gap-0.5">
				{story.cefrLevel ? (
					<span className="rounded-[2px] border border-white/18 bg-black/35 px-1 py-0.5 font-bold text-[#f2e8d0] text-[9px] leading-[1.1] tracking-[0.08em]">
						{story.cefrLevel}
					</span>
				) : null}
				<BookOpen className="size-3.5 text-[#f2e8d0] opacity-75" />
			</span>
		</span>
	);
}
