import type { Comment, CreateComment, UpdateComment } from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { api, apiPaginated } from "#/lib/api";

/** Exactly one target identifies the thread: a thread hangs off a single
 *  lesson, video exercise, story, or exam test. */
export type CommentTarget =
	| { lessonId: string }
	| { videoExerciseId: string }
	| { storyId: string }
	| { examTestId: string };

/** Stable query-key fragment for a target: one string per target kind, so
 *  two threads on different items never share a cache entry. */
export function targetKey(target: CommentTarget): string {
	if ("lessonId" in target) return `lesson:${target.lessonId}`;
	if ("videoExerciseId" in target) return `video:${target.videoExerciseId}`;
	if ("storyId" in target) return `story:${target.storyId}`;
	return `exam:${target.examTestId}`;
}

/** Reading a thread is public, so this is the one call that skips token
 *  minting — a signed-out visitor still sees the discussion. */
export function listComments(target: CommentTarget, page: number) {
	return apiPaginated<Comment[]>(API_ROUTES.COMMENTS.LIST, undefined, {
		query: { ...target, page },
		withCredentials: false,
	});
}

export function createComment(payload: CreateComment) {
	return api<Comment>(API_ROUTES.COMMENTS.CREATE, {
		method: "POST",
		body: JSON.stringify(payload),
	});
}

export function updateComment(id: string, payload: UpdateComment) {
	return api<Comment>(API_ROUTES.COMMENTS.UPDATE(id), {
		method: "PATCH",
		body: JSON.stringify(payload),
	});
}

export function deleteComment(id: string) {
	return api<void>(API_ROUTES.COMMENTS.DELETE(id), { method: "DELETE" });
}
