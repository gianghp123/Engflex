import { useAuth } from "@clerk/tanstack-react-start";
import type { ListStories } from "@engflex/contracts";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { ApiError } from "#/lib/api";
import { isAdminClaims } from "#/lib/roles";
import {
	getStoryById,
	getStoryBySlug,
	listStories,
	listStoriesByIdsChunked,
	listStoryTopics,
} from "./service";
import { STORIES_PAGE_SIZE } from "./types";

export const storyKeys = {
	all: ["stories"] as const,
	lists: () => [...storyKeys.all, "list"] as const,
	list: (params?: Partial<ListStories>) =>
		[...storyKeys.lists(), params] as const,
	infinite: (params?: Omit<Partial<ListStories>, "page">) =>
		[...storyKeys.lists(), "infinite", params] as const,
	details: () => [...storyKeys.all, "detail"] as const,
	batch: () => [...storyKeys.all, "batch"] as const,
	detailBySlug: (slug: string) =>
		[...storyKeys.details(), "slug", slug] as const,
	detailById: (id: string) => [...storyKeys.details(), "id", id] as const,
	topics: () => [...storyKeys.all, "topics"] as const,
};

export function storiesListQueryOptions(params?: Partial<ListStories>) {
	return {
		queryKey: storyKeys.list(params),
		queryFn: () => listStories(params),
	};
}

export function storyDetailBySlugQueryOptions(slug: string) {
	return {
		queryKey: storyKeys.detailBySlug(slug),
		queryFn: () => getStoryBySlug(slug),
	};
}

export function storyDetailByIdQueryOptions(id: string) {
	return {
		queryKey: storyKeys.detailById(id),
		queryFn: () => getStoryById(id),
	};
}

export function storyTopicsQueryOptions() {
	return {
		queryKey: storyKeys.topics(),
		queryFn: () => listStoryTopics(),
	};
}

export function storiesByIdsQueryOptions(
	ids: string[],
	scope?: { userId?: string | null; isAdmin?: boolean },
) {
	const sorted = [...ids].sort();
	// The batch endpoint is role-sensitive: learners receive published rows only,
	// admins also receive drafts. Scope the cache by identity and role so a
	// sign-out/sign-in or role change cannot reuse a previous admin's draft
	// payload under the same story ids.
	const userId = scope?.userId ?? "anonymous";
	const role = scope?.isAdmin ? "admin" : "user";
	return {
		queryKey: [...storyKeys.batch(), userId, role, sorted] as const,
		queryFn: () => listStoriesByIdsChunked(sorted),
		enabled: sorted.length > 0,
		staleTime: 30_000,
	};
}

function retryStoryRead(count: number, error: unknown) {
	return (
		!(error instanceof ApiError && [401, 403, 404].includes(error.status)) &&
		count < 3
	);
}
export function useStories(params?: Partial<ListStories>, enabled = true) {
	const { isLoaded } = useAuth();
	return useQuery({
		...storiesListQueryOptions(params),
		enabled: isLoaded && enabled,
		retry: retryStoryRead,
	});
}

export function useInfiniteStories(
	params?: Omit<Partial<ListStories>, "page">,
	enabled = true,
) {
	const { isLoaded } = useAuth();
	const pageSize = params?.pageSize ?? STORIES_PAGE_SIZE;
	return useInfiniteQuery({
		queryKey: storyKeys.infinite({ ...params, pageSize }),
		initialPageParam: 1,
		queryFn: ({ pageParam }) =>
			listStories({ ...params, page: pageParam, pageSize }),
		getNextPageParam: (lastPage) =>
			lastPage.pagination.page < lastPage.pagination.totalPages
				? lastPage.pagination.page + 1
				: undefined,
		enabled: isLoaded && enabled,
		retry: retryStoryRead,
	});
}

export function useStoryDetail(slug: string | undefined) {
	const { isLoaded } = useAuth();
	return useQuery({
		...storyDetailBySlugQueryOptions(slug ?? "none"),
		enabled: isLoaded && !!slug,
		retry: retryStoryRead,
	});
}

export function useStoryTopics() {
	const { isLoaded } = useAuth();
	return useQuery({
		...storyTopicsQueryOptions(),
		enabled: isLoaded,
		retry: retryStoryRead,
	});
}

export function useStoriesByIds(ids: string[]) {
	const { isLoaded, userId, sessionClaims } = useAuth();
	const options = storiesByIdsQueryOptions(ids, {
		userId,
		isAdmin: isAdminClaims(sessionClaims),
	});
	return useQuery({
		...options,
		enabled: isLoaded && !!userId && options.enabled,
		retry: retryStoryRead,
	});
}
