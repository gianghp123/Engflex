import type { ContentType } from "@engflex/contracts";
import {
	useInfiniteQuery,
	useMutation,
	useQueryClient,
} from "@tanstack/react-query";
import {
	createComment,
	deleteComment,
	listComments,
	updateComment,
} from "./service";

export const commentKeys = {
	all: ["comments"] as const,
	thread: (contentType: ContentType, contentId: string) =>
		[...commentKeys.all, contentType, contentId] as const,
};

/** Infinite rather than paged: a thread reads as one growing list, and the
 *  "show more" affordance has to append. Invalidating the key refetches
 *  every loaded page, which is what keeps an edit on page 1 consistent
 *  after the reader has paged down. */
export function useComments(contentType: ContentType, contentId: string) {
	return useInfiniteQuery({
		queryKey: commentKeys.thread(contentType, contentId),
		queryFn: ({ pageParam }) => listComments(contentType, contentId, pageParam),
		initialPageParam: 1,
		getNextPageParam: (last) =>
			last.pagination.page < last.pagination.totalPages
				? last.pagination.page + 1
				: undefined,
	});
}

/** Every mutation invalidates the whole thread rather than patching a page:
 *  posting a reply changes a nested array, and editing can move nothing but
 *  still has to reconcile with a page the user may have paged past. */
function useThreadMutation<TArgs, TResult>(
	contentType: ContentType,
	contentId: string,
	mutationFn: (args: TArgs) => Promise<TResult>,
) {
	const client = useQueryClient();
	return useMutation({
		mutationFn,
		onSuccess: () =>
			client.invalidateQueries({
				queryKey: commentKeys.thread(contentType, contentId),
			}),
	});
}

export function useCreateComment(contentType: ContentType, contentId: string) {
	return useThreadMutation(
		contentType,
		contentId,
		({ body, parentId }: { body: string; parentId?: string }) =>
			createComment({ contentType, contentId, parentId, body }),
	);
}

export function useUpdateComment(contentType: ContentType, contentId: string) {
	return useThreadMutation(
		contentType,
		contentId,
		({ id, body }: { id: string; body: string }) => updateComment(id, { body }),
	);
}

export function useDeleteComment(contentType: ContentType, contentId: string) {
	return useThreadMutation(contentType, contentId, (id: string) =>
		deleteComment(id),
	);
}
