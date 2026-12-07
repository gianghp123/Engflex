import type {
	AccessAction,
	MyEntitlements,
	MyUsage,
	UsageEventStatus,
} from "@engflex/contracts";
import { type QueryClient, useQuery } from "@tanstack/react-query";
import { API_ROUTES } from "#/app/api-routes";
import { ApiError, api } from "#/lib/api";

export const entitlementKeys = {
	/** Root for every entitlement view: the pill, sidebar gate, voice panel,
	 *  and paginated usage page all hang off this prefix. */
	all: ["access"] as const,
	me: ["access", "me"] as const,
	usage: (page: number, pageSize: number, filters: UsageFilters) =>
		["access", "usage", page, pageSize, filters] as const,
};

export interface UsageFilters {
	action?: AccessAction;
	status?: UsageEventStatus;
	from?: string;
	to?: string;
}

/** Marks every entitlement view stale and refetches the mounted ones. Call
 *  after anything that moves a counter or the plan: a paid AI generation, a
 *  voice start (reserved in /start, committed on the live offer), or a
 *  completed checkout. Without it the header pill keeps the page-load
 *  balance. */
export function invalidateEntitlements(
	queryClient: QueryClient,
): Promise<void> {
	return queryClient.invalidateQueries({ queryKey: entitlementKeys.all });
}

/** A paid-action denial: the server's 429 with code=insufficient_credits.
 *  Render `OutOfCreditsModal`; never derive this from cached credits. */
export function isInsufficientCredits(error: unknown): error is ApiError {
	return error instanceof ApiError && error.code === "insufficient_credits";
}

export function getEntitlements(): Promise<MyEntitlements> {
	return api<MyEntitlements>(API_ROUTES.PAYMENTS.ME);
}

export function useEntitlements() {
	return useQuery({
		queryKey: entitlementKeys.me,
		queryFn: getEntitlements,
	});
}

/** The caller's usage view: plan, both counters, the per-action costs table,
 *  and the paginated charge history. Quota/auth denials settle
 *  without a retry (the page renders its error state); real failures retry
 *  with the default backoff. */
export function getMyUsage(
	page: number,
	pageSize: number,
	filters: UsageFilters = {},
): Promise<MyUsage> {
	const query: Record<string, string | number> = { page, pageSize };
	if (filters.action) query.action = filters.action;
	if (filters.status) query.status = filters.status;
	if (filters.from) query.from = filters.from;
	if (filters.to) query.to = filters.to;
	return api<MyUsage>(API_ROUTES.PAYMENTS.USAGE, undefined, { query });
}

export function useMyUsage(
	page: number,
	pageSize: number,
	filters: UsageFilters = {},
) {
	return useQuery({
		queryKey: entitlementKeys.usage(page, pageSize, filters),
		queryFn: () => getMyUsage(page, pageSize, filters),
		retry: (failureCount: number, error: unknown) =>
			!(
				error instanceof ApiError && [401, 403, 404, 429].includes(error.status)
			) && failureCount < 3,
	});
}
