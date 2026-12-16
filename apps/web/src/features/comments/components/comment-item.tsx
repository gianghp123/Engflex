import { MaxExamCommentReplies } from "@engflex/contracts";
import type { Comment } from "@engflex/contracts";
import { useState } from "react";
import {
	AlertDialog,
	AlertDialogAction,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
} from "#/components/ui/alert-dialog";
import { Avatar, AvatarFallback, AvatarImage } from "#/components/ui/avatar";
import { Button } from "#/components/ui/button";
import { m } from "#/paraglide/messages";
import { CommentForm } from "./comment-form";

function initials(name: string): string {
	const parts = name.trim().split(/\s+/).slice(0, 2);
	return parts.map((part) => part[0]?.toUpperCase() ?? "").join("") || "?";
}

function formatWhen(iso: string): string {
	return new Date(iso).toLocaleDateString();
}

/**
 * One comment plus, for a root, its replies. Replies never render their own
 * reply button — threading is capped at one level server-side, so offering
 * the control would just surface a 400. capReplies additionally hides the
 * button once a root on a TOEIC/IELTS exam thread already has
 * MaxExamCommentReplies — the server would reject a 5th with a 422.
 */
export function CommentItem({
	comment,
	currentUserId,
	isReply = false,
	capReplies = false,
	isMutating,
	onReply,
	onEdit,
	onDelete,
}: {
	comment: Comment;
	currentUserId: string | null | undefined;
	isReply?: boolean;
	capReplies?: boolean;
	isMutating: boolean;
	onReply: (parentId: string, body: string) => void;
	onEdit: (id: string, body: string) => void;
	onDelete: (id: string) => void;
}) {
	const [editing, setEditing] = useState(false);
	const [replying, setReplying] = useState(false);
	const replyLimitReached =
		capReplies && (comment.replies?.length ?? 0) >= MaxExamCommentReplies;
	const [confirmDelete, setConfirmDelete] = useState(false);

	const isAuthor = Boolean(currentUserId) && currentUserId === comment.userId;
	const name = comment.author?.name ?? m["comments.anonymous"]();
	const edited = comment.updatedAt !== comment.createdAt;

	return (
		<div className="flex gap-3">
			<Avatar className="size-8 shrink-0">
				{comment.author?.avatarUrl ? (
					<AvatarImage src={comment.author.avatarUrl} alt={name} />
				) : null}
				<AvatarFallback className="text-xs">{initials(name)}</AvatarFallback>
			</Avatar>

			<div className="flex min-w-0 flex-1 flex-col gap-1.5">
				<div className="flex flex-wrap items-baseline gap-2">
					<span className="text-sm font-semibold">{name}</span>
					<span className="text-xs text-muted-foreground">
						{formatWhen(comment.createdAt)}
						{edited ? ` · ${m["comments.edited"]()}` : ""}
					</span>
				</div>

				{editing ? (
					<CommentForm
						initialValue={comment.body}
						placeholder={m["comments.placeholder"]()}
						submitLabel={m["comments.save"]()}
						isPending={isMutating}
						autoFocus
						onCancel={() => setEditing(false)}
						onSubmit={(body) => {
							onEdit(comment.id, body);
							setEditing(false);
						}}
					/>
				) : (
					<p className="whitespace-pre-wrap break-words text-sm">
						{comment.body}
					</p>
				)}

				{editing ? null : (
					<div className="flex flex-wrap items-center gap-1">
						{isReply || !currentUserId || replyLimitReached ? null : (
							<Button
								type="button"
								variant="ghost"
								size="sm"
								className="h-7 px-2 text-xs"
								onClick={() => setReplying((open) => !open)}
							>
								{m["comments.reply"]()}
							</Button>
						)}
						{isAuthor ? (
							<>
								<Button
									type="button"
									variant="ghost"
									size="sm"
									className="h-7 px-2 text-xs"
									onClick={() => setEditing(true)}
								>
									{m["comments.edit"]()}
								</Button>
								<Button
									type="button"
									variant="ghost"
									size="sm"
									className="h-7 px-2 text-xs text-destructive"
									onClick={() => setConfirmDelete(true)}
								>
									{m["comments.delete"]()}
								</Button>
							</>
						) : null}
					</div>
				)}

				{replying ? (
					<CommentForm
						placeholder={m["comments.replyPlaceholder"]()}
						submitLabel={m["comments.submit"]()}
						isPending={isMutating}
						autoFocus
						onCancel={() => setReplying(false)}
						onSubmit={(body) => {
							onReply(comment.id, body);
							setReplying(false);
						}}
					/>
				) : null}

				{comment.replies?.length ? (
					<div className="mt-2 flex flex-col gap-4 border-l-2 border-border pl-4">
						{comment.replies.map((reply) => (
							<CommentItem
								key={reply.id}
								comment={reply}
								currentUserId={currentUserId}
								isReply
								isMutating={isMutating}
								onReply={onReply}
								onEdit={onEdit}
								onDelete={onDelete}
							/>
						))}
					</div>
				) : null}
			</div>

			<AlertDialog open={confirmDelete} onOpenChange={setConfirmDelete}>
				<AlertDialogContent>
					<AlertDialogHeader>
						<AlertDialogTitle>{m["comments.deleteTitle"]()}</AlertDialogTitle>
						<AlertDialogDescription>
							{m["comments.deleteBody"]()}
						</AlertDialogDescription>
					</AlertDialogHeader>
					<AlertDialogFooter>
						<AlertDialogCancel>{m["comments.cancel"]()}</AlertDialogCancel>
						<AlertDialogAction onClick={() => onDelete(comment.id)}>
							{m["comments.delete"]()}
						</AlertDialogAction>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>
		</div>
	);
}
