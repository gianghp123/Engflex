import type {
	SaveUserVocabulary,
	UserVocabularyState,
	VocabularyItem,
} from "@engflex/contracts";
import { MaxPageSize } from "@engflex/contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { savedLibraryKey } from "#/features/bookmarks/service";
import {
	addVocabularyWord,
	generateWordDraft,
	getVocabularyIPA,
	getVocabularyItem,
	listUserVocabulary,
	listVocabulary,
	lookupVocabulary,
	saveUserVocabulary,
	unsaveUserVocabulary,
} from "#/features/vocabulary/service";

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
		// MaxPageSize is generated from the Go constant (server-owned). One
		// page can hold every saved word because MaxUserWords <= MaxPageSize
		// (pinned by the guard test in Task 6).
		queryFn: () => listUserVocabulary(1, MaxPageSize),
	};
}

function attachUserState(
	item: VocabularyItem,
	state: UserVocabularyState | undefined,
): VocabularyItem {
	if (!state) return item;
	// The joined item inside the state would make userState.item a cycle.
	const userState = { ...state };
	delete userState.item;
	return { ...item, userState };
}

/** "My vocabulary": each saved state carries its dictionary item, so this is
 *  one query — no catalog fetch and no id-keyed client join. */
export function useMyVocabularyItems() {
	const savedQuery = useQuery(userVocabularyListQueryOptions());

	const items: VocabularyItem[] = (savedQuery.data?.items ?? []).flatMap(
		(state) => (state.item ? [attachUserState(state.item, state)] : []),
	);

	return {
		items,
		isPending: savedQuery.isPending,
		isError: savedQuery.isError,
		isFetching: savedQuery.isFetching,
		refetch: savedQuery.refetch,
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
		userStateError: savedQuery.isError,
		userStateFetching: savedQuery.isFetching,
		refetchUserState: savedQuery.refetch,
	};
}

function useInvalidateVocabulary() {
	const queryClient = useQueryClient();
	return () => {
		void queryClient.invalidateQueries({ queryKey: savedLibraryKey });
		void queryClient.invalidateQueries({
			queryKey: vocabularyKeys.userVocabulary,
		});
		void queryClient.invalidateQueries({ queryKey: ["vocabulary-lookup"] });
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

export function lookupVocabularyOptions(term: string) {
	return {
		queryKey: ["vocabulary-lookup", term] as const,
		queryFn: () => lookupVocabulary(term),
		staleTime: 60_000,
	};
}

export function useLookupVocabulary(term: string | null) {
	return useQuery({
		...lookupVocabularyOptions(term ?? ""),
		enabled: !!term,
	});
}

export function vocabularySearchOptions(term: string) {
	const search = term.trim();
	return {
		queryKey: ["vocabulary-search", search] as const,
		queryFn: () => listVocabulary(1, 8, search),
		staleTime: 30_000,
	};
}

export function useVocabularySearch(term: string) {
	const search = term.trim();
	return useQuery({
		...vocabularySearchOptions(search),
		enabled: search.length > 0,
	});
}

export function useVocabularyIPA(term: string | null, enabled: boolean) {
	return useQuery({
		queryKey: ["vocabulary-ipa", term ?? ""],
		queryFn: () => getVocabularyIPA(term ?? ""),
		enabled: enabled && !!term,
		// Best-effort lookup: retrying a provider 503 multiplies the shared
		// outbound budget during exactly the outage this path must survive.
		retry: false,
		staleTime: 10 * 60_000,
	});
}

export function useGenerateWordDraft() {
	return useMutation({ mutationFn: generateWordDraft });
}

export function useAddVocabularyWord() {
	const invalidate = useInvalidateVocabulary();
	return useMutation({ mutationFn: addVocabularyWord, onSuccess: invalidate });
}
