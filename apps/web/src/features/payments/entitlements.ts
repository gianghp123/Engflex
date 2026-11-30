import type { MyEntitlements, MyUsage } from "@engflex/contracts";
import { type QueryClient, useQuery } from "@tanstack/react-query";
import { API_ROUTES } from "#/app/api-routes";
import { ApiError, api } from "#/lib/api";

export const entitlementKeys = {
	/** Root for every entitlement view: the pill, sidebar gate, voice panel,
	 *  and paginated usage page all hang off this prefix. */
	all: ["access"] as const,
	me: ["access", "me"] as const,
	usage: (page: number, pageSize: number) =>
		["access", "usage", page, pageSize] as const,
};

/** Marks every entitlement view stale and refetches the mounted ones. Call
 *  after anything that moves a counter or the plan: a paid AI generation, a
 *  voice start (charged server-side in the /start proxy), or a completed
 *  checkout. Without it the header pill keeps the page-load balance. */
export function invalidateEntitlements(
	queryClient: QueryClient,
): Promise<void> {
	return queryClient.invalidateQueries({ queryKey: entitlementKeys.all });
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
export function getMyUsage(page: number, pageSize: number): Promise<MyUsage> {
	return api<MyUsage>(API_ROUTES.PAYMENTS.USAGE, undefined, {
		query: { page, pageSize },
	});
}

export function useMyUsage(page: number, pageSize: number) {
	return useQuery({
		queryKey: entitlementKeys.usage(page, pageSize),
		queryFn: () => getMyUsage(page, pageSize),
		retry: (failureCount: number, error: unknown) =>
			!(
				error instanceof ApiError && [401, 403, 404, 429].includes(error.status)
			) && failureCount < 3,
	});
}
