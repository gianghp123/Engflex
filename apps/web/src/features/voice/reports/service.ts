import type {
	ConversationReport,
	CreateConversationReport,
} from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { api } from "#/lib/api";

export function submitConversationReport(
	conversationId: string,
	payload: CreateConversationReport,
): Promise<ConversationReport> {
	return api<ConversationReport>(
		API_ROUTES.CONVERSATIONS.REPORT(conversationId),
		{ method: "POST", body: JSON.stringify(payload) },
	);
}
