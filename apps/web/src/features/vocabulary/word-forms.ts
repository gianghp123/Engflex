/**
 * Display-only mirror of `apps/api/internal/utils/wordforms.go`.
 *
 * The API remains the authority for resolving a lookup; this helper only
 * recognizes whether a context token is a surface form of the headword so the
 * saved-word page can highlight "ran" under "run". Keep the two tables in step
 * when the lookup rules change.
 */

const IRREGULAR: Record<string, readonly string[]> = {
	am: ["be"],
	is: ["be"],
	are: ["be"],
	was: ["be"],
	were: ["be"],
	been: ["be"],
	has: ["have"],
	had: ["have"],
	does: ["do"],
	did: ["do"],
	done: ["do"],
	went: ["go"],
	gone: ["go"],
	made: ["make"],
	said: ["say"],
	saw: ["see"],
	seen: ["see"],
	took: ["take"],
	taken: ["take"],
	came: ["come"],
	got: ["get"],
	gave: ["give"],
	given: ["give"],
	knew: ["know"],
	known: ["know"],
	thought: ["think"],
	found: ["find"],
	told: ["tell"],
	felt: ["feel"],
	left: ["leave"],
	kept: ["keep"],
	held: ["hold"],
	brought: ["bring"],
	bought: ["buy"],
	wrote: ["write"],
	written: ["write"],
	ran: ["run"],
	sat: ["sit"],
	stood: ["stand"],
	spoke: ["speak"],
	spoken: ["speak"],
	ate: ["eat"],
	eaten: ["eat"],
	children: ["child"],
	men: ["man"],
	women: ["woman"],
	people: ["person"],
	feet: ["foot"],
	teeth: ["tooth"],
	mice: ["mouse"],
	better: ["good", "well"],
	best: ["good", "well"],
	worse: ["bad"],
	worst: ["bad"],
	spent: ["spend"],
	sent: ["send"],
	paid: ["pay"],
	met: ["meet"],
	won: ["win"],
	sold: ["sell"],
	lost: ["lose"],
	built: ["build"],
	caught: ["catch"],
	taught: ["teach"],
	fought: ["fight"],
	drove: ["drive"],
	driven: ["drive"],
	broke: ["break"],
	broken: ["break"],
	fell: ["fall"],
	fallen: ["fall"],
	grew: ["grow"],
	grown: ["grow"],
	began: ["begin"],
	begun: ["begin"],
	drank: ["drink"],
	drunk: ["drink"],
	sang: ["sing"],
	sung: ["sing"],
	rang: ["ring"],
	rung: ["ring"],
	swam: ["swim"],
	swum: ["swim"],
	threw: ["throw"],
	thrown: ["throw"],
	flew: ["fly"],
	flown: ["fly"],
	drew: ["draw"],
	drawn: ["draw"],
	wore: ["wear"],
	worn: ["wear"],
	chose: ["choose"],
	chosen: ["choose"],
	forgot: ["forget"],
	forgotten: ["forget"],
	hid: ["hide"],
	hidden: ["hide"],
	rose: ["rise"],
	risen: ["rise"],
	shook: ["shake"],
	shaken: ["shake"],
	bit: ["bite"],
	bitten: ["bite"],
	bled: ["bleed"],
	dealt: ["deal"],
	dug: ["dig"],
	fed: ["feed"],
	hung: ["hang"],
	led: ["lead"],
	rode: ["ride"],
	ridden: ["ride"],
	sought: ["seek"],
	shot: ["shoot"],
	slept: ["sleep"],
	slid: ["slide"],
	stole: ["steal"],
	stolen: ["steal"],
	stuck: ["stick"],
	struck: ["strike"],
	swept: ["sweep"],
	swung: ["swing"],
	wept: ["weep"],
	woke: ["wake"],
	woken: ["wake"],
};

const DOUBLED_CONSONANT = /([bcdfghjklmnpqrstvwxyz])\1$/;

/** Base-form candidates for an inflected token, most likely first. */
export function baseFormCandidates(term: string): string[] {
	const word = term.trim().toLowerCase();
	if (!word) return [];
	const irregular = IRREGULAR[word];
	if (irregular) return [...irregular];

	const out: string[] = [];
	const strip = (suffix: string, ...endings: string[]) => {
		if (!word.endsWith(suffix)) return;
		const stem = word.slice(0, -suffix.length);
		if (stem.length < 2) return;
		for (const ending of endings) out.push(stem + ending);
	};
	const undouble = (suffix: string) => {
		if (!word.endsWith(suffix)) return;
		const stem = word.slice(0, -suffix.length);
		if (stem.length > 2 && DOUBLED_CONSONANT.test(stem)) {
			out.push(stem.slice(0, -1));
		}
	};

	strip("'s", "");
	strip("ies", "y", "ie");
	strip("ves", "f", "fe");
	strip("es", "e", "");
	strip("s", "");
	strip("ied", "y");
	undouble("ed");
	strip("ed", "e", "");
	undouble("ing");
	if (word.endsWith("ying")) {
		const stem = word.slice(0, -4);
		if (stem.length >= 1) out.push(`${stem}ie`);
	}
	strip("ing", "e", "");
	strip("ier", "y");
	strip("iest", "y");
	undouble("er");
	strip("er", "e", "");
	undouble("est");
	strip("est", "e", "");

	const seen = new Set<string>();
	const candidates: string[] = [];
	for (const candidate of out) {
		if (candidate === word || candidate.length < 2 || seen.has(candidate)) {
			continue;
		}
		seen.add(candidate);
		candidates.push(candidate);
	}
	return candidates;
}

/** True when `token` is the lemma itself or one of its known surface forms. */
export function isRelatedForm(
	token: string,
	lemma: string,
	forms: readonly string[] = [],
): boolean {
	const word = token.trim().toLowerCase();
	const base = lemma.trim().toLowerCase();
	if (!word || !base) return false;
	if (word === base) return true;
	if (forms.some((form) => form.trim().toLowerCase() === word)) return true;
	return baseFormCandidates(word).includes(base);
}
