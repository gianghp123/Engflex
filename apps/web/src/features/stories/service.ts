import type {
	ListStories,
	Pagination,
	StoryDetail,
	StoryItem,
} from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { api, apiPage } from "#/lib/api/api";

export function listStories(
	params?: Partial<ListStories>,
): Promise<{ items: StoryItem[]; pagination: Pagination }> {
	const query: Record<string, string> = {};
	if (params?.page) query.page = String(params.page);
	if (params?.pageSize) query.pageSize = String(params.pageSize);
	if (params?.search?.trim()) query.search = params.search.trim();
	if (params?.cefr) query.cefr = params.cefr;
	if (params?.topic && params.topic !== "all") query.topic = params.topic;

	return apiPage<StoryItem>(
		API_ROUTES.STORIES.LIST,
		{ method: "GET" },
		{ query },
	);
}

export function getStoryBySlug(slug: string): Promise<StoryDetail> {
	return api<StoryDetail>(API_ROUTES.STORIES.BY_SLUG(slug), {
		method: "GET",
	});
}

export function getStoryById(id: string): Promise<StoryDetail> {
	return api<StoryDetail>(API_ROUTES.STORIES.BY_ID(id), {
		method: "GET",
	});
}

export function listStoriesByIds(ids: string[]): Promise<StoryItem[]> {
	return api<StoryItem[]>(API_ROUTES.STORIES.BATCH, {
		method: "POST",
		body: JSON.stringify({ ids }),
	});
}

export async function listStoriesByIdsChunked(
	ids: string[],
): Promise<StoryItem[]> {
	const chunks: string[][] = [];
	for (let i = 0; i < ids.length; i += 100) chunks.push(ids.slice(i, i + 100));
	const pages = await Promise.all(
		chunks.map((chunk) => listStoriesByIds(chunk)),
	);
	return pages.flat();
}

export function listStoryTopics(): Promise<string[]> {
	return api<string[]>(API_ROUTES.STORIES.TOPICS, {
		method: "GET",
	});
}
