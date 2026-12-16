import type {
	ConversationReportStatus,
	ResolveConversationReport,
} from "@engflex/contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { listConversationReports, resolveConversationReport } from "./service";

export function useConversationReports(
	page: number,
	pageSize: number,
	status: ConversationReportStatus | "",
) {
	return useQuery({
		queryKey: ["admin", "conversation-reports", page, pageSize, status],
		queryFn: () => listConversationReports(page, pageSize, status),
	});
}

export function useResolveConversationReport() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({
			id,
			body,
		}: {
			id: string;
			body: ResolveConversationReport;
		}) => resolveConversationReport(id, body),
		onSuccess: () =>
			queryClient.invalidateQueries({
				queryKey: ["admin", "conversation-reports"],
			}),
	});
}
