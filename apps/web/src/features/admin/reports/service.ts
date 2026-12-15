import type {
	ConversationReport,
	ConversationReportStatus,
	Pagination,
	ResolveConversationReport,
} from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { api, apiPage } from "#/lib/api";

export function listConversationReports(
	page: number,
	pageSize: number,
	status: ConversationReportStatus | "",
): Promise<{ items: ConversationReport[]; pagination: Pagination }> {
	return apiPage<ConversationReport>(
		API_ROUTES.ADMIN.CONVERSATION_REPORTS,
		undefined,
		{
			query: { page, pageSize, ...(status ? { status } : {}) },
		},
	);
}

export function resolveConversationReport(
	id: string,
	body: ResolveConversationReport,
): Promise<ConversationReport> {
	return api<ConversationReport>(
		API_ROUTES.ADMIN.CONVERSATION_REPORT_RESOLVE(id),
		{
			method: "POST",
			body: JSON.stringify(body),
		},
	);
}

export function refundUserCredits(
	userId: string,
	amount: number,
	reason: string,
	refundId: string,
): Promise<{ refundedCredits: number }> {
	return api<{ refundedCredits: number }>(
		API_ROUTES.ADMIN.USER_CREDIT_REFUND(userId),
		{
			method: "POST",
			body: JSON.stringify({ amount, reason, refundId }),
		},
	);
}
