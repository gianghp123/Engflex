import { useAuth } from "@clerk/tanstack-react-start";
import type { ChatMessage } from "@engflex/contracts";
import { cn } from "cn";
import { Loader2, Send, X } from "lucide-react";
import { type UIEvent, useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import { Avatar, AvatarFallback, AvatarImage } from "#/components/ui/avatar";
import { Button } from "#/components/ui/button";
import { Card, CardContent } from "#/components/ui/card";
import { Input } from "#/components/ui/input";
import { Skeleton } from "#/components/ui/skeleton";
import {
	mergeChatMessages,
	useChatHistory,
	useSendChatMessage,
} from "#/features/chat/queries";
import {
	type ChatConnection,
	useChatStream,
} from "#/features/chat/use-chat-stream";
import { m } from "#/paraglide/messages";

function initials(name: string): string {
	const parts = name.trim().split(/\s+/).slice(0, 2);
	return parts.map((part) => part[0]?.toUpperCase() ?? "").join("") || "?";
}

function formatTime(iso: string): string {
	return new Date(iso).toLocaleTimeString([], {
		hour: "2-digit",
		minute: "2-digit",
	});
}

function StatusDot({ status }: { status: ChatConnection }) {
	return (
		<span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
			<span
				className={cn(
					"size-2 rounded-full",
					status === "open"
						? "bg-emerald-500"
						: status === "connecting"
							? "bg-amber-500"
							: "bg-muted-foreground",
				)}
			/>
			{status === "open"
				? m["chat.status.open"]()
				: status === "connecting"
					? m["chat.status.connecting"]()
					: m["chat.status.closed"]()}
		</span>
	);
}

function MessageRow({
	message,
	isMine,
}: {
	message: ChatMessage;
	isMine: boolean;
}) {
	const name = message.author?.name ?? m["chat.anonymous"]();
	return (
		<div className={cn("flex gap-2.5", isMine && "flex-row-reverse")}>
			<Avatar className="size-8 shrink-0">
				{message.author?.avatarUrl ? (
					<AvatarImage src={message.author.avatarUrl} alt={name} />
				) : null}
				<AvatarFallback className="text-xs">{initials(name)}</AvatarFallback>
			</Avatar>
			<div
				className={cn("flex max-w-[75%] flex-col gap-1", isMine && "items-end")}
			>
				<div className="flex min-w-0 items-baseline gap-2">
					<span className="min-w-0 truncate text-xs font-semibold">{name}</span>
					<span className="shrink-0 text-[11px] text-muted-foreground">
						{formatTime(message.createdAt)}
					</span>
				</div>
				<p
					className={cn(
						"whitespace-pre-wrap break-words rounded-2xl px-3 py-2 text-sm",
						isMine
							? "bg-primary text-primary-foreground"
							: "bg-muted text-foreground",
					)}
				>
					{message.body}
				</p>
			</div>
		</div>
	);
}

export function ChatRoom({ onClose }: { onClose?: () => void }) {
	const { isSignedIn, userId } = useAuth();
	const {
		data: history,
		isPending,
		isError,
		fetchNextPage,
		hasNextPage,
		isFetchingNextPage,
	} = useChatHistory();
	const { live, status } = useChatStream(Boolean(isSignedIn));
	const send = useSendChatMessage();
	const [draft, setDraft] = useState("");

	const messages = mergeChatMessages(history?.pages.flat(), live);
	const scrollRef = useRef<HTMLDivElement | null>(null);
	const bottomRef = useRef<HTMLDivElement | null>(null);
	const prevScrollHeightRef = useRef<number | null>(null);
	const lastId = messages.at(-1)?.id;

	// Keyed on the newest id rather than the array: the merge rebuilds the
	// array every render, so depending on it would scroll on every keystroke.
	// Loading older pages prepends messages without changing the newest id,
	// so it does not yank the view back to the bottom.
	// biome-ignore lint/correctness/useExhaustiveDependencies: see above
	useEffect(() => {
		bottomRef.current?.scrollIntoView({ block: "end" });
	}, [lastId]);

	// Restores scroll position after older messages are prepended, so the
	// viewport stays on the message the user was looking at instead of
	// jumping as the content above it grows.
	// biome-ignore lint/correctness/useExhaustiveDependencies: see above
	useEffect(() => {
		const el = scrollRef.current;
		if (!el || prevScrollHeightRef.current == null) return;
		el.scrollTop += el.scrollHeight - prevScrollHeightRef.current;
		prevScrollHeightRef.current = null;
	}, [history?.pages.length]);

	function handleScroll(event: UIEvent<HTMLDivElement>) {
		const el = event.currentTarget;
		if (el.scrollTop > 80 || isFetchingNextPage || !hasNextPage) return;
		prevScrollHeightRef.current = el.scrollHeight;
		fetchNextPage();
	}

	function submit() {
		const body = draft.trim();
		if (!body || send.isPending) return;
		setDraft("");
		send.mutate(body, {
			onError: () => {
				// Put the text back so a failed send is not lost.
				setDraft(body);
				toast.error(m["chat.sendError"]());
			},
		});
	}

	return (
		<Card className="flex h-full w-full flex-col overflow-hidden rounded-2xl shadow-2xl">
			<div className="flex items-center justify-between border-b px-4 py-2">
				<span className="text-sm font-semibold">{m["chat.title"]()}</span>
				<div className="flex items-center gap-2">
					<StatusDot status={status} />
					{onClose ? (
						<Button
							type="button"
							variant="ghost"
							size="icon-xs"
							aria-label={m["common.a11y.close"]()}
							onClick={onClose}
						>
							<X className="size-4" />
						</Button>
					) : null}
				</div>
			</div>

			<CardContent
				ref={scrollRef}
				onScroll={handleScroll}
				className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto py-4"
			>
				{isPending ? (
					<>
						<Skeleton className="h-12 w-2/3" />
						<Skeleton className="h-12 w-1/2 self-end" />
					</>
				) : null}
				{isFetchingNextPage ? (
					<Loader2 className="size-4 shrink-0 animate-spin self-center text-muted-foreground" />
				) : null}
				{isError ? (
					<p className="text-sm text-destructive">{m["chat.error"]()}</p>
				) : null}
				{!isPending && !isError && messages.length === 0 ? (
					<p className="text-sm text-muted-foreground">{m["chat.empty"]()}</p>
				) : null}
				{messages.map((message) => (
					<MessageRow
						key={message.id}
						message={message}
						isMine={message.userId === userId}
					/>
				))}
				<div ref={bottomRef} />
			</CardContent>

			<form
				className="flex items-center gap-2 border-t p-3"
				onSubmit={(event) => {
					event.preventDefault();
					submit();
				}}
			>
				<Input
					value={draft}
					placeholder={m["chat.placeholder"]()}
					maxLength={2000}
					disabled={!isSignedIn}
					onChange={(event) => setDraft(event.target.value)}
				/>
				<Button
					type="submit"
					size="icon"
					disabled={!isSignedIn || draft.trim().length === 0 || send.isPending}
					aria-label={m["chat.send"]()}
				>
					{send.isPending ? (
						<Loader2 className="size-4 animate-spin" />
					) : (
						<Send className="size-4" />
					)}
				</Button>
			</form>
		</Card>
	);
}
