import type { WordGameChapterCard } from "@engflex/contracts";
import { cn } from "cn";
import { Check, Lock, Play } from "lucide-react";
import { m } from "#/paraglide/messages";
import { StarLine } from "./star-line";

const PER_ROW = 5;

type NodePlacement = {
	chapter: WordGameChapterCard;
	x: number;
	y: number;
	ltr: boolean;
};

function placeNodes(chapters: WordGameChapterCard[]): NodePlacement[] {
	const rows = Math.max(1, Math.ceil(chapters.length / PER_ROW));
	return chapters.map((chapter, index) => {
		const row = Math.floor(index / PER_ROW);
		const within = index % PER_ROW;
		const ltr = row % 2 === 0;
		const col = ltr ? within : PER_ROW - 1 - within;
		return {
			chapter,
			x: 10 + col * 20,
			y: ((row + 0.5) / rows) * 100,
			ltr,
		};
	});
}

function roadPath(nodes: NodePlacement[]): string {
	if (nodes.length === 0) return "";
	let d = `M ${nodes[0].x} ${nodes[0].y}`;
	for (let index = 1; index < nodes.length; index += 1) {
		const from = nodes[index - 1];
		const to = nodes[index];
		if (Math.abs(from.y - to.y) < 0.001) {
			const midX = (from.x + to.x) / 2;
			d += ` C ${midX} ${from.y} ${midX} ${to.y} ${to.x} ${to.y}`;
		} else {
			const edge = from.ltr ? 106 : -6;
			d += ` C ${edge} ${from.y} ${edge} ${to.y} ${to.x} ${to.y}`;
		}
	}
	return d;
}

export function WorldMap({
	chapters,
	passedStars,
	nextOrder,
	selectedOrder,
	onSelect,
}: {
	chapters: WordGameChapterCard[];
	passedStars: Map<number, number>;
	nextOrder: number | null;
	selectedOrder: number | null;
	onSelect: (order: number) => void;
}) {
	const nodes = placeNodes(chapters);
	const rows = Math.max(1, Math.ceil(chapters.length / PER_ROW));
	const path = roadPath(nodes);
	return (
		<div className="relative" style={{ height: rows * 148 + 24 }}>
			<svg
				className="pointer-events-none absolute inset-0 h-full w-full"
				viewBox="0 0 100 100"
				preserveAspectRatio="none"
				aria-hidden="true"
			>
				<path
					d={path}
					fill="none"
					stroke="var(--border)"
					strokeWidth={16}
					strokeLinecap="round"
					vectorEffect="non-scaling-stroke"
				/>
			</svg>
			{nodes.map(({ chapter, x, y }) => {
				const passed = passedStars.has(chapter.order);
				const locked = !passed && chapter.order !== nextOrder;
				const state = passed ? "passed" : locked ? "locked" : "current";
				const stars = passedStars.get(chapter.order) ?? 0;
				const Icon =
					state === "passed" ? Check : state === "locked" ? Lock : Play;
				return (
					<div
						key={chapter.order}
						className="absolute flex w-24 -translate-x-1/2 -translate-y-1/2 flex-col items-center"
						style={{ left: `${x}%`, top: `${y}%` }}
					>
						{state === "current" && (
							<span className="absolute -top-7 rounded-full bg-primary px-2 py-0.5 text-[10px] font-bold whitespace-nowrap text-primary-foreground">
								{m["wordgame.hub.youAreHere"]()}
							</span>
						)}
						{state === "locked" ? (
							<button
								type="button"
								disabled
								aria-label={m["wordgame.hub.lockedNode"]({
									order: chapter.order,
									text: chapter.text,
								})}
								className="flex size-12 items-center justify-center rounded-full border-[3px] border-dashed border-border bg-muted text-muted-foreground"
							>
								<Icon className="size-5" aria-hidden="true" />
							</button>
						) : (
							<button
								type="button"
								onClick={() => onSelect(chapter.order)}
								aria-label={m["wordgame.hub.node"]({
									order: chapter.order,
									text: chapter.text,
									stars,
									max: 3,
								})}
								className={cn(
									"relative flex size-12 items-center justify-center rounded-full border-[3px] transition-shadow",
									state === "passed" &&
										"border-emerald-600 bg-emerald-50 text-emerald-700",
									state === "current" &&
										"border-primary bg-card text-primary shadow-md",
									selectedOrder === chapter.order &&
										"outline-2 outline-offset-2 outline-accuracy",
								)}
							>
								<Icon className="size-5" aria-hidden="true" />
								<span className="absolute -right-1.5 -bottom-1.5 flex size-5 items-center justify-center rounded-full border bg-card text-[10px] font-bold text-foreground tabular-nums">
									{chapter.order}
								</span>
							</button>
						)}
						<span
							className={cn(
								"mt-1.5 text-center text-[11px] leading-tight font-bold",
								state === "locked" && "text-muted-foreground",
							)}
						>
							{chapter.text}
						</span>
						{passed && (
							<StarLine stars={stars} className="mt-0.5 [&_svg]:size-3" />
						)}
					</div>
				);
			})}
		</div>
	);
}
