import { createFileRoute } from "@tanstack/react-router";
import { forwardVoiceSignal } from "#/features/voice/voice-signal.server";

export const Route = createFileRoute("/api/voice/$conversationId/end")({
	server: {
		handlers: {
			POST: async ({ params }) => {
				return forwardVoiceSignal({
					conversationId: params.conversationId,
					action: "end",
					method: "POST",
					body: null,
					contentType: null,
				});
			},
		},
	},
});
