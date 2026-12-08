import type { StoryItem } from "@engflex/contracts";
import { useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import { CardShell } from "#/components/common/card-shell";
import { EmptyList } from "#/components/common/empty-list";
import { SubmitButton } from "#/components/common/submit-button";
import {
	useStoryBookmarks,
	useToggleStoryBookmark,
} from "#/features/bookmarks/queries";
import { useStoriesByIds } from "#/features/stories/queries";
import {
	STORIES_PAGE_SIZE,
	type StoriesSearch,
	type StoryViewMode,
} from "#/features/stories/types";
import { m } from "#/paraglide/messages";
import { StoryShelfSkeleton, StoryShelfView } from "./3d/story-shelf-view";
import { StoryCard, StoryCardSkeleton } from "./story-card";

const SAVED_SKELETON_KEYS = Array.from(
	{ length: STORIES_PAGE_SIZE },
	(_, i) => `saved-story-skeleton-${i + 1}`,
);

export function SavedStories({
	filters,
	viewMode,
	onReset,
}: {
	filters: StoriesSearch;
	viewMode: StoryViewMode;
	onReset: () => void;
}) {
	const bookmarks = useStoryBookmarks();
	const toggle = useToggleStoryBookmark();
	const [visibleCount, setVisibleCount] = useState(STORIES_PAGE_SIZE);
	const sentinelRef = useRef<HTMLDivElement | null>(null);

	const savedIds = (bookmarks.data ?? [])
		.map((b) => b.storyId)
		.filter((id): id is string => Boolean(id));
	const hasSaved = savedIds.length > 0;
	const batch = useStoriesByIds(savedIds);

	const byId = new Map<string, StoryItem>(
		(batch.data ?? []).map((story) => [story.id, story]),
	);
	const items = savedIds
		.flatMap((id) => {
			const story = byId.get(id);
			return story ? [story] : [];
		})
		.filter(
			(story) =>
				(!filters.cefr ||
					filters.cefr === "all" ||
					story.cefrLevel === filters.cefr) &&
				(!filters.topic || story.topic === filters.topic) &&
				(!filters.search ||
					`${story.title} ${story.titleVietnamese ?? ""}`
						.toLowerCase()
						.includes(filters.search.toLowerCase())),
		);

	const hasMore = visibleCount < items.length;

	useEffect(() => {
		const node = sentinelRef.current;
		if (!node || viewMode !== "grid" || !hasMore) return;
		const observer = new IntersectionObserver(
			(entries) => {
				if (entries[0]?.isIntersecting) {
					setVisibleCount((prev) =>
						Math.min(items.length, prev + STORIES_PAGE_SIZE),
					);
				}
			},
			{ rootMargin: "200px" },
		);
		observer.observe(node);
		return () => observer.disconnect();
	}, [hasMore, items.length, viewMode]);

	if (bookmarks.isError)
		return (
			<CardShell className="p-4">
				<p role="alert">{m["stories.bookmarks.error"]()}</p>
				<SubmitButton
					pending={bookmarks.isFetching}
					onClick={() => void bookmarks.refetch()}
				>
					{m["stories.bookmarks.retry"]()}
				</SubmitButton>
			</CardShell>
		);
	if (bookmarks.isPending || (hasSaved && batch.isPending))
		return viewMode === "3d" ? (
			<StoryShelfSkeleton />
		) : (
			<div className="grid grid-cols-1 gap-4 min-[400px]:grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6">
				{SAVED_SKELETON_KEYS.map((key) => (
					<StoryCardSkeleton key={key} />
				))}
			</div>
		);
	if (hasSaved && batch.isError)
		return (
			<CardShell className="p-4">
				<p role="alert">{m["stories.bookmarks.error"]()}</p>
				<SubmitButton
					pending={batch.isFetching}
					onClick={() => void batch.refetch()}
				>
					{m["stories.bookmarks.retry"]()}
				</SubmitButton>
			</CardShell>
		);
	const missing = hasSaved ? savedIds.filter((id) => !byId.has(id)) : [];

	const visibleItems = items.slice(0, visibleCount);

	return (
		<div className="flex flex-col gap-4">
			{missing.map((id) => (
				<CardShell
					key={id}
					className="flex items-center justify-between gap-3 p-4"
				>
					<p>{m["stories.bookmarks.unavailable"]()}</p>
					<SubmitButton
						pending={toggle.isPending}
						onClick={() =>
							toggle.mutate(
								{ id, saved: true },
								{ onError: () => toast.error(m["stories.bookmarks.error"]()) },
							)
						}
					>
						{m["stories.bookmarks.remove"]()}
					</SubmitButton>
				</CardShell>
			))}
			{items.length === 0 ? (
				<EmptyList title={m["stories.bookmarks.empty"]()} onReset={onReset} />
			) : viewMode === "3d" ? (
				<StoryShelfView items={items} />
			) : (
				<>
					<div className="grid grid-cols-1 gap-4 min-[400px]:grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6">
						{visibleItems.map((story) => (
							<StoryCard key={story.id} story={{ ...story, saved: true }} />
						))}
					</div>
					{hasMore ? (
						<div ref={sentinelRef} className="h-4 w-full" aria-hidden="true" />
					) : null}
				</>
			)}
		</div>
	);
}
