import { useAuth } from "@clerk/tanstack-react-start";
import type { ContentType } from "@engflex/contracts";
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
import { m } from "#/paraglide/messages";
import { CommentForm } from "./comment-form";
import { CommentItem } from "./comment-item";

/**
 * A content item's discussion thread. Content-type agnostic on purpose:
 * exam pages mount it today, and lessons/videos/stories can mount the same
 * component with a different contentType and no other change.
 */
export function CommentSection({
	contentType,
	contentId,
}: {
	contentType: ContentType;
	contentId: string;
}) {
	const { isSignedIn, userId } = useAuth();
	const {
		data,
		isPending,
		isError,
		hasNextPage,
		isFetchingNextPage,
		fetchNextPage,
	} = useComments(contentType, contentId);

	const create = useCreateComment(contentType, contentId);
	const update = useUpdateComment(contentType, contentId);
	const remove = useDeleteComment(contentType, contentId);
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
