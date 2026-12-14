import { MaxUserWords } from "@engflex/contracts";
import { useQueryClient } from "@tanstack/react-query";
import { BookOpenText, Copy, Languages, NotebookPen } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import {
	ContextMenu,
	ContextMenuContent,
	ContextMenuItem,
	ContextMenuSeparator,
	ContextMenuTrigger,
} from "#/components/ui/context-menu";
import {
	Popover,
	PopoverAnchor,
	PopoverContent,
} from "#/components/ui/popover";
import { LookupPanel } from "#/features/lookup/components/lookup-panel";
import { lookupModeFor } from "#/features/lookup/lookup";
import {
	cleanTerm,
	readSelection,
	selectionContextSentence,
	selectionRect,
} from "#/features/selection/selection";
import type { SelectionSource } from "#/features/selection/types";
import {
	lookupVocabularyOptions,
	useAddVocabularyWord,
	useSaveUserVocabulary,
} from "#/features/vocabulary/queries";
import { useExplanationLanguageValue } from "#/hooks/use-explanation-language";
import { ApiError } from "#/lib/api";
import { m } from "#/paraglide/messages";

/**
 * The right-click dock for readable content. Wraps a region; right-clicking
 * inside it shows one shape-aware Look up/Translate action, Save word, and
 * Copy instead of the native menu. Inputs and textareas keep their native
 * menu (paste/cut/spellcheck). The wrapper is `contents`, so it adds no box
 * to the layout.
 */
export function SelectionActions({
	source,
	resolveStoredTranslation,
	children,
}: {
	source: SelectionSource;
	/**
	 * Optional free path: the surface already holds a Vietnamese translation
	 * for this text (video transcript / story sentence). When it returns a
	 * non-null value the panel shows it and no LLM call is made.
	 */
	resolveStoredTranslation?: (raw: string) => string | null;
	children: ReactNode;
}) {
	const regionRef = useRef<HTMLDivElement>(null);
	const [captured, setCaptured] = useState<{
		raw: string;
		term: string;
		context: string | null;
		rect: DOMRect | null;
	}>({ raw: "", term: "", context: null, rect: null });
	const [panelOpen, setPanelOpen] = useState(false);
	const [panelStoredTranslation, setPanelStoredTranslation] = useState<
		string | undefined
	>(undefined);
	const targetLanguage = useExplanationLanguageValue();
	const queryClient = useQueryClient();
	const save = useSaveUserVocabulary();
	const add = useAddVocabularyWord();

	// Text controls keep the browser's own menu: the dock's selection-based
	// actions cannot see input/textarea selections, and paste/cut/spellcheck
	// live there. Stopping the capture-phase event keeps Radix from opening
	// (its open handler is a React bubble-phase listener, dispatched at the
	// root) while the browser's default menu still appears — stopPropagation
	// cancels dispatch, not the default action.
	useEffect(() => {
		const region = regionRef.current;
		if (!region) return;
		const passThrough = (event: MouseEvent) => {
			const target = event.target;
			if (!(target instanceof HTMLElement)) return;
			if (target.closest("input, textarea, [contenteditable], select")) {
				event.stopPropagation();
			}
		};
		region.addEventListener("contextmenu", passThrough, { capture: true });
		return () =>
			region.removeEventListener("contextmenu", passThrough, {
				capture: true,
			});
	}, []);

	function capture() {
		const region = regionRef.current;
		if (!region) return;
		const raw = readSelection(region);
		setCaptured({
			raw,
			term: cleanTerm(raw),
			context: selectionContextSentence(region),
			rect: selectionRect(),
		});
	}

	function copy(raw: string) {
		if (!raw) return;
		if (!navigator.clipboard) {
			toast.error(m["selection.copyFailed"]());
			return;
		}
		void navigator.clipboard.writeText(raw).then(
			() => toast.success(m["selection.copied"]()),
			() => toast.error(m["selection.copyFailed"]()),
		);
	}

	async function saveQuick() {
		const term = captured.term;
		if (!term) return;
		const onError = (err: unknown) => {
			if (err instanceof ApiError && err.status === 422) {
				toast.error(
					m["vocabulary.addWord.limitReached"]({ max: MaxUserWords }),
				);
				return;
			}
			toast.error(m["common.toast.error"]());
		};
		try {
			const hit = await queryClient.fetchQuery(lookupVocabularyOptions(term));
			if (hit.item) {
				save.mutate(
					{
						itemId: hit.item.id,
						sourceType: source.type,
						sourceId: source.id,
						note: captured.context ?? undefined,
						encounteredForm: hit.matchedForm,
					},
					{
						onSuccess: () =>
							toast.success(m["common.toast.addedToVocabulary"]()),
						onError,
					},
				);
				return;
			}
			add.mutate(
				{
					term,
					definition: "",
					cefr: "B1",
					context: captured.context ?? "",
					sourceType: source.type,
					sourceId: source.id,
				},
				{
					onSuccess: () =>
						toast.success(m["vocabulary.lookup.stubSavedToast"]()),
					onError,
				},
			);
		} catch {
			toast.error(m["common.toast.error"]());
		}
	}

	function openPanel() {
		const stored =
			targetLanguage === "vi"
				? (resolveStoredTranslation?.(captured.raw) ?? undefined)
				: undefined;
		setPanelStoredTranslation(stored);
		setPanelOpen(true);
	}

	const termSelected = lookupModeFor(captured.raw) === "dictionary";
	const canTranslate = targetLanguage !== "en";
	const panelDisabled = !captured.raw || (!termSelected && !canTranslate);
	const actionLabel = termSelected
		? m["selection.lookUp"]()
		: m["selection.translate"]();

	return (
		<>
			<ContextMenu
				onOpenChange={(open) => {
					if (open) capture();
				}}
			>
				<ContextMenuTrigger asChild>
					<div ref={regionRef} className="contents">
						{children}
					</div>
				</ContextMenuTrigger>
				<ContextMenuContent>
					<ContextMenuItem
						disabled={panelDisabled}
						onSelect={openPanel}
						title={
							!termSelected && !canTranslate
								? m["lookup.translation.unavailable"]()
								: undefined
						}
					>
						{termSelected ? (
							<BookOpenText data-icon="inline-start" />
						) : (
							<Languages data-icon="inline-start" />
						)}
						{actionLabel}
					</ContextMenuItem>
					<ContextMenuItem
						disabled={!termSelected}
						onSelect={() => void saveQuick()}
					>
						<NotebookPen data-icon="inline-start" />
						{m["selection.saveWord"]()}
					</ContextMenuItem>
					<ContextMenuSeparator />
					<ContextMenuItem
						disabled={!captured.raw}
						onSelect={() => copy(captured.raw)}
					>
						<Copy data-icon="inline-start" />
						{m["selection.copy"]()}
					</ContextMenuItem>
				</ContextMenuContent>
			</ContextMenu>

			{panelOpen && captured.raw ? (
				<Popover
					open
					onOpenChange={(open) => {
						if (!open) {
							setPanelOpen(false);
							setPanelStoredTranslation(undefined);
						}
					}}
				>
					<PopoverAnchor asChild>
						<span
							aria-hidden
							className="pointer-events-none fixed size-px"
							style={{
								left: captured.rect?.left ?? 0,
								top: (captured.rect?.bottom ?? 0) + 8,
							}}
						/>
					</PopoverAnchor>
					<PopoverContent
						align="start"
						className="w-[min(22rem,calc(100vw-2rem))] p-0"
					>
						<LookupPanel
							key={captured.raw}
							initialText={captured.raw}
							initialContext={captured.context ?? undefined}
							source={source}
							storedTranslation={panelStoredTranslation}
							autoTranslate={!termSelected && canTranslate}
							onSettled={() => setPanelOpen(false)}
						/>
					</PopoverContent>
				</Popover>
			) : null}
		</>
	);
}
