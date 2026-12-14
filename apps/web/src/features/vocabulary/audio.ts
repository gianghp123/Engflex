import type { VocabularyItem } from "@engflex/contracts";

/** Object key for a word's US audio, or undefined (speechSynthesis fallback). */
export function vocabAudioSrc(item: VocabularyItem): string | undefined {
	return item.details?.audioUs || undefined;
}
