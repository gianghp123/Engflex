import type { StoryItem } from "@engflex/contracts";
import { useNavigate } from "@tanstack/react-router";
import { APP_ROUTES } from "#/app/app-route";
import { useStoryShelfEngine } from "#/features/stories/hooks/use-story-shelf-engine";
import { m } from "#/paraglide/messages";
import { ShelfCaption } from "./shelf-caption";
import { ShelfStage } from "./shelf-stage";

export function StoryShelfView({
	items,
	hasNextPage = false,
	isFetchingNextPage = false,
	fetchNextPage,
	pageError = false,
}: {
	items: StoryItem[];
	hasNextPage?: boolean;
	isFetchingNextPage?: boolean;
	fetchNextPage?: () => unknown;
	pageError?: boolean;
}) {
	const navigate = useNavigate();

	const engine = useStoryShelfEngine({
		count: items.length,
		paused: false,
		onOpen: (index) => {
			const story = items[index];
			if (story) {
				void navigate({
					to: APP_ROUTES.STORIES.DETAIL,
					params: { slug: story.slug },
				});
			}
		},
		onNearEnd: () => {
			if (hasNextPage && !isFetchingNextPage && !pageError)
				void fetchNextPage?.();
		},
	});

	return (
		<div className="relative isolate overflow-hidden bg-transparent pb-4 max-sm:pt-0 [container-type:inline-size]">
			<section
				ref={engine.rootRef}
				className="relative h-[calc(var(--book-height)+40px)] touch-pan-y select-none [--book-height:min(37cqw,360px)] @max-[639px]:[--book-height:min(65cqw,360px)] [--cover-width:225px] [--spine-width:50.7px]"
				aria-label={m["stories.view.shelf3d"]()}
			>
				<ShelfStage
					items={items}
					active={engine.active}
					onSelect={engine.select}
				/>
			</section>
			<ShelfCaption story={items[engine.active]} />
		</div>
	);
}

export function StoryShelfSkeleton() {
	return (
		<div
			className="relative isolate overflow-hidden bg-transparent pb-4 animate-pulse max-sm:pt-0 [container-type:inline-size]"
			aria-hidden="true"
		>
			<div className="relative h-[calc(var(--book-height)+40px)] [--book-height:min(37cqw,360px)] @max-[639px]:[--book-height:min(65cqw,360px)]" />
			<div className="relative h-[140px] px-6 py-2" />
		</div>
	);
}
