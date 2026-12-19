export function splitWords(sentence: string): string[] {
	return sentence.trim().split(/\s+/).filter(Boolean);
}

export function maskWord(word: string): string {
	return "*".repeat(word.length);
}

export function maskSentence(sentence: string): string {
	return splitWords(sentence).map(maskWord).join(" ");
}

export function normalizeWord(word: string): string {
	return word.normalize("NFC").toLowerCase().replace(/\p{P}/gu, "");
}

export type DictationLevel = "easy" | "normal" | "hard";

export function dictationInputWords(draft: string) {
	return splitWords(draft).filter((word) => normalizeWord(word));
}

export function splitWordAffixes(word: string): {
	leading: string;
	core: string;
	trailing: string;
} {
	const leadingMatch = word.match(/^\p{P}+/u);
	const leading = leadingMatch ? leadingMatch[0] : "";
	const rest = word.slice(leading.length);
	const trailingMatch = rest.match(/\p{P}+$/u);
	const trailing = trailingMatch ? trailingMatch[0] : "";
	const core = trailing ? rest.slice(0, -trailing.length) : rest;
	return { leading, core: core || word, trailing };
}

export function checkDictation(
	sentence: string,
	draft: string,
	level: DictationLevel = "hard",
	answers: string[] = [],
	revealed: number[] = [],
) {
	const expected = splitWords(sentence).filter((word) => normalizeWord(word));
	const typed = splitWords(draft).map(normalizeWord).filter(Boolean);
	const count = Math.ceil(
		expected.length / (level === "easy" ? 3 : level === "normal" ? 2 : 1),
	);
	const positions = Array.from({ length: count }, (_, index) =>
		Math.floor((index * expected.length) / count),
	);
	const blankIndices = new Map(
		positions.map((position, index) => [position, index]),
	);
	const validRevealed = new Set(
		revealed.filter((position) => blankIndices.has(position)),
	);
	const hardAnswers = new Array<string | undefined>(expected.length);
	if (level === "hard") {
		const unrevealed = positions.filter((pos) => !validRevealed.has(pos));
		let directScore = 0;
		for (let i = 0; i < expected.length && i < typed.length; i++) {
			if (typed[i] === normalizeWord(expected[i])) directScore++;
		}
		let skipScore = 0;
		for (let idx = 0; idx < unrevealed.length && idx < typed.length; idx++) {
			if (typed[idx] === normalizeWord(expected[unrevealed[idx]])) skipScore++;
		}
		// Keep index-for-index alignment by default while typing so revealing
		// an earlier word never shifts typed word 1 onto word 2. Only switch to
		// skipping revealed positions when that alignment clearly matches better.
		const useDirect =
			validRevealed.size === 0 ||
			typed.length >= expected.length ||
			typed.length > unrevealed.length ||
			directScore >= skipScore;
		if (useDirect) {
			for (let i = 0; i < expected.length && i < typed.length; i++) {
				hardAnswers[i] = typed[i];
			}
		} else {
			unrevealed.forEach((pos, idx) => {
				hardAnswers[pos] = typed[idx];
			});
		}
	}
	const slots = expected.map((word, index) => {
		const blankIndex = blankIndices.get(index);
		const parts = splitWords(answers[blankIndex ?? -1] ?? "")
			.map(normalizeWord)
			.filter(Boolean);
		const answer = level === "hard" ? hardAnswers[index] : parts[0];
		const status = !answer
			? ("empty" as const)
			: (level === "hard" || parts.length === 1) &&
					answer === normalizeWord(word)
				? ("correct" as const)
				: ("incorrect" as const);
		const { leading, core, trailing } = splitWordAffixes(word);
		return {
			word,
			leading,
			core,
			trailing,
			status,
			blankIndex,
			position: index,
		};
	});
	const hardLengthValid =
		level !== "hard" ||
		typed.length === expected.length ||
		(validRevealed.size > 0 &&
			typed.length === expected.length - validRevealed.size);
	return {
		slots,
		complete:
			count > 0 &&
			hardLengthValid &&
			slots.every(
				(slot) =>
					slot.blankIndex === undefined ||
					validRevealed.has(slot.position) ||
					slot.status === "correct",
			),
	};
}

/** Zip a sentence with its space-separated IPA, one token per word. */
export function pairWords(
	content: string,
	phonetic: string,
): { word: string; ipa?: string }[] {
	const ipa = splitWords(phonetic);
	return splitWords(content).map((word, index) => ({
		word,
		ipa: ipa[index],
	}));
}

export function extractYouTubeId(url?: string): string | null {
	if (!url) return null;
	const match = url.match(
		/(?:youtu\.be\/|youtube\.com\/(?:embed\/|v\/|watch\?v=|watch\?.+&v=))([\w-]{11})/,
	);
	return match ? match[1] : null;
}
