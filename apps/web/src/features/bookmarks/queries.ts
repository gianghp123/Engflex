import { useAuth } from "@clerk/tanstack-react-start";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { storyKeys } from "#/features/stories/queries";
import { vocabularyKeys } from "#/features/vocabulary/queries";
import { unsaveUserVocabulary } from "#/features/vocabulary/service";
import { ApiError } from "#/lib/api";
import {
	type BookmarkTarget,
	listBookmarks,
	listSavedLibrary,
	listStoryBookmarks,
	saveBookmark,
	savedLibraryKey,
	targetKey,
	unsaveBookmark,
	updateSavedNote,
} from "./service";

export const bookmarkKeys = {
	stories: (userId: string | null | undefined) =>
		["bookmarks", userId, "story"] as const,
};

export function useStoryBookmarks() {
	const { isLoaded, userId } = useAuth();
	return useQuery({
		queryKey: bookmarkKeys.stories(userId),
		queryFn: listStoryBookmarks,
		enabled: isLoaded && !!userId,
		retry: (count, error) =>
			!(error instanceof ApiError && [401, 403, 404].includes(error.status)) &&
			count < 3,
	});
}

export function useToggleStoryBookmark() {
	const client = useQueryClient();
	const { userId } = useAuth();
	return useMutation({
		mutationFn: async ({ id, saved }: { id: string; saved: boolean }) => {
			if (saved) await unsaveBookmark({ storyId: id });
			else return await saveBookmark({ storyId: id });
		},
		onSuccess: (bookmark, { id, saved }) => {
			client.setQueryData<Awaited<ReturnType<typeof listStoryBookmarks>>>(
				bookmarkKeys.stories(userId),
				(cached) => {
					if (!cached) return cached;
					const remaining = cached.filter((item) => item.storyId !== id);
					return saved || !bookmark ? remaining : [bookmark, ...remaining];
				},
			);
			return Promise.all([
				client.invalidateQueries({
					queryKey: bookmarkKeys.stories(userId),
				}),
				client.invalidateQueries({ queryKey: storyKeys.batch() }),
			]);
		},
	});
}

export function useContentBookmarks(target: BookmarkTarget) {
	const { isLoaded, userId } = useAuth();
	return useQuery({
		queryKey: ["bookmarks", userId, targetKey(target)],
		queryFn: () => listBookmarks(target),
		enabled: isLoaded && !!userId,
		retry: (count, error) =>
			!(error instanceof ApiError && [401, 403, 404].includes(error.status)) &&
			count < 3,
	});
}

export function useSavedLibrary(kind: string, q: string, page: number) {
	const { isLoaded, userId } = useAuth();
	return useQuery({
		queryKey: [...savedLibraryKey, userId, kind, q, page],
		queryFn: () => listSavedLibrary({ kind, q, page }),
		enabled: isLoaded && !!userId,
		retry: (count, error) =>
			!(error instanceof ApiError && [401, 403, 404].includes(error.status)) &&
			count < 3,
	});
}

export function useSaveContentBookmark() {
	const client = useQueryClient();
	return useMutation({
		mutationFn: saveBookmark,
		onSuccess: async () => {
			await Promise.all([
				client.invalidateQueries({ queryKey: ["bookmarks"] }),
				client.invalidateQueries({ queryKey: savedLibraryKey }),
				client.invalidateQueries({ queryKey: storyKeys.batch() }),
			]);
		},
	});
}

export function useRemoveSavedItem() {
	const client = useQueryClient();
	return useMutation({
		mutationFn: (target: BookmarkTarget | { vocabId: string }) =>
			"vocabId" in target
				? unsaveUserVocabulary(target.vocabId)
				: unsaveBookmark(target),
		onSuccess: async (_data, target) => {
			await Promise.all([
				client.invalidateQueries({
					queryKey:
						"vocabId" in target ? vocabularyKeys.userVocabulary : ["bookmarks"],
				}),
				client.invalidateQueries({ queryKey: savedLibraryKey }),
				client.invalidateQueries({ queryKey: storyKeys.batch() }),
			]);
		},
	});
}

export function useUpdateSavedNote() {
	const client = useQueryClient();
	return useMutation({
		mutationFn: ({
			target,
			note,
		}: {
			target: BookmarkTarget | { vocabId: string };
			note: string;
		}) => updateSavedNote(target, { note }),
		onSuccess: async (_data, { target }) => {
			await Promise.all([
				client.invalidateQueries({ queryKey: savedLibraryKey }),
				"vocabId" in target
					? client.invalidateQueries({
							queryKey: vocabularyKeys.userVocabulary,
						})
					: undefined,
			]);
		},
	});
}
