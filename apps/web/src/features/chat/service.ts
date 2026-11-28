import type { ChatMessage, SendChatMessage } from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { APP_ROUTES } from "#/app/app-route";
import { api } from "#/lib/api";

/** Same-origin proxy route, not an API path — see routes/api/chat/stream.ts
 *  for why the stream cannot go through the serverFn client. */
export const CHAT_STREAM_URL = APP_ROUTES.CHAT.STREAM;

/** Newest first. `before` pages backwards with the oldest loaded
 *  message's createdAt as the cursor. */
export function listChatHistory(before?: string, limit = 50) {
	return api<ChatMessage[]>(API_ROUTES.CHAT.MESSAGES, undefined, {
		query: before ? { before, limit } : { limit },
	});
}

export function sendChatMessage(payload: SendChatMessage) {
	return api<ChatMessage>(API_ROUTES.CHAT.SEND, {
		method: "POST",
		body: JSON.stringify(payload),
	});
}
