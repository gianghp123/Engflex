import { useSyncExternalStore } from "react";
import {
	explanationLanguage,
	subscribeExplanationLanguage,
} from "#/lib/language/explanation-language";

/** The current explanation-language code, reactive to the global control.
 *  The control itself lives only in the topbar
 *  (`ExplanationLanguageControl`); surfaces read the value at request time
 *  and never mount their own picker. */
export function useExplanationLanguageValue(): string {
	return useSyncExternalStore(
		subscribeExplanationLanguage,
		explanationLanguage,
		explanationLanguage,
	);
}
