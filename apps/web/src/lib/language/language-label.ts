import { getLocale, locales } from "#/paraglide/runtime";

/** The platform's name for a language, in the learner's current UI locale. */
export function languageDisplayName(code: string): string {
	return (
		new Intl.DisplayNames([getLocale(), "en"], { type: "language" }).of(code) ??
		code
	);
}

/** The English name the API stores in cached records (English/Vietnamese). */
export function languageNameEnglish(code: string): string {
	return new Intl.DisplayNames(["en"], { type: "language" }).of(code) ?? code;
}

/** Render a stored English language name in the learner's UI locale. */
export function languageDisplayNameFromName(name: string): string {
	const code = locales.find((locale) => languageNameEnglish(locale) === name);
	return code ? languageDisplayName(code) : name;
}
