import type { ErrorType, Pagination } from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { api, apiPage } from "#/lib/api/api";

/**
 * One taxonomy bucket with its count. Matches the backend `ErrorStat` DTO
 * (inline primitives, no tygo): `{errorType, count}`.
 */
export interface ErrorStat {
	errorType: string;
	count: number;
}

/**
 * One flattened learner error for the mistakes display. Matches the backend
 * `Mistake` DTO (inline primitives, no tygo): the span plus where it came
 * from and when.
 */
export interface Mistake {
	errorType: string;
	text: string;
	correction: string;
	reason: string;
	source: "feedback" | "writing";
	createdAt: string;
}

/** Top error buckets, most common first (`GET /progress/errors`). */
export function listTopErrors(limit = 5): Promise<ErrorStat[]> {
	return api<ErrorStat[]>(API_ROUTES.PROGRESS.ERRORS, undefined, {
		withCredentials: true,
		query: { limit },
	});
}

/** Recent mistake rows, newest first (`GET /progress/mistakes`). */
export function listMistakes(params: {
	page: number;
	pageSize: number;
	errorType?: ErrorType | "all";
	source?: "feedback" | "writing";
	from?: string;
}): Promise<{ items: Mistake[]; pagination: Pagination }> {
	const query: Record<string, string | number> = {
		page: params.page,
		pageSize: params.pageSize,
	};
	if (params.errorType && params.errorType !== "all") {
		query.errorType = params.errorType;
	}
	if (params.source) query.source = params.source;
	if (params.from) query.from = params.from;
	return apiPage<Mistake>(API_ROUTES.PROGRESS.MISTAKES, undefined, {
		withCredentials: true,
		query,
	});
}

export type { ErrorType };
