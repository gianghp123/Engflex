import type {
	Comment,
	ContentType,
	CreateComment,
	UpdateComment,
} from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { api, apiPaginated } from "#/lib/api";

/** Reading a thread is public, so this is the one call that skips token
 *  minting — a signed-out visitor still sees the discussion. */
export function listComments(
	contentType: ContentType,
	contentId: string,
	page: number,
) {
	return apiPaginated<Comment[]>(API_ROUTES.COMMENTS.LIST, undefined, {
		query: { contentType, contentId, page },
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
