import type {
	CEFR,
	CreateVocabularyCategory,
	CreateVocabularyDeck,
	CreateVocabularyDeckItem,
	CreateVocabularyItem,
	Pagination,
	PublishStatus,
	UpdateVocabularyCategory,
	UpdateVocabularyDeck,
	UpdateVocabularyDeckItem,
	UpdateVocabularyItem,
	VocabularyCategoryResponse,
	VocabularyDeckDetail,
	VocabularyDeckItemResponse,
	VocabularyItem,
} from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { api, apiPage } from "#/lib/api";

export interface VocabularyItemFilters {
	search?: string;
	cefr?: CEFR;
	publishStatus?: PublishStatus;
}

export function listVocabularyItems(
	page: number,
	pageSize: number,
	filters: VocabularyItemFilters = {},
): Promise<{ items: VocabularyItem[]; pagination: Pagination }> {
	const query: Record<string, string | number> = { page, pageSize };
	if (filters.search?.trim()) query.search = filters.search.trim();
	if (filters.cefr) query.cefr = filters.cefr;
	if (filters.publishStatus) query.publishStatus = filters.publishStatus;
	return apiPage<VocabularyItem>(API_ROUTES.VOCABULARY_ITEMS.LIST, undefined, {
		query,
	});
}

export function createVocabularyItem(
	payload: CreateVocabularyItem,
): Promise<VocabularyItem> {
	return api<VocabularyItem>(API_ROUTES.ADMIN.VOCABULARY_ITEMS, {
		method: "POST",
		body: JSON.stringify(payload),
	});
}

export function updateVocabularyItem(
	id: string,
	payload: UpdateVocabularyItem,
): Promise<VocabularyItem> {
	return api<VocabularyItem>(API_ROUTES.VOCABULARY_ITEMS.BY_ID(id), {
		method: "PUT",
		body: JSON.stringify(payload),
	});
}

export function deleteVocabularyItem(id: string): Promise<void> {
	return api<void>(API_ROUTES.VOCABULARY_ITEMS.BY_ID(id), {
		method: "DELETE",
	});
}

export interface VocabularyDeckFilters {
	search?: string;
	categoryId?: string;
	publishStatus?: PublishStatus;
	scope?: "all" | "system" | "mine";
}

export function listVocabularyDecks(
	page: number,
	pageSize: number,
	filters: VocabularyDeckFilters = {},
): Promise<{ items: VocabularyDeckDetail[]; pagination: Pagination }> {
	const query: Record<string, string | number> = { page, pageSize };
	if (filters.search?.trim()) query.search = filters.search.trim();
	if (filters.categoryId) query.categoryId = filters.categoryId;
	if (filters.publishStatus) query.publishStatus = filters.publishStatus;
	if (filters.scope && filters.scope !== "all") query.scope = filters.scope;
	return apiPage<VocabularyDeckDetail>(
		API_ROUTES.VOCABULARY_DECKS.LIST,
		undefined,
		{ query },
	);
}

export function createVocabularyDeck(
	payload: CreateVocabularyDeck,
): Promise<VocabularyDeckDetail> {
	return api<VocabularyDeckDetail>(API_ROUTES.ADMIN.VOCABULARY_DECKS, {
		method: "POST",
		body: JSON.stringify(payload),
	});
}

export function updateVocabularyDeck(
	id: string,
	payload: UpdateVocabularyDeck,
): Promise<VocabularyDeckDetail> {
	return api<VocabularyDeckDetail>(API_ROUTES.VOCABULARY_DECKS.BY_ID(id), {
		method: "PUT",
		body: JSON.stringify(payload),
	});
}

export function deleteVocabularyDeck(id: string): Promise<void> {
	return api<void>(API_ROUTES.VOCABULARY_DECKS.BY_ID(id), {
		method: "DELETE",
	});
}

/** Admin-only detail read: carries the delete-impact usage block the list
 *  rows don't, so the delete-confirm dialog fetches this before opening. */
export function getVocabularyDeck(id: string): Promise<VocabularyDeckDetail> {
	return api<VocabularyDeckDetail>(API_ROUTES.VOCABULARY_DECKS.BY_ID(id));
}

export function listVocabularyDeckItems(
	deckId: string,
): Promise<VocabularyDeckItemResponse[]> {
	return api<VocabularyDeckItemResponse[]>(
		API_ROUTES.VOCABULARY_DECK_ITEMS.LIST,
		undefined,
		{ query: { deckId } },
	);
}

export function createVocabularyDeckItem(
	payload: CreateVocabularyDeckItem,
): Promise<VocabularyDeckItemResponse> {
	return api<VocabularyDeckItemResponse>(
		API_ROUTES.VOCABULARY_DECK_ITEMS.LIST,
		{
			method: "POST",
			body: JSON.stringify(payload),
		},
	);
}

export function updateVocabularyDeckItem(
	id: string,
	payload: UpdateVocabularyDeckItem,
): Promise<VocabularyDeckItemResponse> {
	return api<VocabularyDeckItemResponse>(
		API_ROUTES.VOCABULARY_DECK_ITEMS.BY_ID(id),
		{ method: "PUT", body: JSON.stringify(payload) },
	);
}

export function deleteVocabularyDeckItem(id: string): Promise<void> {
	return api<void>(API_ROUTES.VOCABULARY_DECK_ITEMS.BY_ID(id), {
		method: "DELETE",
	});
}

export function listVocabularyCategories(
	page: number,
	pageSize: number,
): Promise<{ items: VocabularyCategoryResponse[]; pagination: Pagination }> {
	return apiPage<VocabularyCategoryResponse>(
		API_ROUTES.VOCABULARY_CATEGORIES.LIST,
		undefined,
		{ query: { page, pageSize } },
	);
}

export function createVocabularyCategory(
	payload: CreateVocabularyCategory,
): Promise<VocabularyCategoryResponse> {
	return api<VocabularyCategoryResponse>(
		API_ROUTES.VOCABULARY_CATEGORIES.LIST,
		{
			method: "POST",
			body: JSON.stringify(payload),
		},
	);
}

export function updateVocabularyCategory(
	id: string,
	payload: UpdateVocabularyCategory,
): Promise<VocabularyCategoryResponse> {
	return api<VocabularyCategoryResponse>(
		API_ROUTES.VOCABULARY_CATEGORIES.BY_ID(id),
		{ method: "PUT", body: JSON.stringify(payload) },
	);
}

/** Admin-only detail read: carries the delete-impact usage block the list
 *  rows don't, so the delete-confirm dialog fetches this before opening. */
export function getVocabularyCategory(
	id: string,
): Promise<VocabularyCategoryResponse> {
	return api<VocabularyCategoryResponse>(
		API_ROUTES.VOCABULARY_CATEGORIES.BY_ID(id),
	);
}

export function deleteVocabularyCategory(id: string): Promise<void> {
	return api<void>(API_ROUTES.VOCABULARY_CATEGORIES.BY_ID(id), {
		method: "DELETE",
	});
}
