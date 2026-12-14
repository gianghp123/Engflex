import { TranslateTextMaxLength } from "@engflex/contracts";
import { cleanTerm, isTermCandidate } from "#/features/selection/selection";

export type LookupMode = "dictionary" | "translate";

const SENTENCE_END = /[.!?…]["')\]]*$/;
const CONTENT = /[\p{L}\p{N}]/u;

/** Whether the text has anything a dictionary or translator can act on. */
export function hasLookupContent(text: string): boolean {
	return CONTENT.test(text);
}

/**
 * Shape decides the default mode. Empty/punctuation-only input opens on the
 * dictionary recents; text that ends like a sentence is a translation even
 * when it is short; a term candidate is dictionary-first; anything longer is
 * a translation. This is a heuristic, not a sentence parser — the panel's
 * mode tabs let the user override it.
 */
export function lookupModeFor(text: string): LookupMode {
	const value = text.trim();
	if (!value || !hasLookupContent(value)) return "dictionary";
	const words = value.split(/\s+/).filter(Boolean);
	if (words.length > 1 && SENTENCE_END.test(value)) return "translate";
	return isTermCandidate(cleanTerm(value)) ? "dictionary" : "translate";
}

/** Translation length in Unicode code points, matching the Go rune cap. */
export function translationLength(text: string): number {
	return Array.from(text.trim()).length;
}

export function translationOverLimit(text: string): boolean {
	return translationLength(text) > TranslateTextMaxLength;
}

/** Translation targets the explanation language; English has nothing to add. */
export function translationAvailable(targetLanguage: string): boolean {
	return targetLanguage !== "en";
}
