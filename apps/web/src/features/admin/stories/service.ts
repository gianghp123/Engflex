import type {
	CreateStory,
	Pagination,
	PresignedStoryUpload,
	PublishStatus,
	StoryItem,
	UpdateStory,
} from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { ApiError, api, apiPage } from "#/lib/api";

export interface AdminStoryFilters {
	search?: string;
	cefr?: string;
	topic?: string;
	publishStatus?: PublishStatus;
}

export function listAdminStories(
	page: number,
	pageSize: number,
	filters: AdminStoryFilters = {},
): Promise<{ items: StoryItem[]; pagination: Pagination }> {
	const query: Record<string, string | number> = { page, pageSize };
	if (filters.search?.trim()) query.search = filters.search.trim();
	if (filters.cefr) query.cefr = filters.cefr;
	if (filters.topic) query.topic = filters.topic;
	if (filters.publishStatus) query.publishStatus = filters.publishStatus;
	return apiPage<StoryItem>(API_ROUTES.STORIES.LIST, undefined, { query });
}

export function createStory(payload: CreateStory): Promise<StoryItem> {
	return api<StoryItem>(API_ROUTES.STORIES.LIST, {
		method: "POST",
		body: JSON.stringify(payload),
	});
}

export function updateStory(
	id: string,
	payload: UpdateStory,
): Promise<StoryItem> {
	return api<StoryItem>(API_ROUTES.STORIES.BY_ID(id), {
		method: "PUT",
		body: JSON.stringify(payload),
	});
}

export function deleteStory(id: string): Promise<void> {
	return api<void>(API_ROUTES.STORIES.BY_ID(id), { method: "DELETE" });
}

/** Presigns a MinIO upload URL through our API, then PUTs the file straight
 *  to MinIO from the browser — a plain fetch, deliberately not the `api()`
 *  helper, since every `api()` call is itself proxied through our own
 *  server (see lib/api/api.ts); routing the file bytes through that proxy
 *  again would defeat the point of a presigned upload. slug places the
 *  asset under <slug>/assets/, the only stories-bucket prefix the public-
 *  read MinIO policy allows. */
export async function uploadStoryAsset(
	file: File,
	slug: string,
): Promise<{ url: string }> {
	const { uploadUrl, url } = await api<PresignedStoryUpload>(
		API_ROUTES.STORIES.UPLOAD,
		{
			method: "POST",
			body: JSON.stringify({ slug, filename: file.name }),
		},
	);
	const put = await fetch(uploadUrl, {
		method: "PUT",
		body: file,
		headers: { "Content-Type": file.type || "application/octet-stream" },
	});
	if (!put.ok) {
		throw new ApiError(put.status, "Upload to storage failed");
	}
	return { url };
}
