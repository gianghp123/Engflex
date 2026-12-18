import type {
	VocabularyDetails,
	VocabularyItem,
	WordDraft,
} from "@engflex/contracts";
import {
	MaxUserWords,
	TranslateTextMaxLength,
	WordDraftSourceDictionary,
} from "@engflex/contracts";
import { useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { ChevronDown, Search } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import { APP_ROUTES } from "#/app/app-route";
import { AudioButton } from "#/components/common/audio-button";
import { CefrBadge } from "#/components/common/cefr-badge";
import { CopyButton } from "#/components/common/copy-button";
import { SubmitButton } from "#/components/common/submit-button";
import { Button } from "#/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "#/components/ui/tabs";
import { Textarea } from "#/components/ui/textarea";
import {
	hasLookupContent,
	type LookupMode,
	lookupModeFor,
	translationAvailable,
	translationOverLimit,
} from "#/features/lookup/lookup";
import {
	type TranslationRequest,
	useLookupTranslation,
} from "#/features/lookup/queries";
import { cleanTerm, isTermCandidate } from "#/features/selection/selection";
import { useVoicedSpan } from "#/features/vocabulary/articulation/use-voiced-span";
import { vocabAudioSrc } from "#/features/vocabulary/audio";
import { AddWordDialog } from "#/features/vocabulary/components/add-word-dialog";
import { ArticulationPlate } from "#/features/vocabulary/components/articulation-plate";
import { DefinitionLanguageToggle } from "#/features/vocabulary/components/definition-language-toggle";
import { FormOfCard } from "#/features/vocabulary/components/form-of-card";
import { POS_LABELS } from "#/features/vocabulary/components/pos-label";
import {
	pickDefinition,
	useDefinitionLanguage,
} from "#/features/vocabulary/definition-language";
import {
	lookupVocabularyOptions,
	useAddVocabularyWord,
	useGenerateWordDraft,
	useLookupVocabulary,
	useSaveUserVocabulary,
	useUnsaveUserVocabulary,
	useVocabularyIPA,
	useVocabularySearch,
	vocabularySearchOptions,
} from "#/features/vocabulary/queries";
import { ensureVocabularyAudio } from "#/features/vocabulary/service";
import { useExplanationLanguageValue } from "#/hooks/use-explanation-language";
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
 * The app's one lookup surface: a word's dictionary entry or a translation of
 * a passage, with one input and explicit mode tabs. Shapes route the default
 * mode; translation only runs on explicit submit/tab click (or the one-time
 * sentence-selection request, driven by `autoTranslate`).
 */
export function LookupPanel({
	initialText,
	initialContext,
	storedTranslation,
	autoTranslate = false,
	onSettled,
}: {
	initialText?: string;
	initialContext?: string;
	/** Stored Vietnamese translation for initialText; bypasses the LLM. */
	storedTranslation?: string;
	/** Open on Translate and request it once (sentence selection). */
	autoTranslate?: boolean;
	onSettled?: () => void;
}) {
	const targetLanguage = useExplanationLanguageValue();
	const canTranslate = translationAvailable(targetLanguage);
	const [text, setText] = useState(initialText ?? "");
	const [debouncedText, setDebouncedText] = useState(
		(initialText ?? "").trim(),
	);
	const [pinnedMode, setPinnedMode] = useState<LookupMode | null>(null);
	const [fellBack, setFellBack] = useState(false);
	const [requested, setRequested] = useState<TranslationRequest | null>(() => {
		const value = (initialText ?? "").trim();
		if (!autoTranslate || !value || storedTranslation) return null;
		if (lookupModeFor(value) !== "translate" || !canTranslate) return null;
		if (translationOverLimit(value) || !hasLookupContent(value)) return null;
		return { text: value, language: targetLanguage };
	});
	const [playId, setPlayId] = useState(0);
	const [recents, setRecents] = useState<string[]>([]);
	const [draft, setDraft] = useState<WordDraft | null>(null);
	const [error, setError] = useState<string | null>(null);
	const [createOpen, setCreateOpen] = useState(false);
	const definitionLanguage = useDefinitionLanguage();
	const queryClient = useQueryClient();

	const trimmedText = text.trim();
	const mode = pinnedMode ?? lookupModeFor(trimmedText);
	const normalizedTerm = cleanTerm(debouncedText);
	const dictionaryTerm =
		lookupModeFor(debouncedText) === "dictionary" &&
		isTermCandidate(normalizedTerm)
			? normalizedTerm
			: null;
	const stored =
		storedTranslation && trimmedText === (initialText ?? "").trim()
			? storedTranslation
			: null;
	const translation = useLookupTranslation(requested);
	const requestMatches =
		requested?.text === trimmedText && requested.language === targetLanguage;
	const translationResult =
		stored ?? (requestMatches ? translation.data?.translation : undefined);
	const translationPending = requestMatches && translation.isPending;
	const translationFailed = requestMatches && translation.isError;
	const translationRateLimited =
		translationFailed &&
		translation.error instanceof ApiError &&
		translation.error.status === 429;
	const overLimit = translationOverLimit(trimmedText);

	const lookup = useLookupVocabulary(dictionaryTerm);
	const search = useVocabularySearch(dictionaryTerm ?? "");
	const item = lookup.data?.item;
	const storedIPA =
		item?.details?.ipa || item?.details?.pronunciations?.[0] || "";
	const ipaQuery = useVocabularyIPA(
		dictionaryTerm,
		!!dictionaryTerm && !storedIPA,
	);
	const ipa = storedIPA || ipaQuery.data?.ipa || "";
	const span = useVoicedSpan(item ? vocabAudioSrc(item) : undefined);

	const save = useSaveUserVocabulary();
	const unsave = useUnsaveUserVocabulary();
	const addWord = useAddVocabularyWord();
	const generate = useGenerateWordDraft();

	const lastInitialText = useRef(initialText);
	useEffect(() => {
		if (lastInitialText.current === initialText) return;
		lastInitialText.current = initialText;
		setText(initialText ?? "");
		setDebouncedText((initialText ?? "").trim());
		setPinnedMode(null);
		setFellBack(false);
		setRequested(null);
		setDraft(null);
		setError(null);
	}, [initialText]);

	useEffect(() => {
		setRecents(readRecents());
	}, []);

	// Timer outside React; this is the debounce, not state mirroring.
	useEffect(() => {
		const id = window.setTimeout(() => setDebouncedText(text.trim()), 250);
		return () => window.clearTimeout(id);
	}, [text]);

	const itemId = item?.id;
	useEffect(() => {
		if (!itemId) return;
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
	}, [debouncedText]);

	const limitError = () =>
		m["vocabulary.addWord.limitReached"]({ max: MaxUserWords });

	function changeText(value: string) {
		setText(value);
		setPinnedMode(null);
		setFellBack(false);
		setRequested(null);
		setDraft(null);
		setError(null);
	}

	function pickText(value: string) {
		setText(value);
		setDebouncedText(value);
		setPinnedMode("dictionary");
		setFellBack(false);
		setRequested(null);
		setDraft(null);
		setError(null);
	}

	function changeMode(next: LookupMode) {
		if (next === "translate" && !canTranslate) return;
		setPinnedMode(next);
		if (next === "translate") {
			requestTranslation(text, false);
			return;
		}
		setDebouncedText(text.trim());
	}

	function requestTranslation(raw: string, fallback: boolean) {
		const value = raw.trim();
		if (!value || !canTranslate || translationOverLimit(value)) return;
		if (!hasLookupContent(value)) return;
		if (stored) return;
		if (requested?.text === value && requested.language === targetLanguage) {
			setFellBack(fallback);
			if (translation.isError) void translation.refetch();
			return;
		}
		setFellBack(fallback);
		setRequested({ text: value, language: targetLanguage });
	}

	async function submit() {
		const value = text.trim();
		if (!value || !hasLookupContent(value)) return;
		if (lookupModeFor(value) === "translate" || mode === "translate") {
			requestTranslation(value, false);
			return;
		}
		setDebouncedText(value);
		try {
			const key = cleanTerm(value);
			const hit = await queryClient.fetchQuery(lookupVocabularyOptions(key));
			if (hit.item) return;
			const suggestions = await queryClient.fetchQuery(
				vocabularySearchOptions(key),
			);
			const first = suggestions.items[0];
			if (first && first.term.toLowerCase() !== key.toLowerCase()) {
				pickText(first.term);
				return;
			}
		} catch {
			return;
		}
		if (!canTranslate) return;
		setPinnedMode("translate");
		requestTranslation(value, true);
	}

	function saveHit(hit: VocabularyItem) {
		setError(null);
		save.mutate(
			{
				itemId: hit.id,
				note: initialContext || undefined,
				encounteredForm: lookup.data?.matchedForm,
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
		const value = dictionaryTerm ?? "";
		if (!value || !isTermCandidate(value)) {
			setError(m["vocabulary.addWord.required"]());
			return;
		}
		setError(null);
		if (draft?.source === WordDraftSourceDictionary && draft.itemId) {
			save.mutate(
				{
					itemId: draft.itemId,
					note: initialContext || undefined,
					encounteredForm: draft.matchedForm || undefined,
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
			return;
		}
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

	return (
		<div className="flex flex-col">
			<div className="p-4 pb-0">
				<div className="relative">
					<Search className="pointer-events-none absolute top-2.5 left-2.5 size-4 text-muted-foreground" />
					<Textarea
						autoFocus
						rows={1}
						value={text}
						onChange={(event) => changeText(event.target.value)}
						onKeyDown={(event) => {
							if (event.key !== "Enter" || event.nativeEvent.isComposing) {
								return;
							}
							if (event.shiftKey) return;
							event.preventDefault();
							void submit();
						}}
						placeholder={m["lookup.placeholder"]()}
						aria-label={m["lookup.placeholder"]()}
						className="min-h-9 resize-none py-2 pr-10 pl-8"
					/>
				</div>
			</div>

			<Tabs
				value={mode}
				activationMode="manual"
				onValueChange={(value) => changeMode(value as LookupMode)}
				className="gap-0"
			>
				<TabsList
					variant="line"
					className="mx-4 mt-3 self-start scrollbar-none"
				>
					<TabsTrigger
						value="dictionary"
						disabled={lookupModeFor(trimmedText) !== "dictionary"}
					>
						{m["lookup.tab.dictionary"]()}
					</TabsTrigger>
					<TabsTrigger
						value="translate"
						disabled={!canTranslate}
						title={
							canTranslate ? undefined : m["lookup.translation.unavailable"]()
						}
					>
						{m["lookup.tab.translate"]()}
					</TabsTrigger>
				</TabsList>
				{!canTranslate && mode === "dictionary" ? (
					<p className="mx-4 mt-2 text-xs text-muted-foreground">
						{m["lookup.translation.unavailable"]()}
					</p>
				) : null}

				<TabsContent value="dictionary" className="flex flex-col gap-3 p-4">
					{lookup.data?.matchedForm && item ? (
						<FormOfCard
							form={lookup.data.matchedForm}
							formType={lookup.data.formType}
							item={item}
							onNavigate={() => onSettled?.()}
						/>
					) : null}

					{item ? (
						<div className="flex flex-col gap-2.5">
							<div className="flex flex-wrap items-center justify-between gap-x-2 gap-y-1.5">
								<div className="flex min-w-0 flex-wrap items-center gap-x-2">
									<h3 className="break-words text-2xl font-bold leading-tight">
										{item.term}
									</h3>
									<AudioButton
										label={m["vocabulary.lookup.hear"]()}
										src={vocabAudioSrc(item)}
										word={item.term}
										onPlay={() => setPlayId((value) => value + 1)}
										onRequestSrc={() => ensureVocabularyAudio(item.id)}
										className="shrink-0"
									/>
								</div>
								<DefinitionLanguageToggle className="ml-auto shrink-0" />
							</div>
							{ipa ? (
								<p
									className="text-sm font-bold text-muted-foreground"
									title={m["vocabulary.card.ipaSource"]()}
								>
									/{ipa}/
								</p>
							) : null}
							{item.partOfSpeech || item.cefr ? (
								<div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs font-semibold text-muted-foreground">
									{item.partOfSpeech ? (
										<span>{POS_LABELS[item.partOfSpeech]()}</span>
									) : null}
									{item.cefr ? <CefrBadge value={item.cefr} /> : null}
								</div>
							) : null}
							{(() => {
								const definition = pickDefinition(definitionLanguage, item);
								return definition ? (
									<p className="text-[15px] leading-relaxed">{definition}</p>
								) : null;
							})()}

							<ArticulationPlate
								ipa={ipa}
								playId={playId}
								delayMs={span?.delayMs}
								durationMs={span?.durationMs}
							/>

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
							{(() => {
								const longDefinition =
									definitionLanguage === "vi" && item.details?.longDefinitionVi
										? item.details.longDefinitionVi
										: item.details?.longDefinition;
								return longDefinition ? (
									<details className="group text-xs text-muted-foreground">
										<summary className="flex w-fit cursor-pointer list-none items-center gap-1 font-bold text-foreground/70 hover:text-foreground [&::-webkit-details-marker]:hidden">
											<ChevronDown className="size-3.5 transition-transform group-open:rotate-180" />
											{m["vocabulary.addWord.detailsTitle"]()}
										</summary>
										<p className="mt-1.5 whitespace-pre-line">
											{longDefinition}
										</p>
									</details>
								) : null;
							})()}
							{error ? (
								<p className="text-xs text-destructive">{error}</p>
							) : null}

							<div className="flex flex-wrap gap-2">
								{lookup.data?.saved ? (
									<>
										<span className="chip">
											{m["vocabulary.lookup.saved"]()}
										</span>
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

					{!item && dictionaryTerm && lookup.isPending ? (
						<p className="text-xs text-muted-foreground">
							{m["vocabulary.lookup.searching"]()}
						</p>
					) : null}

					{!item && dictionaryTerm && !lookup.isPending ? (
						<div className="flex flex-col gap-3">
							{lookup.isError ? (
								<p className="text-xs text-muted-foreground">
									{m["vocabulary.lookup.failed"]()}
								</p>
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
							{error ? (
								<p className="text-xs text-destructive">{error}</p>
							) : null}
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
												term: dictionaryTerm ?? "",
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

					{!dictionaryTerm ? (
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
											onClick={() => pickText(value)}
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
									onClick={() => pickText(suggestion.term)}
								>
									<span className="min-w-0 truncate">{suggestion.term}</span>
									<span className="flex shrink-0 items-center gap-1 text-[11px] text-muted-foreground">
										{suggestion.partOfSpeech
											? POS_LABELS[suggestion.partOfSpeech]()
											: null}
										{suggestion.cefr ? (
											<CefrBadge value={suggestion.cefr} />
										) : null}
									</span>
								</button>
							))}
						</div>
					) : null}
				</TabsContent>

				<TabsContent value="translate" className="flex flex-col gap-3 p-4">
					{!canTranslate ? (
						<p className="text-sm text-muted-foreground">
							{m["lookup.translation.unavailable"]()}
						</p>
					) : !trimmedText ? (
						<p className="text-sm text-muted-foreground">
							{m["lookup.translation.empty"]()}
						</p>
					) : translationResult ? (
						<>
							<p className="text-xs font-bold text-muted-foreground">
								{m["lookup.translation.title"]()}
							</p>
							{fellBack ? (
								<p className="text-xs text-muted-foreground">
									{m["lookup.translation.fallback"]()}
								</p>
							) : null}
							<p className="whitespace-pre-wrap text-sm">{translationResult}</p>
						</>
					) : overLimit ? (
						<p role="alert" className="text-sm text-destructive">
							{m["lookup.translation.tooLong"]({
								max: TranslateTextMaxLength,
							})}
						</p>
					) : translationPending ? (
						<p className="text-sm text-muted-foreground">
							{m["lookup.translation.translating"]()}
						</p>
					) : translationFailed ? (
						<p role="alert" className="text-sm text-destructive">
							{translationRateLimited
								? m["lookup.translation.rateLimited"]()
								: m["lookup.translation.failed"]()}
						</p>
					) : (
						<p className="text-sm text-muted-foreground">
							{m["lookup.translation.hint"]()}
						</p>
					)}
					<div className="flex flex-wrap justify-end gap-2">
						<CopyButton
							value={translationResult ?? ""}
							disabled={!translationResult}
						/>
						<SubmitButton
							type="button"
							size="sm"
							pending={translationPending}
							disabled={!canTranslate || !trimmedText || overLimit || !!stored}
							onClick={() => requestTranslation(trimmedText, false)}
						>
							{m["lookup.translation.action"]()}
						</SubmitButton>
						{onSettled ? (
							<Button
								type="button"
								size="sm"
								variant="outline"
								onClick={onSettled}
							>
								{m["lookup.close"]()}
							</Button>
						) : null}
					</div>
				</TabsContent>
			</Tabs>

			<AddWordDialog
				open={createOpen}
				onOpenChange={setCreateOpen}
				initialTerm={dictionaryTerm ?? cleanTerm(text)}
				initialContext={initialContext}
				initialDraft={draft ?? undefined}
			/>
		</div>
	);
}
