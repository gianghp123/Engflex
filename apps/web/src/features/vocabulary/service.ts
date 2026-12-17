import type {
	AddUserVocabularyWord,
	GenerateWordDraft,
	Pagination,
	ReviewGrade,
	ReviewLog,
	ReviewQueue,
	SaveUserVocabulary,
	TodayList,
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

/** Lazy TTS for any term from lesson feedback (not necessarily a dictionary
 *  item) and returns its cached media key. */
export function ensureWordAudio(term: string): Promise<string> {
	return api<VocabularyItemAudio>(API_ROUTES.VOCABULARY_ITEMS.WORD_AUDIO, {
		method: "POST",
		body: JSON.stringify({ term }),
	}).then((data) => data.audioUs);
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

/** The due-review queue: served cards under the day's caps, each with the
 *  four candidate dues for the grade-button captions. */
export function fetchReviewQueue(params?: {
	tzOffsetMin?: number;
	limit?: number;
}): Promise<ReviewQueue> {
	return api<ReviewQueue>(API_ROUTES.VOCABULARY_REVIEWS.QUEUE, undefined, {
		query: params,
	});
}

/** Grades one card server-side; the response carries the card's new state
 *  (its new due drives the session's learning-step re-queue). */
export function submitReview(payload: {
	itemId: string;
	grade: ReviewGrade;
	tzOffsetMin?: number;
}): Promise<UserVocabularyState> {
	return api<UserVocabularyState>(API_ROUTES.VOCABULARY_REVIEWS.SUBMIT, {
		method: "POST",
		body: JSON.stringify(payload),
	});
}

/** One word's review history for the detail-page inspector. */
export function fetchReviewHistory(
	itemId: string,
	page: number,
	pageSize: number,
): Promise<{ items: ReviewLog[]; pagination: Pagination }> {
	return apiPage<ReviewLog>(
		API_ROUTES.VOCABULARY_ITEMS.REVIEWS(itemId),
		undefined,
		{
			query: { page, pageSize },
		},
	);
}

/** Resets the chosen cards to fresh new cards and answers with a scoped
 *  relearn session payload — list, previews, and the "all new" trio. */
export function relearnReviews(itemIds: string[]): Promise<ReviewQueue> {
	return api<ReviewQueue>(API_ROUTES.VOCABULARY_REVIEWS.RELEARN, {
		method: "POST",
		body: JSON.stringify({ itemIds }),
	});
}

/** The words graded within the learner's study day — the empty session's
 *  fast-forget list. */
export function fetchReviewToday(params?: {
	tzOffsetMin?: number;
}): Promise<TodayList> {
	return api<TodayList>(API_ROUTES.VOCABULARY_REVIEWS.TODAY, undefined, {
		query: params,
	});
}
