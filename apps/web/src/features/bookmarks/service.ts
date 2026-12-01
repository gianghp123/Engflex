import type {
	Bookmark,
	SaveBookmark,
	SavedLibrary,
	UpdateSavedNote,
} from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { ApiError, api, apiPaginated } from "#/lib/api";

export const savedLibraryKey = ["saved-library"] as const;

export type BookmarkTarget =
	| { lessonId: string }
	| { videoExerciseId: string }
	| { storyId: string };

export type BookmarkTargetFields = {
	lessonId?: string;
	videoExerciseId?: string;
	storyId?: string;
};

export function targetKey(target: BookmarkTargetFields) {
	if (target.lessonId) return `lesson:${target.lessonId}`;
	if (target.videoExerciseId) return `video:${target.videoExerciseId}`;
	return `story:${target.storyId ?? ""}`;
}

export function listBookmarks(target?: BookmarkTarget) {
	return api<Bookmark[]>(API_ROUTES.BOOKMARKS.LIST, undefined, {
		query: target,
	});
}

export function listStoryBookmarks() {
	return api<Bookmark[]>(API_ROUTES.BOOKMARKS.LIST, undefined, {
		query: { kind: "story" },
	});
}

export function saveBookmark(payload: SaveBookmark) {
	return api<Bookmark>(API_ROUTES.BOOKMARKS.CREATE, {
		method: "POST",
		body: JSON.stringify(payload),
	});
}

export async function unsaveBookmark(target: BookmarkTarget) {
	const route =
		"lessonId" in target
			? API_ROUTES.BOOKMARKS.LESSON
			: "videoExerciseId" in target
				? API_ROUTES.BOOKMARKS.VIDEO
				: API_ROUTES.BOOKMARKS.STORY;
	const id =
		"lessonId" in target
			? target.lessonId
			: "videoExerciseId" in target
				? target.videoExerciseId
				: target.storyId;
	try {
		await api<void>(route.DELETE(id), { method: "DELETE" });
	} catch (error) {
		if (!(error instanceof ApiError && error.status === 404)) throw error;
	}
}

export function listSavedLibrary(query: {
	kind: string;
	q: string;
	page: number;
}) {
	return apiPaginated<SavedLibrary>(API_ROUTES.BOOKMARKS.LIBRARY, undefined, {
		query,
	});
}

export function updateSavedNote(
	target: BookmarkTarget | { vocabId: string },
	payload: UpdateSavedNote,
) {
	if ("vocabId" in target) {
		return api<void>(API_ROUTES.USER_VOCABULARY.NOTE(target.vocabId), {
			method: "PATCH",
			body: JSON.stringify(payload),
		});
	}
	const route =
		"lessonId" in target
			? API_ROUTES.BOOKMARKS.LESSON
			: "videoExerciseId" in target
				? API_ROUTES.BOOKMARKS.VIDEO
				: API_ROUTES.BOOKMARKS.STORY;
	const id =
		"lessonId" in target
			? target.lessonId
			: "videoExerciseId" in target
				? target.videoExerciseId
				: target.storyId;
	return api<void>(route.NOTE(id), {
		method: "PATCH",
		body: JSON.stringify(payload),
	});
}
