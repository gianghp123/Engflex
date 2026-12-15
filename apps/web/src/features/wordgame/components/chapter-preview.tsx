import type { WordGameChapterCard } from "@engflex/contracts";
import { Link } from "@tanstack/react-router";
import { Play } from "lucide-react";
import { APP_ROUTES } from "#/app/app-route";
import { Button } from "#/components/ui/button";
import { m } from "#/paraglide/messages";
import { useWordGameChapter } from "../queries";
import { StarLine } from "./star-line";

export function ChapterPreview({
	order,
	card,
	stars,
	unlocked,
}: {
	order: number | null;
	card: WordGameChapterCard | undefined;
	stars: number | null;
	unlocked: boolean;
}) {
	const chapterQuery = useWordGameChapter(order ?? 0);
	if (order === null || !card) {
		return (
			<aside className="surface-card flex min-h-64 items-center justify-center p-5 text-sm text-muted-foreground">
				{m["wordgame.hub.selectChapter"]()}
			</aside>
		);
	}
	const detail = chapterQuery.data?.chapter;
	return (
		<aside className="surface-card flex flex-col gap-3 p-5">
			<span className="text-[10.5px] font-bold tracking-wide text-muted-foreground uppercase">
				{m["wordgame.hub.chapterLabel"]({ order })}
			</span>
			<div>
				<div className="text-3xl leading-tight font-bold">{card.text}</div>
				{detail ? (
					<div className="mt-0.5 text-base text-muted-foreground">
						/{detail.ipa}/
					</div>
				) : null}
			</div>
			{detail ? (
				<p className="text-xs leading-relaxed text-muted-foreground">
					{detail.meaning}
				</p>
			) : null}
			{stars !== null && (
				<dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-xs">
					<dt className="text-muted-foreground">
						{m["wordgame.hub.bestLabel"]()}
					</dt>
					<dd>
						<StarLine stars={stars} />
					</dd>
				</dl>
			)}
			{unlocked ? (
				<Button asChild className="btn btn-primary w-full justify-center">
					<Link
						to={APP_ROUTES.WORD_GAME.CHAPTER}
						params={{ order: String(order) }}
					>
						<Play className="size-4" aria-hidden="true" />
						{stars !== null
							? m["wordgame.hub.replayChapter"]({ order })
							: m["wordgame.hub.playChapter"]({ order })}
					</Link>
				</Button>
			) : (
				<p className="text-xs text-muted-foreground">
					{m["wordgame.hub.lockedHint"]({ order: order - 1 })}
				</p>
			)}
			{stars !== null && (
				<p className="text-[11px] text-muted-foreground">
					{m["wordgame.hub.bestKept"]()}
				</p>
			)}
		</aside>
	);
}
