import type {
	AddUserVocabularyWord,
	GenerateWordDraft,
	Pagination,
	SaveUserVocabulary,
	UserVocabularyState,
	VocabularyIPA,
	VocabularyItem,
	VocabularyItemAudio,
	VocabularyLookup,
	WordDraft,
} from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { api, apiPage } from "#/lib/api";

export function getVocabularyItem(id: string): Promise<VocabularyItem> {
	return api<VocabularyItem>(API_ROUTES.VOCABULARY_ITEMS.BY_ID(id));
}

/** Generates/caches a word MP3 on the server and returns its media key. */
export function ensureVocabularyAudio(id: string): Promise<string> {
	return api<VocabularyItemAudio>(API_ROUTES.VOCABULARY_ITEMS.AUDIO(id)).then(
		(data) => data.audioUs,
	);
}

/** Published catalog search used by the fast dictionary panel's suggestions. */
export function listVocabulary(
	page: number,
	pageSize: number,
	search: string,
): Promise<{ items: VocabularyItem[]; pagination: Pagination }> {
	return apiPage<VocabularyItem>(API_ROUTES.VOCABULARY_ITEMS.LIST, undefined, {
		query: { page, pageSize, search },
	});
}

export function listUserVocabulary(
	page: number,
	pageSize: number,
): Promise<{ items: UserVocabularyState[]; pagination: Pagination }> {
	return apiPage<UserVocabularyState>(
		API_ROUTES.USER_VOCABULARY.LIST,
		undefined,
		{ query: { page, pageSize } },
	);
}

export function saveUserVocabulary(
	payload: SaveUserVocabulary,
): Promise<UserVocabularyState> {
	return api<UserVocabularyState>(API_ROUTES.USER_VOCABULARY.LIST, {
		method: "POST",
		body: JSON.stringify(payload),
	});
}

export function unsaveUserVocabulary(itemId: string): Promise<void> {
	return api<void>(API_ROUTES.USER_VOCABULARY.BY_ITEM_ID(itemId), {
		method: "DELETE",
	});
}

export function lookupVocabulary(term: string): Promise<VocabularyLookup> {
	return api<VocabularyLookup>(API_ROUTES.VOCABULARY_ITEMS.LOOKUP, undefined, {
		query: { term },
	});
}

export function getVocabularyIPA(term: string): Promise<VocabularyIPA> {
	return api<VocabularyIPA>(API_ROUTES.VOCABULARY_ITEMS.IPA, undefined, {
		query: { term },
	});
}

export function generateWordDraft(
	payload: GenerateWordDraft,
): Promise<WordDraft> {
	return api<WordDraft>(API_ROUTES.VOCABULARY_ITEMS.GENERATE, {
		method: "POST",
		body: JSON.stringify(payload),
	});
}

export function addVocabularyWord(
	payload: AddUserVocabularyWord,
): Promise<VocabularyItem> {
	return api<VocabularyItem>(API_ROUTES.USER_VOCABULARY.WORDS, {
		method: "POST",
		body: JSON.stringify(payload),
	});
}
