import type {
	CEFR,
	VocabularyDetails,
	VocabularyItem,
	VocabularyPartOfSpeech,
	WordDraft,
} from "@engflex/contracts";
import {
	CEFR_VALUES,
	MaxUserWords,
	VOCABULARY_PART_OF_SPEECH_VALUES,
	WordDraftSourceDictionary,
} from "@engflex/contracts";
import { useQueryClient } from "@tanstack/react-query";
import { ChevronDown, Plus, Sparkles } from "lucide-react";
import { useEffect, useState } from "react";
import { toast } from "sonner";
import { SubmitButton } from "#/components/common/submit-button";
import { Button } from "#/components/ui/button";
import {
	Collapsible,
	CollapsibleContent,
	CollapsibleTrigger,
} from "#/components/ui/collapsible";
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogFooter,
	DialogHeader,
	DialogTitle,
} from "#/components/ui/dialog";
import {
	Field,
	FieldError,
	FieldGroup,
	FieldLabel,
} from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "#/components/ui/select";
import { Textarea } from "#/components/ui/textarea";
import { isTermCandidate } from "#/features/selection/selection";
import { POS_LABELS } from "#/features/vocabulary/components/pos-label";
import {
	lookupVocabularyOptions,
	useAddVocabularyWord,
	useGenerateWordDraft,
	useSaveUserVocabulary,
	useVocabularyIPA,
} from "#/features/vocabulary/queries";
import { ApiError } from "#/lib/api";
import { enumOptions } from "#/lib/enum-options";
import { explanationLanguage } from "#/lib/language/explanation-language";
import { m } from "#/paraglide/messages";

const CEFR_OPTIONS = enumOptions(CEFR_VALUES);
const POS_OPTIONS = enumOptions(VOCABULARY_PART_OF_SPEECH_VALUES, POS_LABELS);

const EMPTY_FORM = {
	cefr: "" as CEFR | "",
	partOfSpeech: "" as VocabularyPartOfSpeech | "",
	definition: "",
	details: null as VocabularyDetails | null,
};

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

type DictionaryDraft = {
	itemId: string;
	matchedForm?: string;
};

function isVietnameseExplanation(): boolean {
	const language = explanationLanguage().toLowerCase();
	return language === "vi" || language.startsWith("vi-");
}

function normalizeDetails(details: VocabularyDetails): VocabularyDetails {
	return {
		...details,
		contexts: details.contexts ?? [],
		collocations: details.collocations ?? [],
		wordForms: details.wordForms ?? [],
	};
}

function formFromDictionaryItem(item: VocabularyItem) {
	const vietnamese = isVietnameseExplanation();
	const details = normalizeDetails(item.details ?? EMPTY_DETAILS);
	return {
		cefr: (item.cefr ?? "") as CEFR | "",
		partOfSpeech: (item.partOfSpeech ?? "") as VocabularyPartOfSpeech | "",
		definition:
			vietnamese && item.definitionVi ? item.definitionVi : item.definition,
		details: {
			...details,
			longDefinition:
				vietnamese && details.longDefinitionVi
					? details.longDefinitionVi
					: details.longDefinition,
		},
	};
}

/** Mirrors the generate endpoint's usable-dictionary rule: a stub or
 * definition-less entry is a miss and must stay an editable custom draft. */
function isUsableDictionaryItem(item: VocabularyItem): boolean {
	if (item.details?.stub) return false;
	const definition =
		isVietnameseExplanation() && item.definitionVi
			? item.definitionVi
			: item.definition;
	return Boolean((definition ?? "").trim());
}

/**
 * The explicit create form, reached from the vocabulary hub or the dictionary
 * panel's "Create my own word". Generate asks the API for a draft: a usable
 * shared dictionary entry fills the form read-only (and saves by enrolling
 * that entry plus a personal note), while an unknown term gets an editable
 * LLM draft saved as a custom word.
 */
export function AddWordDialog({
	open: controlledOpen,
	onOpenChange,
	initialTerm,
	initialContext,
	initialDraft,
}: {
	open?: boolean;
	onOpenChange?: (open: boolean) => void;
	initialTerm?: string;
	initialContext?: string;
	initialDraft?: WordDraft;
}) {
	const [selfOpen, setSelfOpen] = useState(false);
	const controlled = controlledOpen !== undefined;
	const open = controlledOpen ?? selfOpen;
	const setOpen = onOpenChange ?? setSelfOpen;

	const queryClient = useQueryClient();
	const [term, setTerm] = useState(initialTerm ?? "");
	const [debouncedTerm, setDebouncedTerm] = useState(initialTerm ?? "");
	const [form, setForm] = useState(EMPTY_FORM);
	const [dictionaryDraft, setDictionaryDraft] =
		useState<DictionaryDraft | null>(null);
	const [note, setNote] = useState("");
	const [error, setError] = useState<string | null>(null);
	const [checking, setChecking] = useState(false);
	// The dialog is mounted eagerly by LookupPanel; re-seed it when the caller
	// opens it for a new term instead of keeping the first render's value.
	useEffect(() => {
		if (!open) return;
		setTerm(initialTerm ?? "");
		setDebouncedTerm((initialTerm ?? "").trim());
		setForm(
			initialDraft
				? {
						cefr: initialDraft.cefr as CEFR,
						partOfSpeech: (initialDraft.partOfSpeech || "") as
							| VocabularyPartOfSpeech
							| "",
						definition: initialDraft.definition,
						details: initialDraft.details,
					}
				: EMPTY_FORM,
		);
		setDictionaryDraft(
			initialDraft?.source === WordDraftSourceDictionary && initialDraft.itemId
				? {
						itemId: initialDraft.itemId,
						matchedForm: initialDraft.matchedForm,
					}
				: null,
		);
		setNote(initialContext ?? "");
		setError(null);
	}, [initialContext, initialDraft, initialTerm, open]);

	const generate = useGenerateWordDraft();
	const addWord = useAddVocabularyWord();
	const saveWord = useSaveUserVocabulary();

	// A timer is outside React; this is the debounce, not state mirroring.
	useEffect(() => {
		const id = window.setTimeout(() => setDebouncedTerm(term.trim()), 350);
		return () => window.clearTimeout(id);
	}, [term]);

	const ipaQuery = useVocabularyIPA(
		debouncedTerm.trim() || null,
		open && isTermCandidate(debouncedTerm),
	);
	const ipa = ipaQuery.data?.ipa || "";

	function detailsWithIPA(): VocabularyDetails {
		return {
			...(form.details ?? EMPTY_DETAILS),
			ipa: ipa || form.details?.ipa || "",
		};
	}

	function close() {
		setOpen(false);
		setTerm("");
		setDebouncedTerm("");
		setForm(EMPTY_FORM);
		setDictionaryDraft(null);
		setNote("");
		setError(null);
	}

	function changeTerm(value: string) {
		setTerm(value);
		setError(null);
		if (dictionaryDraft) {
			setDictionaryDraft(null);
			setForm(EMPTY_FORM);
			setNote("");
		}
	}

	function applyDictionaryItem(item: VocabularyItem, matchedForm?: string) {
		setForm(formFromDictionaryItem(item));
		setDictionaryDraft({ itemId: item.id, matchedForm });
		setNote((current) => current || (initialContext ?? ""));
		setError(null);
	}

	function generateDraft() {
		const value = term.trim();
		if (!value) return;
		setError(null);
		generate.mutate(
			{
				term: value,
				context: initialContext ?? "",
				language: explanationLanguage(),
			},
			{
				onSuccess: (draft) => {
					const fromDictionary =
						draft.source === WordDraftSourceDictionary && Boolean(draft.itemId);
					setForm((current) =>
						fromDictionary
							? {
									cefr: (draft.cefr || "") as CEFR | "",
									partOfSpeech: (draft.partOfSpeech || "") as
										| VocabularyPartOfSpeech
										| "",
									definition: draft.definition,
									details: normalizeDetails(draft.details),
								}
							: {
									...current,
									definition: draft.definition,
									cefr: draft.cefr as CEFR,
									partOfSpeech: (draft.partOfSpeech ||
										current.partOfSpeech) as VocabularyPartOfSpeech,
									details: normalizeDetails(draft.details),
								},
					);
					if (fromDictionary && draft.itemId) {
						setDictionaryDraft({
							itemId: draft.itemId,
							matchedForm: draft.matchedForm,
						});
						setNote((current) => current || (initialContext ?? ""));
					} else {
						setDictionaryDraft(null);
					}
				},
				onError: () => setError(m["vocabulary.addWord.generateFailed"]()),
			},
		);
	}

	function saveDictionaryWord() {
		if (!dictionaryDraft) return;
		const trimmedNote = note.trim();
		saveWord.mutate(
			{
				itemId: dictionaryDraft.itemId,
				note: trimmedNote || undefined,
				encounteredForm: dictionaryDraft.matchedForm || undefined,
			},
			{
				onSuccess: () => {
					toast.success(m["vocabulary.lookup.savedToast"]());
					close();
				},
				onError: (err) => {
					if (err instanceof ApiError && err.status === 422) {
						setError(
							m["vocabulary.addWord.limitReached"]({ max: MaxUserWords }),
						);
						return;
					}
					toast.error(m["vocabulary.addWord.failed"]());
				},
			},
		);
	}

	async function submit() {
		const value = term.trim();
		if (!value) {
			setError(m["vocabulary.addWord.required"]());
			return;
		}
		if (dictionaryDraft) {
			saveDictionaryWord();
			return;
		}
		// Check the shared dictionary before saving content: an existing
		// entry switches the form to its read-only dictionary values and
		// lets the learner add a note, instead of discarding a custom draft.
		setChecking(true);
		let existingItem: VocabularyItem | null = null;
		let matchedForm: string | undefined;
		try {
			const existing = await queryClient.fetchQuery(
				lookupVocabularyOptions(value),
			);
			existingItem = existing.item ?? null;
			matchedForm = existing.matchedForm;
		} catch {
			toast.error(m["common.toast.error"]());
			return;
		} finally {
			setChecking(false);
		}
		if (existingItem && isUsableDictionaryItem(existingItem)) {
			applyDictionaryItem(existingItem, matchedForm);
			return;
		}
		const definition = form.definition.trim();
		if (!definition || !form.cefr) {
			setError(m["vocabulary.addWord.required"]());
			return;
		}
		setError(null);
		addWord.mutate(
			{
				term: value,
				definition,
				cefr: form.cefr,
				partOfSpeech: form.partOfSpeech || undefined,
				context: initialContext ?? "",
				details: detailsWithIPA(),
			},
			{
				onSuccess: () => {
					toast.success(m["common.toast.addedToVocabulary"]());
					close();
				},
				onError: (err) => {
					if (err instanceof ApiError && err.status === 422) {
						setError(
							m["vocabulary.addWord.limitReached"]({ max: MaxUserWords }),
						);
						return;
					}
					toast.error(m["vocabulary.addWord.failed"]());
				},
			},
		);
	}

	return (
		<>
			{controlled ? null : (
				<Button
					type="button"
					className="btn btn-primary"
					onClick={() => setOpen(true)}
				>
					<Plus data-icon="inline-start" />
					{m["vocabulary.addWord.button"]()}
				</Button>
			)}
			<Dialog
				open={open}
				onOpenChange={(next) => {
					if (next) setOpen(true);
					else close();
				}}
			>
				<DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto">
					<DialogHeader>
						<DialogTitle>{m["vocabulary.addWord.title"]()}</DialogTitle>
						<DialogDescription>
							{m["vocabulary.addWord.description"]()}
						</DialogDescription>
					</DialogHeader>

					<FieldGroup>
						<Field data-invalid={Boolean(error)}>
							<FieldLabel htmlFor="word-term">
								{m["vocabulary.addWord.termLabel"]()}
							</FieldLabel>
							<Input
								id="word-term"
								value={term}
								onChange={(event) => changeTerm(event.target.value)}
							/>
						</Field>
						<IpaLine ipa={ipa} />
						<div className="grid gap-3 sm:grid-cols-2">
							<Field>
								<FieldLabel>{m["vocabulary.addWord.cefrLabel"]()}</FieldLabel>
								<Select
									value={form.cefr}
									disabled={Boolean(dictionaryDraft)}
									onValueChange={(value) =>
										setForm((current) => ({
											...current,
											cefr: value as CEFR,
										}))
									}
								>
									<SelectTrigger className="w-full">
										<SelectValue
											placeholder={m["vocabulary.addWord.cefrPlaceholder"]()}
										/>
									</SelectTrigger>
									<SelectContent>
										{CEFR_OPTIONS.map((option) => (
											<SelectItem key={option.value} value={option.value}>
												{option.label()}
											</SelectItem>
										))}
									</SelectContent>
								</Select>
							</Field>
							<Field>
								<FieldLabel>{m["vocabulary.addWord.posLabel"]()}</FieldLabel>
								<Select
									value={form.partOfSpeech || "none"}
									disabled={Boolean(dictionaryDraft)}
									onValueChange={(value) =>
										setForm((current) => ({
											...current,
											partOfSpeech:
												value === "none"
													? ""
													: (value as VocabularyPartOfSpeech),
										}))
									}
								>
									<SelectTrigger className="w-full">
										<SelectValue />
									</SelectTrigger>
									<SelectContent>
										<SelectItem value="none">—</SelectItem>
										{POS_OPTIONS.map((option) => (
											<SelectItem key={option.value} value={option.value}>
												{option.label()}
											</SelectItem>
										))}
									</SelectContent>
								</Select>
							</Field>
						</div>
						<Field data-invalid={Boolean(error)}>
							<FieldLabel htmlFor="word-definition">
								{m["vocabulary.addWord.definitionLabel"]()}
							</FieldLabel>
							<Textarea
								id="word-definition"
								rows={2}
								readOnly={Boolean(dictionaryDraft)}
								value={form.definition}
								onChange={(event) =>
									setForm((current) => ({
										...current,
										definition: event.target.value,
									}))
								}
							/>
						</Field>
						{dictionaryDraft ? (
							<>
								<p className="text-xs text-muted-foreground">
									{m["vocabulary.addWord.fromDictionary"]()}
								</p>
								<Field>
									<FieldLabel htmlFor="word-note">
										{m["vocabulary.addWord.noteLabel"]()}
									</FieldLabel>
									<Textarea
										id="word-note"
										rows={2}
										placeholder={m["vocabulary.addWord.notePlaceholder"]()}
										value={note}
										onChange={(event) => setNote(event.target.value)}
									/>
								</Field>
							</>
						) : (
							<div className="flex items-start justify-between gap-3">
								<SubmitButton
									type="button"
									size="sm"
									variant="outline"
									pending={generate.isPending}
									disabled={!term.trim()}
									onClick={generateDraft}
								>
									<Sparkles data-icon="inline-start" />
									{m["vocabulary.addWord.generate"]()}
								</SubmitButton>
							</div>
						)}
						{form.details ? (
							<DetailsPreview details={detailsWithIPA()} />
						) : null}
						{error ? <FieldError>{error}</FieldError> : null}
					</FieldGroup>
					<DialogFooter>
						<Button type="button" variant="ghost" onClick={close}>
							{m["common.actions.cancel"]()}
						</Button>
						<SubmitButton
							type="button"
							pending={addWord.isPending || saveWord.isPending || checking}
							onClick={submit}
						>
							{m["vocabulary.addWord.save"]()}
						</SubmitButton>
					</DialogFooter>
				</DialogContent>
			</Dialog>
		</>
	);
}

function IpaLine({ ipa }: { ipa: string }) {
	if (!ipa) return null;
	return (
		<p
			className="font-mono text-xs text-muted-foreground"
			title={m["vocabulary.card.ipaSource"]()}
		>
			<span className="font-sans font-bold">
				{m["vocabulary.addWord.ipaLabel"]()}
			</span>{" "}
			/{ipa}/
		</p>
	);
}

function DetailsPreview({ details }: { details: VocabularyDetails }) {
	return (
		<Collapsible>
			<CollapsibleTrigger asChild>
				<Button
					type="button"
					variant="ghost"
					size="sm"
					className="w-fit px-1 text-muted-foreground"
				>
					<ChevronDown data-icon="inline-end" />
					{m["vocabulary.addWord.detailsTitle"]()}
				</Button>
			</CollapsibleTrigger>
			<CollapsibleContent className="flex flex-col gap-2 rounded-xl border border-border bg-muted/40 p-3 text-xs">
				{details.ipa ? (
					<p>
						<span className="font-bold">
							{m["vocabulary.addWord.ipaLabel"]()}
						</span>{" "}
						/{details.ipa}/
					</p>
				) : null}
				{details.syllables ? (
					<p>
						<span className="font-bold">
							{m["vocabulary.detail.syllables"]()}
						</span>{" "}
						{details.syllables}
					</p>
				) : null}
				{details.stressTip ? (
					<p>
						<span className="font-bold">
							{m["vocabulary.detail.stressTip"]()}
						</span>{" "}
						{details.stressTip}
					</p>
				) : null}
				{details.commonSlip ? (
					<p>
						<span className="font-bold">
							{m["vocabulary.detail.commonSlip"]()}
						</span>
						{details.commonSlip}
					</p>
				) : null}
				{details.longDefinition ? <p>{details.longDefinition}</p> : null}
				{details.etymology ? (
					<p>
						<span className="font-bold">{m["vocabulary.detail.origin"]()}</span>{" "}
						{details.etymology}
					</p>
				) : null}
				{details.contexts.length > 0 ? (
					<p>
						<span className="font-bold">
							{m["vocabulary.detail.contextsTitle"]()}
						</span>{" "}
						{details.contexts.map((c) => `“${c.quote}”`).join(" ")}
					</p>
				) : null}
				{details.collocations.length > 0 ? (
					<p>
						<span className="font-bold">
							{m["vocabulary.detail.collocationsTitle"]()}
						</span>{" "}
						{details.collocations.map((c) => c.phrase).join(" · ")}
					</p>
				) : null}
				{details.wordForms.length > 0 ? (
					<p>
						<span className="font-bold">
							{m["vocabulary.detail.morphologyTitle"]()}
						</span>{" "}
						{details.wordForms
							.map((f) => `${f.formType}: ${f.forms.join(", ")}`)
							.join(" · ")}
					</p>
				) : null}
			</CollapsibleContent>
		</Collapsible>
	);
}
