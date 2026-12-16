import { useSyncExternalStore } from "react";

export type DefinitionLanguage = "en" | "vi";

const KEY = "engflex:vocabulary-definition-language";
const listeners = new Set<() => void>();

function readStored(): DefinitionLanguage {
	if (typeof window === "undefined") return "en";
	try {
		return window.localStorage.getItem(KEY) === "vi" ? "vi" : "en";
	} catch {
		return "en";
	}
}

let current = readStored();

export function definitionLanguage(): DefinitionLanguage {
	return current;
}

export function setDefinitionLanguage(value: DefinitionLanguage): void {
	current = value;
	if (typeof window !== "undefined") {
		try {
			window.localStorage.setItem(KEY, value);
		} catch {
			// Private mode: the choice still applies for this session.
		}
	}
	for (const listener of listeners) listener();
}

export function subscribeDefinitionLanguage(listener: () => void): () => void {
	listeners.add(listener);
	return () => listeners.delete(listener);
}

/** The selected dictionary-definition language, reactive to the toggle. */
export function useDefinitionLanguage(): DefinitionLanguage {
	return useSyncExternalStore(
		subscribeDefinitionLanguage,
		definitionLanguage,
		() => "en",
	);
}

/** The definition for the current language, falling back to English. */
export function localizedDefinition(item: {
	definition: string;
	definitionVi?: string;
}): string {
	return definitionLanguage() === "vi" && item.definitionVi
		? item.definitionVi
		: item.definition;
}

/** Reactive-render variant: pass the hook value explicitly. */
export function pickDefinition(
	language: DefinitionLanguage,
	item: { definition: string; definitionVi?: string },
): string {
	return language === "vi" && item.definitionVi
		? item.definitionVi
		: item.definition;
}
