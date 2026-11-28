import type { ChatMessage } from "@engflex/contracts";
import { useEffect, useRef, useState } from "react";
import { CHAT_STREAM_URL } from "./service";

export type ChatConnection = "connecting" | "open" | "closed";

/**
 * Subscribes to the room over SSE.
 *
 * Reconnection is left to EventSource, which retries on its own using the
 * `retry:` interval the server sends. The two server-sent control events
 * are handled explicitly: `overflow` means this client fell too far behind
 * and the server dropped it, `bye` means the server is shutting down. Both
 * want the same response — drop what we have and let the socket reopen
 * into a fresh backlog — because in either case our view of the room now
 * has a hole in it.
 */
export function useChatStream(enabled: boolean) {
	const [live, setLive] = useState<ChatMessage[]>([]);
	const [status, setStatus] = useState<ChatConnection>("closed");
	// Read inside the handler without making it a dependency, so the
	// effect does not tear the socket down on every message.
	const seen = useRef<Set<string>>(new Set());

	useEffect(() => {
		if (!enabled) {
			setStatus("closed");
			return;
		}
		setStatus("connecting");
		const source = new EventSource(CHAT_STREAM_URL);

		const onMessage = (event: MessageEvent<string>) => {
			let parsed: ChatMessage;
			try {
				parsed = JSON.parse(event.data) as ChatMessage;
			} catch {
				return;
			}
			// The replayed backlog overlaps whatever history was already
			// fetched, and a reconnect replays it again, so dedupe by id.
			if (seen.current.has(parsed.id)) return;
			seen.current.add(parsed.id);
			setLive((current) => [...current, parsed]);
		};

		const onReset = () => {
			// Our copy of the room is now incomplete; clear it so the
			// backlog that arrives on the next connection is authoritative.
			seen.current.clear();
			setLive([]);
		};

		source.addEventListener("open", () => setStatus("open"));
		source.addEventListener("message", onMessage);
		source.addEventListener("overflow", onReset);
		source.addEventListener("bye", onReset);
		source.addEventListener("error", () => setStatus("connecting"));

		return () => {
			source.close();
			setStatus("closed");
		};
	}, [enabled]);

	return { live, status };
}
