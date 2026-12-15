import { Link } from "@tanstack/react-router";
import { Play } from "lucide-react";
import { useMemo, useState } from "react";
import { APP_ROUTES } from "#/app/app-route";
import { CardShell } from "#/components/common/card-shell";
import { MoMascot } from "#/components/common/mo-mascot";
import { PageLayout } from "#/components/common/page-layout";
import { QueryErrorCard } from "#/components/common/query-error-card";
import { Button } from "#/components/ui/button";
import { ToggleGroup, ToggleGroupItem } from "#/components/ui/toggle-group";
import { m } from "#/paraglide/messages";
import { useWordGameMap, useWordGameWorld } from "../queries";
import { ChapterPreview } from "./chapter-preview";
import { StarLine } from "./star-line";
import { WorldMap } from "./world-map";

export function WordGameHub() {
	const mapQuery = useWordGameMap();
	const map = mapQuery.data;
	const passedStars = useMemo(() => {
		const out = new Map<number, number>();
		for (const entry of map?.progress ?? []) {
			out.set(entry.order, entry.stars ?? 0);
		}
		return out;
	}, [map]);
	const world = map?.worlds[0]?.world ?? null;
	const worldQuery = useWordGameWorld(world);
	const chapters = worldQuery.data?.chapters ?? [];
	const [view, setView] = useState<"map" | "list">("map");
	const [selected, setSelected] = useState<number | null>(null);

	const total = map?.total ?? 0;
	const nextOrder = useMemo(() => {
		if (!map) return null;
		for (let order = 1; order <= map.total; order += 1) {
			if (!passedStars.has(order)) return order;
		}
		return null;
	}, [map, passedStars]);
	const activeOrder = selected ?? nextOrder ?? chapters[0]?.order ?? null;
	const activeCard = chapters.find((card) => card.order === activeOrder);
	const stars =
		activeOrder !== null ? (passedStars.get(activeOrder) ?? null) : null;
	const earnedStars = Array.from(passedStars.values()).reduce(
		(sum, n) => sum + n,
		0,
	);
	const passedCount = passedStars.size;
	const unlocked =
		activeOrder !== null &&
		(nextOrder === null ||
			activeOrder <= nextOrder ||
			passedStars.has(activeOrder));

	const hero = {
		icon: <MoMascot variant="talk" size={56} />,
		title: m["wordgame.hub.title"](),
		description: m["wordgame.hub.description"](),
	};

	if (mapQuery.isError) {
		return (
			<PageLayout hero={hero}>
				<QueryErrorCard
					onRetry={() => void mapQuery.refetch()}
					pending={mapQuery.isFetching}
				/>
			</PageLayout>
		);
	}

	return (
		<PageLayout hero={hero}>
			<CardShell
				pending={mapQuery.isPending}
				skeleton={<div className="h-10 w-full" />}
				className="p-4"
			>
				<div className="flex flex-wrap items-center gap-3">
					<span className="text-sm font-semibold text-muted-foreground">
						★ {earnedStars} ·{" "}
						{m["wordgame.hub.passedOf"]({ passed: passedCount, total })}
					</span>
					<span className="flex-1" />
					{nextOrder !== null ? (
						<Button asChild className="btn btn-primary">
							<Link
								to={APP_ROUTES.WORD_GAME.CHAPTER}
								params={{ order: String(nextOrder) }}
							>
								<Play className="size-4" aria-hidden="true" />
								{m["wordgame.hub.continue"]({ order: nextOrder })}
							</Link>
						</Button>
					) : (
						<Button disabled className="btn btn-primary">
							{m["wordgame.hub.allDone"]()}
						</Button>
					)}
					<ToggleGroup
						type="single"
						value={view}
						variant="outline"
						size="sm"
						aria-label={m["wordgame.hub.viewLabel"]()}
						onValueChange={(value) => value && setView(value as "map" | "list")}
					>
						<ToggleGroupItem
							value="map"
							aria-label={m["wordgame.hub.viewMap"]()}
						>
							▦
						</ToggleGroupItem>
						<ToggleGroupItem
							value="list"
							aria-label={m["wordgame.hub.viewList"]()}
						>
							☰
						</ToggleGroupItem>
					</ToggleGroup>
				</div>
			</CardShell>
			<div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_310px]">
				<section className="surface-card min-w-0 p-5">
					<h2 className="mb-2 text-sm font-bold">
						{m["wordgame.hub.worldLabel"]({ world: world ?? 1 })}
					</h2>
					{worldQuery.isError ? (
						<QueryErrorCard
							onRetry={() => void worldQuery.refetch()}
							pending={worldQuery.isFetching}
						/>
					) : worldQuery.isPending ? (
						<div className="space-y-4">
							<div className="h-12 w-full rounded-full bg-muted" />
							<div className="h-12 w-full rounded-full bg-muted" />
							<div className="h-12 w-full rounded-full bg-muted" />
						</div>
					) : view === "map" ? (
						<WorldMap
							chapters={chapters}
							passedStars={passedStars}
							nextOrder={nextOrder}
							selectedOrder={activeOrder}
							onSelect={setSelected}
						/>
					) : (
						<ol className="divide-y divide-border">
							{chapters.map((card) => {
								const starsForCard = passedStars.get(card.order);
								const passed = starsForCard !== undefined;
								const locked = !passed && card.order !== nextOrder;
								return (
									<li key={card.order}>
										<button
											type="button"
											disabled={locked}
											onClick={() => setSelected(card.order)}
											className="flex w-full items-center gap-3 py-2 text-left disabled:opacity-50"
										>
											<span className="w-8 text-sm font-bold text-muted-foreground tabular-nums">
												{card.order}
											</span>
											<span className="flex-1 text-sm font-semibold">
												{card.text}
											</span>
											{passed ? (
												<StarLine stars={starsForCard} />
											) : locked ? (
												<span className="text-xs text-muted-foreground">
													{m["wordgame.hub.lockedShort"]()}
												</span>
											) : (
												<span className="text-xs font-bold text-primary">
													{m["wordgame.hub.currentShort"]()}
												</span>
											)}
										</button>
									</li>
								);
							})}
						</ol>
					)}
				</section>
				<ChapterPreview
					order={activeOrder}
					card={activeCard}
					stars={stars}
					unlocked={unlocked}
				/>
			</div>
		</PageLayout>
	);
}
