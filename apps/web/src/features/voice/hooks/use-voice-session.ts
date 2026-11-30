import type { ConversationSession } from "@engflex/contracts";
import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { APP_ROUTES } from "#/app/app-route";
import { invalidateEntitlements } from "#/features/payments/entitlements";
import { useConversation, useEndConversation } from "#/features/voice/queries";
import { authToken } from "#/lib/auth-token";

/**
 * The room's session wiring: conversation query, end mutation, auth headers,
 * connection health, and the three ways out (disconnect-and-leave,
 * end-and-stay, voice-panel end). Navigation is injected as `onExit` so the
 * room stays testable; the page passes the router navigate.
 */
export function useVoiceSession(
	conversationId: string,
	onExit: () => void | Promise<void>,
) {
	const conversation = useConversation(conversationId);
	const endConversation = useEndConversation(conversationId);
	const queryClient = useQueryClient();
	const [mounted, setMounted] = useState(false);
	const [authHeaders, setAuthHeaders] = useState<Headers | null>(null);
	const [connectionLost, setConnectionLost] = useState(false);
	const [errorDetail, setErrorDetail] = useState<string | null>(null);
	const [startedMax, setStartedMax] = useState<{
		conversationId: string;
		seconds: number;
	} | null>(null);
	const userDisconnecting = useRef(false);

	useEffect(() => setMounted(true), []);

	useEffect(() => {
		let cancelled = false;
		void authToken().then((token) => {
			if (cancelled) return;
			const headers = new Headers();
			if (token) headers.set("Authorization", `Bearer ${token}`);
			setAuthHeaders(headers);
		});
		return () => {
			cancelled = true;
		};
	}, []);

	useEffect(() => {
		function beforeUnload(event: BeforeUnloadEvent) {
			event.preventDefault();
			event.returnValue = "";
		}
		window.addEventListener("beforeunload", beforeUnload);
		return () => window.removeEventListener("beforeunload", beforeUnload);
	}, []);

	// Both values feed PipecatAppBase's startBot callback, which sits in the
	// dependency chain of the effect that CREATES the transport + client: a
	// fresh identity per render makes the kit disconnect and rebuild on every
	// re-render. Each rebuild re-runs /start and stacks another listener on
	// the shared Daily device emitters (10+ trips Node's
	// MaxListenersExceededWarning). Stable for the room's life: `authHeaders`
	// is set once, before the `ready` gate mounts the kit at all.
	const startBotParams = useMemo(
		() => ({
			endpoint: APP_ROUTES.VOICE.SIGNAL_START.replace(
				"$conversationId",
				conversationId,
			),
			// Null until the token resolves; the room renders a skeleton until
			// `ready`, so this is never sent without headers.
			headers: authHeaders ?? undefined,
		}),
		[conversationId, authHeaders],
	);

	const transformStartResponse = useCallback(
		(response: unknown) => {
			// /start commits the credit + voice-session charge before it returns,
			// and the browser only sees this proxy response — no mutation of ours
			// runs. This callback is the one client-side signal that the counters
			// moved, so refresh them before the room settles into the session.
			void invalidateEntitlements(queryClient);
			const data = (
				response as { data?: ConversationSession } | null | undefined
			)?.data;
			if (data?.maxDuration && data.maxDuration > 0) {
				setStartedMax({ conversationId, seconds: data.maxDuration });
			}
			return {
				webrtcRequestParams: {
					endpoint: APP_ROUTES.VOICE.SIGNAL_OFFER.replace(
						"$conversationId",
						conversationId,
					),
					headers: authHeaders ?? undefined,
				},
				iceConfig: data?.iceConfig
					? {
							iceServers: data.iceConfig.iceServers.map((server) => ({
								urls: server.urls,
								...(server.username ? { username: server.username } : {}),
								...(server.credential ? { credential: server.credential } : {}),
							})),
						}
					: undefined,
			};
		},
		[conversationId, authHeaders, queryClient],
	);

	const maxDurationSec =
		startedMax?.conversationId === conversationId ? startedMax.seconds : null;

	/** End server-side, then leave: end is idempotent, so navigate regardless. */
	async function handleExit() {
		userDisconnecting.current = true;
		try {
			await endConversation.mutateAsync();
		} catch {
			// end is idempotent server-side; navigate regardless
		}
		await onExit();
	}

	// End and stay: the query invalidation flips status to ended, which
	// renders the persisted review instead of navigating away.
	async function handleEnd() {
		userDisconnecting.current = true;
		try {
			await endConversation.mutateAsync();
		} catch {
			// end is idempotent server-side; the review renders regardless
		}
	}

	return {
		conversation,
		endPending: endConversation.isPending,
		ready: mounted && authHeaders !== null,
		startBotParams,
		transformStartResponse,
		maxDurationSec,
		connectionLost,
		setConnectionLost,
		errorDetail,
		setErrorDetail,
		userDisconnecting,
		handleExit,
		handleEnd,
	};
}
