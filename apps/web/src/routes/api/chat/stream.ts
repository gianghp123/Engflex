import { auth } from "@clerk/tanstack-react-start/server";
import { createFileRoute } from "@tanstack/react-router";
import { getRequestHeaders } from "@tanstack/react-start/server";
import { API_INTERNAL_URL_FALLBACK, API_ROUTES } from "#/app/api-routes";
import { pickForwardedHeaders } from "#/lib/api/forward-headers.server";

const INTERNAL_API_URL =
	process.env.API_INTERNAL_URL ?? API_INTERNAL_URL_FALLBACK;

/**
 * Same-origin bridge to the API's SSE chat stream.
 *
 * It exists because neither of the app's normal paths can carry this: the
 * browser never holds an API token (everything rides `/_serverFn/*` RPCs,
 * see lib/api/api.server.ts), and `EventSource` cannot set an
 * Authorization header even if it did. So the token is minted here, server
 * side, exactly as fetchApiServer and forwardVoiceSignal do.
 *
 * The body is piped through untouched rather than read — the same
 * passthrough the media route uses. Awaiting it would buffer a stream that
 * never ends.
 */
export const Route = createFileRoute("/api/chat/stream")({
	server: {
		handlers: {
			GET: async ({ request }) => {
				const { getToken } = await auth();
				const token = await getToken();
				if (!token) {
					return Response.json({ message: "unauthorized" }, { status: 401 });
				}

				const headers = new Headers(pickForwardedHeaders(getRequestHeaders()));
				headers.set("Authorization", `Bearer ${token}`);
				headers.set("Accept", "text/event-stream");

				let upstream: Response;
				try {
					upstream = await fetch(
						`${INTERNAL_API_URL}${API_ROUTES.CHAT.STREAM}`,
						{
							headers,
							// Ties the upstream connection to this one, so closing
							// the tab releases the API-side subscriber instead of
							// leaving it fanning messages into a dead socket.
							signal: request.signal,
						},
					);
				} catch {
					return Response.json(
						{ message: "chat unavailable" },
						{ status: 503 },
					);
				}

				if (!upstream.ok || !upstream.body) {
					return Response.json(
						{ message: "chat unavailable" },
						{ status: upstream.status === 401 ? 401 : 503 },
					);
				}

				return new Response(upstream.body, {
					status: 200,
					headers: {
						"content-type": "text/event-stream",
						"cache-control": "no-cache, no-transform",
						connection: "keep-alive",
						"x-accel-buffering": "no",
					},
				});
			},
		},
	},
});
