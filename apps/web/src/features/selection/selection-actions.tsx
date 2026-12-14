import { MaxUserWords } from "@engflex/contracts";
import { useQueryClient } from "@tanstack/react-query";
import { BookOpenText, Copy, Languages, NotebookPen } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import { CopyButton } from "#/components/common/copy-button";
import { Button } from "#/components/ui/button";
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
import { useTranslateSelection } from "#/features/selection/queries";
import {
	cleanTerm,
	isTermCandidate,
	readSelection,
	selectionContextSentence,
	selectionRect,
} from "#/features/selection/selection";
import type { SelectionSource } from "#/features/selection/types";
import { WordPanel } from "#/features/vocabulary/components/word-panel";
import {
	lookupVocabularyOptions,
	useAddVocabularyWord,
	useSaveUserVocabulary,
} from "#/features/vocabulary/queries";
import { ApiError } from "#/lib/api";
import { explanationLanguage } from "#/lib/language/explanation-language";
import { m } from "#/paraglide/messages";

/**
 * The right-click dock for readable content. Wraps a region; right-clicking
 * inside it shows Translate / Look up / Save word / Copy instead of the native menu.
 * Inputs and textareas keep their native menu (paste/cut/spellcheck). The
 * wrapper is `contents`, so it adds no box to the layout.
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
	 * non-null value the popover shows it and no LLM call is made.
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
	const [translationOpen, setTranslationOpen] = useState(false);
	const [storedTranslation, setStoredTranslation] = useState<string | null>(
		null,
	);
	const [lookupOpen, setLookupOpen] = useState(false);
	const translate = useTranslateSelection();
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

	function startTranslation() {
		if (!captured.raw) return;
		const target = explanationLanguage();
		const stored =
			target === "vi"
				? (resolveStoredTranslation?.(captured.raw) ?? null)
				: null;
		translate.reset();
		setStoredTranslation(stored);
		setTranslationOpen(true);
		if (stored) return;
		translate.mutate({
			text: Array.from(captured.raw).slice(0, 280).join(""),
			language: target,
		});
	}

	const targetLanguage = explanationLanguage();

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
						disabled={!captured.raw || targetLanguage === "en"}
						onSelect={startTranslation}
					>
						<Languages data-icon="inline-start" />
						{m["selection.translate"]()}
					</ContextMenuItem>
					<ContextMenuItem
						disabled={!isTermCandidate(captured.term)}
						onSelect={() => setLookupOpen(true)}
					>
						<BookOpenText data-icon="inline-start" />
						{m["selection.lookUp"]()}
					</ContextMenuItem>
					<ContextMenuItem
						disabled={!isTermCandidate(captured.term)}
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

			{captured.raw && translationOpen ? (
				<Popover
					open
					onOpenChange={(open) => {
						if (!open) {
							setTranslationOpen(false);
							setStoredTranslation(null);
							translate.reset();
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
						className="w-[min(20rem,calc(100vw-2rem))]"
					>
						<div className="flex flex-col gap-2">
							<p className="text-xs font-bold text-muted-foreground">
								{m["selection.resultTitle"]()}
							</p>
							{translate.isPending ? (
								<p className="text-sm text-muted-foreground">
									{m["selection.translating"]()}
								</p>
							) : null}
							{translate.isError ? (
								<p role="alert" className="text-sm text-destructive">
									{m["selection.translateFailed"]()}
								</p>
							) : null}
							{(storedTranslation ?? translate.data?.translation) ? (
								<p className="whitespace-pre-wrap text-sm">
									{storedTranslation ?? translate.data?.translation}
								</p>
							) : null}
							<div className="flex justify-end gap-2">
								<CopyButton
									value={storedTranslation ?? translate.data?.translation ?? ""}
									disabled={!(storedTranslation ?? translate.data)}
								/>
								<Button
									type="button"
									size="sm"
									onClick={() => {
										setTranslationOpen(false);
										setStoredTranslation(null);
										translate.reset();
									}}
								>
									{m["selection.close"]()}
								</Button>
							</div>
						</div>
					</PopoverContent>
				</Popover>
			) : null}

			{lookupOpen && captured.term ? (
				<Popover
					open
					onOpenChange={(open) => {
						if (!open) setLookupOpen(false);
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
						<WordPanel
							initialTerm={captured.term}
							initialContext={captured.context ?? undefined}
							source={source}
							onSettled={() => setLookupOpen(false)}
						/>
					</PopoverContent>
				</Popover>
			) : null}
		</>
	);
}
