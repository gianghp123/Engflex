import type { ChatMessage } from "@engflex/contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { listChatHistory, sendChatMessage } from "./service";

export const chatKeys = {
	all: ["chat"] as const,
	history: () => [...chatKeys.all, "history"] as const,
};

/** The newest page only. Everything after it arrives over SSE, so this is
 *  deliberately not an infinite query — it seeds the view once and the
 *  stream takes over. */
export function useChatHistory() {
	return useQuery({
		queryKey: chatKeys.history(),
		queryFn: () => listChatHistory(),
		// The stream is the source of truth once connected; refetching on
		// every window focus would fight it.
		refetchOnWindowFocus: false,
	});
}

/** No optimistic insert and no cache write on success: the sender is
 *  subscribed to the same stream, so the server's own broadcast delivers
 *  the message. Adding it here too would show it twice. */
export function useSendChatMessage() {
	return useMutation({
		mutationFn: (body: string) => sendChatMessage({ body }),
	});
}

/** Merges the seeded history with everything the stream delivered,
 *  oldest first and deduped — the backlog an SSE connection replays
 *  overlaps whatever history was already fetched. */
export function mergeChatMessages(
	history: ChatMessage[] | undefined,
	live: ChatMessage[],
): ChatMessage[] {
	const byId = new Map<string, ChatMessage>();
	for (const message of history ?? []) byId.set(message.id, message);
	for (const message of live) byId.set(message.id, message);
	return [...byId.values()].sort((a, b) =>
		a.createdAt.localeCompare(b.createdAt),
	);
}

export function useInvalidateChatHistory() {
	const client = useQueryClient();
	return () => client.invalidateQueries({ queryKey: chatKeys.history() });
}
