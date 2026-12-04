import type { ErrorType } from "@engflex/contracts";
import { useQuery } from "@tanstack/react-query";
import { listMistakes, listTopErrors } from "#/features/progress/service";

const progressKeys = {
	topErrors: (limit: number) => ["progress", "errors", limit] as const,
	mistakesPage: (params: {
		page: number;
		pageSize: number;
		errorType?: ErrorType | "all";
		source?: "feedback" | "writing";
		from?: string;
	}) => ["progress", "mistakes", "page", params] as const,
};

/** The dashboard's "Top mistakes" StatCard feed (`GET /progress/errors`). */
export function useTopErrors(limit = 5) {
	return useQuery({
		queryKey: progressKeys.topErrors(limit),
		queryFn: () => listTopErrors(limit),
	});
}

export function useMistakesPage(params: {
	page: number;
	pageSize: number;
	errorType?: ErrorType | "all";
	source?: "feedback" | "writing";
	from?: string;
}) {
	return useQuery({
		queryKey: progressKeys.mistakesPage(params),
		queryFn: () => listMistakes(params),
	});
}

/** Dashboard preview: one bounded page, array-shaped exactly as before. */
export function useMistakes(params?: {
	limit?: number;
	errorType?: ErrorType | "all";
}) {
	const query = useMistakesPage({
		page: 1,
		pageSize: params?.limit ?? 20,
		errorType: params?.errorType ?? "all",
	});
	return { ...query, data: query.data?.items };
}
