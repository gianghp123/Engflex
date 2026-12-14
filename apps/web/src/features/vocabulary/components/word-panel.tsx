import type {
	VocabularyDetails,
	VocabularyItem,
	WordDraft,
} from "@engflex/contracts";
import { MaxUserWords } from "@engflex/contracts";
import { Link } from "@tanstack/react-router";
import { RotateCcw, Search } from "lucide-react";
import { useEffect, useState } from "react";
import { toast } from "sonner";
import { APP_ROUTES } from "#/app/app-route";
import { AudioButton } from "#/components/common/audio-button";
import { CefrBadge } from "#/components/common/cefr-badge";
import { SubmitButton } from "#/components/common/submit-button";
import { Button } from "#/components/ui/button";
import { Input } from "#/components/ui/input";
import { isTermCandidate } from "#/features/selection/selection";
import type { SelectionSource } from "#/features/selection/types";
import { ArticulationView } from "#/features/vocabulary/articulation/articulation-view";
import { ipaPhones } from "#/features/vocabulary/articulation/poses";
import { useVoicedSpan } from "#/features/vocabulary/articulation/use-voiced-span";
import { vocabAudioSrc } from "#/features/vocabulary/audio";
import { AddWordDialog } from "#/features/vocabulary/components/add-word-dialog";
import { POS_LABELS } from "#/features/vocabulary/components/pos-label";
import {
	useAddVocabularyWord,
	useGenerateWordDraft,
	useLookupVocabulary,
	useSaveUserVocabulary,
	useUnsaveUserVocabulary,
	useVocabularyIPA,
	useVocabularySearch,
} from "#/features/vocabulary/queries";
import { ApiError } from "#/lib/api";
import { explanationLanguage } from "#/lib/language/explanation-language";
import { m } from "#/paraglide/messages";

const RECENTS_KEY = "engflex.dictionary.recent";
const RECENTS_CAP = 10;

const EMPTY_DETAILS: VocabularyDetails = {
	ipa: "",
	audioUs: "",
	audioUk: "",
	syllables: "",
	stressTip: "",
	commonSlip: "",
	longDefinition: "",
	etymology: "",
	contexts: [],
	collocations: [],
	wordForms: [],
};

function readRecents(): string[] {
	if (typeof window === "undefined") return [];
	try {
		const parsed: unknown = JSON.parse(
			window.localStorage.getItem(RECENTS_KEY) ?? "[]",
		);
		if (!Array.isArray(parsed)) return [];
		return parsed
			.filter((value): value is string => typeof value === "string")
			.slice(0, RECENTS_CAP);
	} catch {
		return [];
	}
}

function remember(term: string): string[] {
	const next = [term, ...readRecents().filter((value) => value !== term)].slice(
		0,
		RECENTS_CAP,
	);
	try {
		window.localStorage.setItem(RECENTS_KEY, JSON.stringify(next));
	} catch {
		// Storage can be unavailable (private mode); recents are optional.
	}
	return next;
}

/**
 * The one fast dictionary surface: search, recents, a hit card with audio and
 * the engclaw articulation view, or a miss that saves a stub instead of
 * inventing a definition.
 */
export function WordPanel({
	initialTerm,
	initialContext,
	source,
	onSettled,
}: {
	initialTerm?: string;
	initialContext?: string;
	source?: SelectionSource;
	onSettled?: () => void;
}) {
	const [term, setTerm] = useState(initialTerm ?? "");
	const [debouncedTerm, setDebouncedTerm] = useState(
		(initialTerm ?? "").trim(),
	);
	const [selectedPhone, setSelectedPhone] = useState<string | null>(null);
	const [playId, setPlayId] = useState(0);
	const [recents, setRecents] = useState<string[]>([]);
	const [draft, setDraft] = useState<WordDraft | null>(null);
	const [error, setError] = useState<string | null>(null);
	const [createOpen, setCreateOpen] = useState(false);

	const lookup = useLookupVocabulary(debouncedTerm || null);
	const search = useVocabularySearch(debouncedTerm);
	const item = lookup.data?.item;
	const storedIPA =
		item?.details?.ipa || item?.details?.pronunciations?.[0] || "";
	const ipaQuery = useVocabularyIPA(
		debouncedTerm || null,
		isTermCandidate(debouncedTerm) && !storedIPA,
	);
	const ipa = storedIPA || ipaQuery.data?.ipa || "";
	const phones = ipa ? ipaPhones(ipa) : [];
	const span = useVoicedSpan(item ? vocabAudioSrc(item) : undefined);

	const save = useSaveUserVocabulary();
	const unsave = useUnsaveUserVocabulary();
	const addWord = useAddVocabularyWord();
	const generate = useGenerateWordDraft();

	useEffect(() => {
		setTerm(initialTerm ?? "");
		setDebouncedTerm((initialTerm ?? "").trim());
		setSelectedPhone(null);
		setDraft(null);
	}, [initialTerm]);

	useEffect(() => {
		setRecents(readRecents());
	}, []);

	// Timer outside React; this is the debounce, not state mirroring.
	useEffect(() => {
		const id = window.setTimeout(() => setDebouncedTerm(term.trim()), 250);
		return () => window.clearTimeout(id);
	}, [term]);

	const itemId = item?.id;
	useEffect(() => {
		if (!itemId) return;
		setSelectedPhone(null);
		setDraft(null);
		setError(null);
	}, [itemId]);

	useEffect(() => {
		if (!item?.term) return;
		setRecents(remember(item.term));
	}, [item?.term]);

	// A new search must not inherit the previous term's generated draft/error.
	// biome-ignore lint/correctness/useExhaustiveDependencies: reset on term change only
	useEffect(() => {
		setDraft(null);
		setError(null);
	}, [debouncedTerm]);

	const limitError = () =>
		m["vocabulary.addWord.limitReached"]({ max: MaxUserWords });

	function saveHit(hit: VocabularyItem) {
		setError(null);
		save.mutate(
			{
				itemId: hit.id,
				sourceType: source?.type ?? "manual",
				sourceId: source?.id,
				note: initialContext || undefined,
			},
			{
				onSuccess: () => {
					toast.success(m["vocabulary.lookup.savedToast"]());
					onSettled?.();
				},
				onError: (err) => {
					if (err instanceof ApiError && err.status === 422) {
						setError(limitError());
						return;
					}
					toast.error(m["common.toast.error"]());
				},
			},
		);
	}

	function saveStub() {
		const value = debouncedTerm;
		if (!value || !isTermCandidate(value)) {
			setError(m["vocabulary.addWord.required"]());
			return;
		}
		setError(null);
		const details =
			draft?.details ?? (ipa ? { ...EMPTY_DETAILS, ipa } : undefined);
		addWord.mutate(
			{
				term: value,
				definition: draft?.definition ?? "",
				cefr: draft?.cefr ?? "B1",
				partOfSpeech: draft?.partOfSpeech || undefined,
				context: initialContext ?? "",
				details,
				sourceType: source?.type ?? "manual",
				sourceId: source?.id,
			},
			{
				onSuccess: () => {
					toast.success(
						draft
							? m["vocabulary.lookup.savedToast"]()
							: m["vocabulary.lookup.stubSavedToast"](),
					);
					onSettled?.();
				},
				onError: (err) => {
					if (err instanceof ApiError && err.status === 422) {
						setError(limitError());
						return;
					}
					toast.error(m["common.toast.error"]());
				},
			},
		);
	}

	function pickRecent(value: string) {
		setTerm(value);
		setDebouncedTerm(value);
	}

	const keyedPhones = phones.map((phone, index) => ({
		phone,
		key: `${phone}-${index}`,
	}));
	const viewPhones = selectedPhone ? [selectedPhone] : phones;
	const holdPhones = selectedPhone ? [selectedPhone] : undefined;

	return (
		<div className="flex flex-col gap-3 p-4">
			<div className="relative">
				<Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
				<Input
					autoFocus
					value={term}
					onChange={(event) => setTerm(event.target.value)}
					onKeyDown={(event) => {
						if (event.key !== "Enter") return;
						event.preventDefault();
						const first = search.data?.items[0];
						if (first) pickRecent(first.term);
						else setDebouncedTerm(term.trim());
					}}
					placeholder={m["vocabulary.lookup.placeholder"]()}
					aria-label={m["vocabulary.lookup.placeholder"]()}
					className="pr-10 pl-8"
				/>
			</div>

			{lookup.data?.matchedForm ? (
				<p className="text-xs text-muted-foreground">
					{m["vocabulary.lookup.fromForm"]({
						term: lookup.data.matchedForm,
					})}
				</p>
			) : null}

			{item ? (
				<div className="flex flex-col gap-3">
					<div className="flex flex-wrap items-baseline gap-2">
						<h3 className="text-lg font-bold">{item.term}</h3>
						{item.partOfSpeech ? (
							<span className="text-xs text-muted-foreground">
								{POS_LABELS[item.partOfSpeech]()}
							</span>
						) : null}
						<CefrBadge value={item.cefr} />
					</div>
					{ipa ? (
						<p className="font-mono text-xs text-muted-foreground">/{ipa}/</p>
					) : null}
					{item.definition ? (
						<p className="text-sm">{item.definition}</p>
					) : null}

					<div className="flex flex-wrap items-center gap-2">
						<AudioButton
							label={m["vocabulary.lookup.hear"]()}
							src={vocabAudioSrc(item)}
							word={item.term}
							onPlay={() => setPlayId((value) => value + 1)}
						/>
						<ArticulationView
							phones={viewPhones}
							playId={playId}
							delayMs={span?.delayMs}
							durationMs={span?.durationMs}
							holdPhones={holdPhones}
						/>
					</div>

					{phones.length > 0 ? (
						<div className="flex flex-wrap items-center gap-1">
							<span className="mr-1 text-[11px] font-bold text-muted-foreground">
								{m["vocabulary.lookup.soundChips"]()}
							</span>
							{keyedPhones.map(({ phone, key }) => (
								<button
									key={key}
									type="button"
									className={
										selectedPhone === phone
											? "chip bg-primary text-primary-foreground"
											: "chip hover:bg-muted"
									}
									aria-pressed={selectedPhone === phone}
									onClick={() =>
										setSelectedPhone((current) =>
											current === phone ? null : phone,
										)
									}
								>
									{phone}
								</button>
							))}
						</div>
					) : null}

					{item.details?.synonyms?.length ? (
						<p className="text-xs text-muted-foreground">
							{m["vocabulary.lookup.synonyms"]()}:{" "}
							{item.details.synonyms.join(" · ")}
						</p>
					) : null}
					{item.details?.antonyms?.length ? (
						<p className="text-xs text-muted-foreground">
							{m["vocabulary.lookup.antonyms"]()}:{" "}
							{item.details.antonyms.join(" · ")}
						</p>
					) : null}
					{item.details?.longDefinition ? (
						<details className="text-xs text-muted-foreground">
							<summary className="cursor-pointer">
								{m["vocabulary.addWord.detailsTitle"]()}
							</summary>
							<p className="mt-1 whitespace-pre-line">
								{item.details.longDefinition}
							</p>
						</details>
					) : null}
					{error ? <p className="text-xs text-destructive">{error}</p> : null}

					<div className="flex flex-wrap gap-2">
						{lookup.data?.saved ? (
							<>
								<span className="chip">{m["vocabulary.lookup.saved"]()}</span>
								<Link
									to={APP_ROUTES.VOCABULARY.DETAIL}
									params={{ itemId: item.id }}
									className="text-sm font-bold text-primary underline-offset-4 hover:underline"
									onClick={() => onSettled?.()}
								>
									{m["vocabulary.lookup.open"]()}
								</Link>
								<SubmitButton
									type="button"
									size="sm"
									variant="ghost"
									pending={unsave.isPending}
									onClick={() =>
										unsave.mutate(item.id, {
											onSuccess: () => onSettled?.(),
											onError: () => toast.error(m["common.toast.error"]()),
										})
									}
								>
									{m["vocabulary.lookup.remove"]()}
								</SubmitButton>
							</>
						) : (
							<SubmitButton
								type="button"
								size="sm"
								pending={save.isPending}
								onClick={() => saveHit(item)}
							>
								{m["vocabulary.lookup.save"]()}
							</SubmitButton>
						)}
					</div>
				</div>
			) : null}

			{!item && debouncedTerm && lookup.isPending ? (
				<p className="text-xs text-muted-foreground">
					{m["vocabulary.lookup.searching"]()}
				</p>
			) : null}

			{!item && debouncedTerm && !lookup.isPending ? (
				<div className="flex flex-col gap-3">
					{lookup.isError ? (
						<p className="text-xs text-muted-foreground">
							{m["selection.lookupFailed"]()}
						</p>
					) : null}
					{ipa ? (
						<>
							<p className="font-mono text-xs text-muted-foreground">/{ipa}/</p>
							<div className="flex flex-wrap items-center gap-2">
								<Button
									type="button"
									size="icon-sm"
									variant="ghost"
									aria-label={m["vocabulary.lookup.replay"]()}
									onClick={() => setPlayId((value) => value + 1)}
								>
									<RotateCcw />
								</Button>
								<ArticulationView phones={ipaPhones(ipa)} playId={playId} />
							</div>
						</>
					) : null}
					<p className="text-sm font-bold">
						{m["vocabulary.lookup.noResults"]()}
					</p>
					{draft ? (
						<div className="rounded-xl border border-border bg-muted/40 p-3 text-xs">
							<p className="font-bold">{draft.definition}</p>
							<p className="mt-1 text-muted-foreground">
								{draft.cefr} ·{" "}
								{POS_LABELS[
									draft.partOfSpeech as keyof typeof POS_LABELS
								]?.() ?? draft.partOfSpeech}
							</p>
							{draft.details?.longDefinition ? (
								<p className="mt-2 whitespace-pre-line">
									{draft.details.longDefinition}
								</p>
							) : null}
						</div>
					) : null}
					{error ? <p className="text-xs text-destructive">{error}</p> : null}
					<div className="flex flex-wrap gap-2">
						<SubmitButton
							type="button"
							size="sm"
							pending={addWord.isPending}
							disabled={lookup.isError}
							onClick={saveStub}
						>
							{m["vocabulary.lookup.saveAsMyWord"]()}
						</SubmitButton>
						<Button
							type="button"
							size="sm"
							variant="outline"
							disabled={lookup.isError}
							onClick={() => setCreateOpen(true)}
						>
							{m["vocabulary.lookup.createOwn"]()}
						</Button>
						<SubmitButton
							type="button"
							size="sm"
							variant="ghost"
							pending={generate.isPending}
							disabled={lookup.isError}
							onClick={() => {
								setError(null);
								generate.mutate(
									{
										term: debouncedTerm,
										context: initialContext ?? "",
										language: explanationLanguage(),
									},
									{
										onSuccess: (value) => setDraft(value),
										onError: () =>
											setError(m["vocabulary.addWord.generateFailed"]()),
									},
								);
							}}
						>
							{m["vocabulary.lookup.generate"]()}
						</SubmitButton>
					</div>
				</div>
			) : null}

			{!debouncedTerm ? (
				<div className="flex flex-col gap-2">
					<p className="text-[11px] font-bold text-muted-foreground">
						{m["vocabulary.lookup.recents"]()}
					</p>
					{recents.length ? (
						<div className="flex flex-wrap gap-1">
							{recents.map((value) => (
								<button
									key={value}
									type="button"
									className="chip hover:bg-muted"
									onClick={() => pickRecent(value)}
								>
									{value}
								</button>
							))}
						</div>
					) : (
						<p className="text-xs text-muted-foreground">
							{m["vocabulary.lookup.recentsEmpty"]()}
						</p>
					)}
				</div>
			) : null}

			{!item && search.data?.items.length ? (
				<div className="flex flex-col gap-1">
					{search.data.items.map((suggestion) => (
						<button
							key={suggestion.id}
							type="button"
							className="flex items-center justify-between gap-2 rounded-md px-2 py-1 text-left text-sm hover:bg-muted"
							onClick={() => pickRecent(suggestion.term)}
						>
							<span className="min-w-0 truncate">{suggestion.term}</span>
							<span className="flex shrink-0 items-center gap-1 text-[11px] text-muted-foreground">
								{suggestion.partOfSpeech
									? POS_LABELS[suggestion.partOfSpeech]()
									: null}
								<CefrBadge value={suggestion.cefr} />
							</span>
						</button>
					))}
				</div>
			) : null}

			<AddWordDialog
				open={createOpen}
				onOpenChange={setCreateOpen}
				initialTerm={term.trim()}
				initialContext={initialContext}
				initialDraft={draft ?? undefined}
				source={source}
			/>
		</div>
	);
}
