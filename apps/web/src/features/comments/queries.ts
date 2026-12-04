import {
	useInfiniteQuery,
	useMutation,
	useQueryClient,
} from "@tanstack/react-query";
import type { CommentTarget } from "./service";
import {
	createComment,
	deleteComment,
	listComments,
	targetKey,
	updateComment,
} from "./service";

export const commentKeys = {
	all: ["comments"] as const,
	thread: (target: CommentTarget) =>
		[...commentKeys.all, targetKey(target)] as const,
};

/** Infinite rather than paged: a thread reads as one growing list, and the
 *  "show more" affordance has to append. Invalidating the key refetches
 *  every loaded page, which is what keeps an edit on page 1 consistent
 *  after the reader has paged down. */
export function useComments(target: CommentTarget) {
	return useInfiniteQuery({
		queryKey: commentKeys.thread(target),
		queryFn: ({ pageParam }) => listComments(target, pageParam),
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
	target: CommentTarget,
	mutationFn: (args: TArgs) => Promise<TResult>,
) {
	const client = useQueryClient();
	return useMutation({
		mutationFn,
		onSuccess: () =>
			client.invalidateQueries({
				queryKey: commentKeys.thread(target),
			}),
	});
}

export function useCreateComment(target: CommentTarget) {
	return useThreadMutation(
		target,
		({ body, parentId }: { body: string; parentId?: string }) =>
			createComment({ ...target, parentId, body }),
	);
}

export function useUpdateComment(target: CommentTarget) {
	return useThreadMutation(
		target,
		({ id, body }: { id: string; body: string }) => updateComment(id, { body }),
	);
}

export function useDeleteComment(target: CommentTarget) {
	return useThreadMutation(target, (id: string) => deleteComment(id));
}
