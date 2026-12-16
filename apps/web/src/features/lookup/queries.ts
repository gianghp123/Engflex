import { useQuery } from "@tanstack/react-query";
import { translateText } from "#/features/lookup/service";

export interface TranslationRequest {
	text: string;
	language: string;
}

/**
 * Translation is keyed by (text, language), so StrictMode/remounts and
 * reopening the same text dedupe to one request. Retry is explicit (the
 * Translate button refetches after an error), never automatic — the route is
 * user-rate-limited.
 */
export function translationQueryOptions(request: TranslationRequest | null) {
	const text = request?.text ?? "";
	const language = request?.language ?? "";
	return {
		queryKey: ["lookup-translation", text, language] as const,
		queryFn: () => translateText({ text, language }),
		enabled: request !== null,
		retry: false,
		staleTime: Infinity,
	};
}

export function useLookupTranslation(request: TranslationRequest | null) {
	return useQuery(translationQueryOptions(request));
}
