import type {
	CreateVocabularyItem,
	SaveUserVocabulary,
	UserVocabularyState,
	VocabularyItem,
} from "@engflex/contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { savedLibraryKey } from "#/features/bookmarks/service";
import {
	createVocabularyItem,
	getVocabularyItem,
	listUserVocabulary,
	saveUserVocabulary,
	unsaveUserVocabulary,
} from "#/features/vocabulary/service";

// A learner's saved set is capped at common.MaxUserWords (100) server-side,
// so one page at that size always covers "my vocabulary" without its own
// pagination UI — asking for more would just get clamped by MaxPageSize
// anyway (common.MaxPageSize is also 100, but the two caps are independent).
const SAVED_PAGE_SIZE = 100;

export const vocabularyKeys = {
	item: (id: string) => ["vocabulary-item", id] as const,
	userVocabulary: ["user-vocabulary"] as const,
};

export function vocabularyItemQueryOptions(id: string) {
	return {
		queryKey: vocabularyKeys.item(id),
		queryFn: () => getVocabularyItem(id),
	};
}

export function useVocabularyItem(id: string | undefined) {
	return useQuery({
		...vocabularyItemQueryOptions(id ?? "none"),
		enabled: !!id,
	});
}

function userVocabularyListQueryOptions() {
	return {
		queryKey: vocabularyKeys.userVocabulary,
		queryFn: () => listUserVocabulary(1, SAVED_PAGE_SIZE),
	};
}

function attachUserState(
	item: VocabularyItem,
	state: UserVocabularyState | undefined,
): VocabularyItem {
	return state ? { ...item, userState: state } : item;
}

/** "My vocabulary": every word the caller saved, with its dictionary entry
 *  nested right on the row (GET /user-vocabulary joins it server-side — no
 *  second, independently-paginated catalog fetch to go stale against). A
 *  saved row whose item is missing (hard-deleted entry) is dropped rather
 *  than rendered half-empty. */
export function useMyVocabularyItems() {
	const savedQuery = useQuery(userVocabularyListQueryOptions());

	const saved = savedQuery.data?.items ?? [];
	const items: VocabularyItem[] = saved.flatMap((state) =>
		state.item ? [attachUserState(state.item, state)] : [],
	);

	return {
		items,
		isPending: savedQuery.isPending,
		isError: savedQuery.isError,
	};
}

/** One word's detail, with the caller's saved state attached if present
 *  (shares the cache key with useMyVocabularyItems' saved-list fetch). */
export function useVocabularyItemDetail(id: string | undefined) {
	const itemQuery = useVocabularyItem(id);
	const savedQuery = useQuery(userVocabularyListQueryOptions());
	const state = savedQuery.data?.items.find((row) => row.itemId === id);
	return {
		...itemQuery,
		data: itemQuery.data ? attachUserState(itemQuery.data, state) : undefined,
	};
}

function useInvalidateVocabulary() {
	const queryClient = useQueryClient();
	return () => {
		void queryClient.invalidateQueries({ queryKey: savedLibraryKey });
		void queryClient.invalidateQueries({
			queryKey: vocabularyKeys.userVocabulary,
		});
	};
}

export function useSaveUserVocabulary() {
	const invalidate = useInvalidateVocabulary();
	return useMutation({
		mutationFn: (payload: SaveUserVocabulary) => saveUserVocabulary(payload),
		onSuccess: invalidate,
	});
}

export function useUnsaveUserVocabulary() {
	const invalidate = useInvalidateVocabulary();
	return useMutation({
		mutationFn: (itemId: string) => unsaveUserVocabulary(itemId),
		onSuccess: invalidate,
	});
}

/** Create a personal word, then save it so it shows up in "my vocabulary"
 *  immediately — the backend has no implicit self-save on create. */
export function useCreateCustomWord() {
	const invalidate = useInvalidateVocabulary();
	return useMutation({
		mutationFn: async (payload: CreateVocabularyItem) => {
			const item = await createVocabularyItem(payload);
			await saveUserVocabulary({ itemId: item.id, sourceType: "manual" });
			return item;
		},
		onSuccess: invalidate,
	});
}
