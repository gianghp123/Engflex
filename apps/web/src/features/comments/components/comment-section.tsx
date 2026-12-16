import { useAuth } from "@clerk/tanstack-react-start";
import { Loader2, MessageSquare } from "lucide-react";
import { toast } from "sonner";
import { Button } from "#/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "#/components/ui/card";
import { Skeleton } from "#/components/ui/skeleton";
import {
	useComments,
	useCreateComment,
	useDeleteComment,
	useUpdateComment,
} from "#/features/comments/queries";
import type { CommentTarget } from "#/features/comments/service";
import { m } from "#/paraglide/messages";
import { CommentForm } from "./comment-form";
import { CommentItem } from "./comment-item";

/**
 * A content item's discussion thread. Targeted on purpose: the caller names
 * the single item (lesson, video exercise, story, or exam test) the thread
 * hangs off, and exam pages mount it with `{ examTestId: test.id }`.
 */
export function CommentSection({ target }: { target: CommentTarget }) {
	const { isSignedIn, userId } = useAuth();
	const {
		data,
		isPending,
		isError,
		hasNextPage,
		isFetchingNextPage,
		fetchNextPage,
	} = useComments(target);

	const create = useCreateComment(target);
	const update = useUpdateComment(target);
	const remove = useDeleteComment(target);
	const isMutating = create.isPending || update.isPending || remove.isPending;

	const comments = data?.pages.flatMap((page) => page.data) ?? [];
	const total = data?.pages[0]?.pagination.total ?? 0;

	return (
		<Card>
			<CardHeader>
				<CardTitle className="flex items-center gap-2 text-lg">
					<MessageSquare className="size-5" />
					{m["comments.title"]()}
					{total > 0 ? (
						<span className="text-sm font-normal text-muted-foreground">
							{m["comments.count"]({ count: total })}
						</span>
					) : null}
				</CardTitle>
			</CardHeader>
			<CardContent className="flex flex-col gap-6">
				{isSignedIn ? (
					<CommentForm
						placeholder={m["comments.placeholder"]()}
						submitLabel={m["comments.submit"]()}
						isPending={create.isPending}
						onSubmit={(body) =>
							create.mutate(
								{ body },
								{ onError: () => toast.error(m["comments.createError"]()) },
							)
						}
					/>
				) : (
					<p className="text-sm text-muted-foreground">
						{m["comments.signedOut"]()}
					</p>
				)}

				{isPending ? (
					<div className="flex flex-col gap-4">
						<Skeleton className="h-16 w-full" />
						<Skeleton className="h-16 w-full" />
					</div>
				) : null}

				{isError ? (
					<p className="text-sm text-destructive">{m["comments.error"]()}</p>
				) : null}

				{!isPending && !isError && comments.length === 0 ? (
					<p className="text-sm text-muted-foreground">
						{m["comments.empty"]()}
					</p>
				) : null}

				{comments.length > 0 ? (
					<div className="flex flex-col gap-6">
						{comments.map((comment) => (
							<CommentItem
								key={comment.id}
								comment={comment}
								currentUserId={userId}
								capReplies={"examTestId" in target}
								isMutating={isMutating}
								onReply={(parentId, body) =>
									create.mutate(
										{ body, parentId },
										{ onError: () => toast.error(m["comments.createError"]()) },
									)
								}
								onEdit={(id, body) =>
									update.mutate(
										{ id, body },
										{ onError: () => toast.error(m["comments.updateError"]()) },
									)
								}
								onDelete={(id) =>
									remove.mutate(id, {
										onError: () => toast.error(m["comments.deleteError"]()),
									})
								}
							/>
						))}
					</div>
				) : null}

				{hasNextPage ? (
					<Button
						type="button"
						variant="outline"
						size="sm"
						className="self-center"
						disabled={isFetchingNextPage}
						onClick={() => void fetchNextPage()}
					>
						{isFetchingNextPage ? (
							<Loader2 className="size-4 animate-spin" />
						) : (
							m["comments.showMore"]()
						)}
					</Button>
				) : null}
			</CardContent>
		</Card>
	);
}
