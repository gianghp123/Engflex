import type {
	CEFR,
	VocabularyDetails,
	VocabularyPartOfSpeech,
} from "@engflex/contracts";
import {
	CEFR_VALUES,
	MaxUserWords,
	VOCABULARY_PART_OF_SPEECH_VALUES,
} from "@engflex/contracts";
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
import type { SelectionSource } from "#/features/selection/types";
import { POS_LABELS } from "#/features/vocabulary/components/pos-label";
import {
	useAddVocabularyWord,
	useGenerateWordDraft,
	useLookupVocabulary,
	useVocabularyIPA,
} from "#/features/vocabulary/queries";
import { ApiError } from "#/lib/api";
import { enumOptions } from "#/lib/enum-options";
import { explanationLanguage } from "#/lib/language/explanation-language";
import { m } from "#/paraglide/messages";

const CEFR_OPTIONS = enumOptions(CEFR_VALUES);
const POS_OPTIONS = enumOptions(VOCABULARY_PART_OF_SPEECH_VALUES, POS_LABELS);

const EMPTY_FORM = {
	cefr: "B2" as CEFR,
	partOfSpeech: "noun" as VocabularyPartOfSpeech,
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

/**
 * The one way to add a word, wherever the flow starts.
 *
 * Opened from the selection dock, the selected term and its sentence arrive
 * as prefill and the capture surface rides the save. A term already in the
 * dictionary switches the dialog to a read-only card with one action — add
 * the existing entry — because the flat model has no per-user definition
 * override. A new term shows the form; Generate fills editable fields and
 * never saves by itself.
 */
export function AddWordDialog({
	open: controlledOpen,
	onOpenChange,
	initialTerm,
	initialContext,
	source,
}: {
	open?: boolean;
	onOpenChange?: (open: boolean) => void;
	initialTerm?: string;
	initialContext?: string;
	source?: SelectionSource;
}) {
	const [selfOpen, setSelfOpen] = useState(false);
	const controlled = controlledOpen !== undefined;
	const open = controlledOpen ?? selfOpen;
	const setOpen = onOpenChange ?? setSelfOpen;

	const [term, setTerm] = useState(initialTerm ?? "");
	const [debouncedTerm, setDebouncedTerm] = useState(initialTerm ?? "");
	const [form, setForm] = useState(EMPTY_FORM);
	const [error, setError] = useState<string | null>(null);

	const lookup = useLookupVocabulary(debouncedTerm.trim() || null);
	const generate = useGenerateWordDraft();
	const addWord = useAddVocabularyWord();

	// A timer is outside React; this is the debounce, not state mirroring.
	useEffect(() => {
		const id = window.setTimeout(() => setDebouncedTerm(term.trim()), 350);
		return () => window.clearTimeout(id);
	}, [term]);

	const hit = lookup.data?.item;
	const inDictionary = Boolean(hit);
	const alreadySaved = lookup.data?.saved ?? false;
	const storedIPA = hit?.details?.ipa ?? "";
	const ipaQuery = useVocabularyIPA(
		debouncedTerm.trim() || null,
		open && isTermCandidate(debouncedTerm) && !storedIPA,
	);
	const ipa = storedIPA || ipaQuery.data?.ipa || "";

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
					setForm((current) => ({
						...current,
						definition: draft.definition,
						cefr: draft.cefr as CEFR,
						partOfSpeech: (draft.partOfSpeech ||
							current.partOfSpeech) as VocabularyPartOfSpeech,
						details: draft.details,
					}));
				},
				onError: () => setError(m["vocabulary.addWord.generateFailed"]()),
			},
		);
	}

	function submit() {
		const value = term.trim();
		const definition = form.definition.trim();
		if (!value || !definition) {
			setError(m["vocabulary.addWord.required"]());
			return;
		}
		setError(null);
		addWord.mutate(
			{
				term: value,
				definition,
				cefr: form.cefr,
				partOfSpeech: form.partOfSpeech,
				context: initialContext ?? "",
				details: detailsWithIPA(),
				sourceType: source?.type ?? "",
				sourceId: source?.id,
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

	function addExisting() {
		if (!hit) return;
		addWord.mutate(
			{
				term: hit.term,
				definition: hit.definition,
				cefr: hit.cefr,
				partOfSpeech: hit.partOfSpeech,
				context: initialContext ?? "",
				details: hit.details,
				sourceType: source?.type ?? "",
				sourceId: source?.id,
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
				<Button type="button" onClick={() => setOpen(true)}>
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

					{inDictionary ? (
						<div className="flex flex-col gap-3">
							<Field>
								<FieldLabel htmlFor="word-term">
									{m["vocabulary.addWord.termLabel"]()}
								</FieldLabel>
								<Input
									id="word-term"
									value={term}
									onChange={(event) => setTerm(event.target.value)}
								/>
							</Field>
							<IpaLine ipa={ipa} />
							<p className="text-sm font-bold text-muted-foreground">
								{lookup.data?.personal
									? m["selection.yourWord"]()
									: m["selection.inDictionary"]()}
							</p>
							{hit?.definition ? (
								<p className="text-sm">{hit.definition}</p>
							) : null}
							{hit?.details ? <DetailsPreview details={hit.details} /> : null}
							{error ? <FieldError>{error}</FieldError> : null}
							<DialogFooter>
								<Button type="button" variant="ghost" onClick={close}>
									{m["common.actions.cancel"]()}
								</Button>
								<SubmitButton
									type="button"
									pending={addWord.isPending}
									disabled={alreadySaved}
									onClick={addExisting}
								>
									{alreadySaved
										? m["vocabulary.addWord.saved"]()
										: m["vocabulary.addWord.addToVocabulary"]()}
								</SubmitButton>
							</DialogFooter>
						</div>
					) : (
						<>
							{lookup.isError ? (
								<p className="text-xs text-muted-foreground">
									{m["selection.lookupFailed"]()}
								</p>
							) : null}
							<FieldGroup>
								<Field data-invalid={Boolean(error)}>
									<FieldLabel htmlFor="word-term">
										{m["vocabulary.addWord.termLabel"]()}
									</FieldLabel>
									<Input
										id="word-term"
										value={term}
										onChange={(event) => setTerm(event.target.value)}
									/>
								</Field>
								<IpaLine ipa={ipa} />
								<div className="grid gap-3 sm:grid-cols-2">
									<Field>
										<FieldLabel>
											{m["vocabulary.addWord.cefrLabel"]()}
										</FieldLabel>
										<Select
											value={form.cefr}
											onValueChange={(value) =>
												setForm((current) => ({
													...current,
													cefr: value as CEFR,
												}))
											}
										>
											<SelectTrigger className="w-full">
												<SelectValue
													placeholder={m[
														"vocabulary.addWord.cefrPlaceholder"
													]()}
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
										<FieldLabel>
											{m["vocabulary.addWord.posLabel"]()}
										</FieldLabel>
										<Select
											value={form.partOfSpeech}
											onValueChange={(value) =>
												setForm((current) => ({
													...current,
													partOfSpeech: value as VocabularyPartOfSpeech,
												}))
											}
										>
											<SelectTrigger className="w-full">
												<SelectValue />
											</SelectTrigger>
											<SelectContent>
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
										value={form.definition}
										onChange={(event) =>
											setForm((current) => ({
												...current,
												definition: event.target.value,
											}))
										}
									/>
								</Field>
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
									pending={addWord.isPending}
									onClick={submit}
								>
									{m["vocabulary.addWord.save"]()}
								</SubmitButton>
							</DialogFooter>
						</>
					)}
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
