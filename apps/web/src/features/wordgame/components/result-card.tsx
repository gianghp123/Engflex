import type {
	WordGameProgressEntry,
	WordGameRunResult,
} from "@engflex/contracts";
import { Link } from "@tanstack/react-router";
import { RotateCcw, Sparkles } from "lucide-react";
import { APP_ROUTES } from "#/app/app-route";
import { Button } from "#/components/ui/button";
import { m } from "#/paraglide/messages";
import { StarLine } from "./star-line";

export function ResultCard({
	order,
	result,
	previousBest,
	newBest,
	hasNext,
	onReplay,
}: {
	order: number;
	result: WordGameRunResult;
	previousBest: WordGameProgressEntry | null;
	newBest: boolean;
	hasNext: boolean;
	onReplay: () => void;
}) {
	const avg = Math.round(result.avgScore);
	const prev =
		previousBest?.stars != null && previousBest.avgScore != null
			? { stars: previousBest.stars, avg: previousBest.avgScore }
			: null;
	return (
		<div className="flex flex-col gap-3" data-testid="wordgame-result">
			<output className="block text-base font-bold">
				{m["wordgame.result.complete"]({ order })}
			</output>
			<div className="flex flex-col items-center gap-1.5">
				<StarLine stars={result.stars} max={3} className="[&_svg]:size-8" />
				{newBest && (
					<span className="inline-flex items-center gap-1 rounded-full bg-accent px-2.5 py-0.5 text-[11px] font-bold text-accent-foreground">
						<Sparkles className="size-3" aria-hidden="true" />
						{m["wordgame.result.newBest"]()}
					</span>
				)}
			</div>
			<div className="grid grid-cols-2 gap-2">
				<div className="rounded-xl border p-2.5">
					<div className="text-[10px] font-bold tracking-wide text-muted-foreground uppercase">
						{m["wordgame.result.avgScore"]()}
					</div>
					<div className="text-xl leading-tight font-bold tabular-nums">
						{avg}
					</div>
					{prev && (
						<div className="text-[10px] text-muted-foreground">
							{m["wordgame.result.bestBefore"]({ score: Math.round(prev.avg) })}
						</div>
					)}
				</div>
				<div className="rounded-xl border p-2.5">
					<div className="text-[10px] font-bold tracking-wide text-muted-foreground uppercase">
						{m["wordgame.result.attempts"]()}
					</div>
					<div className="text-xl leading-tight font-bold tabular-nums">
						{result.attempts}
					</div>
				</div>
			</div>
			{prev && (
				<table className="w-full text-xs">
					<thead>
						<tr className="text-[10px] font-bold tracking-wide text-muted-foreground uppercase">
							<th className="text-left" />
							<th className="text-left">{m["wordgame.result.thisRun"]()}</th>
							<th className="text-left">{m["wordgame.result.prevBest"]()}</th>
						</tr>
					</thead>
					<tbody>
						<tr className="border-t">
							<td className="py-1">{m["wordgame.result.stars"]()}</td>
							<td className="py-1">
								<StarLine stars={result.stars} className="[&_svg]:size-3" />
							</td>
							<td className="py-1">
								<StarLine stars={prev.stars} className="[&_svg]:size-3" />
							</td>
						</tr>
						<tr className="border-t">
							<td className="py-1">{m["wordgame.result.avgScore"]()}</td>
							<td className="py-1 font-semibold tabular-nums">{avg}</td>
							<td className="py-1 tabular-nums">{Math.round(prev.avg)}</td>
						</tr>
					</tbody>
				</table>
			)}
			<div className="mt-1 flex flex-wrap justify-end gap-2">
				<Button type="button" size="sm" variant="outline" onClick={onReplay}>
					<RotateCcw className="size-3.5" aria-hidden="true" />
					{m["wordgame.result.replay"]()}
				</Button>
				<Button asChild size="sm" variant="outline">
					<Link to={APP_ROUTES.WORD_GAME.LIST}>
						{m["wordgame.result.map"]()}
					</Link>
				</Button>
				{hasNext ? (
					<Button asChild size="sm" className="btn btn-primary">
						<Link
							to={APP_ROUTES.WORD_GAME.CHAPTER}
							params={{ order: String(order + 1) }}
						>
							{m["wordgame.result.next"]({ order: order + 1 })}
						</Link>
					</Button>
				) : (
					<Button asChild size="sm" className="btn btn-primary">
						<Link to={APP_ROUTES.WORD_GAME.LIST}>
							{m["wordgame.result.backToMap"]()}
						</Link>
					</Button>
				)}
			</div>
		</div>
	);
}
