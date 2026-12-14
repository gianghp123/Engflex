import type { VocabularyItem } from "@engflex/contracts";
import { cn } from "cn";
import { Check } from "lucide-react";
import { AudioButton } from "#/components/common/audio-button";
import { CefrBadge } from "#/components/common/cefr-badge";
import { CopyButton } from "#/components/common/copy-button";
import { SourcePill } from "#/components/common/source-pill";
import { Button } from "#/components/ui/button";
import { vocabAudioSrc } from "#/features/vocabulary/audio";
import { DefinitionLanguageToggle } from "#/features/vocabulary/components/definition-language-toggle";
import { FormOfCard } from "#/features/vocabulary/components/form-of-card";
import { POS_LABELS } from "#/features/vocabulary/components/pos-label";
import { useDefinitionLanguage } from "#/features/vocabulary/definition-language";
import { ensureVocabularyAudio } from "#/features/vocabulary/service";
import { m } from "#/paraglide/messages";

/**
 * The detail page's dictionary entry head: headword with its IPA directly
 * beneath it (dictionary grammar), meta row, a hairline, then the definition
 * as the body. The mastered toggle anchors to the headword row; the
 * articulation plate lives in the page's reference rail, so playback state is
 * lifted to the page — this component only reports that playback started.
 */
export function WordHeroCard({
	item,
	onToggleMastered,
	onPlay,
}: {
	item: VocabularyItem;
	onToggleMastered: () => void;
	/** Word audio actually started; the page advances the shared plate clock. */
	onPlay: () => void;
}) {
	const state = item.userState;
	const mastered = state?.mastered ?? false;
	const ipa = item.details?.ipa || item.details?.pronunciations?.[0] || "";
	const definitionLanguage = useDefinitionLanguage();
	const definition = (
		definitionLanguage === "vi" && item.definitionVi
			? item.definitionVi
			: (item.definition ?? "")
	).trim();
	const encounteredForm = state?.encounteredForm;
	const encounteredType = encounteredForm
		? (item.details?.wordForms ?? []).find((group) =>
				group.forms.some(
					(form) => form.toLowerCase() === encounteredForm.toLowerCase(),
				),
			)?.formType
		: undefined;
	const showSource = state && state.sourceType !== "manual";

	return (
		<div className="surface-hero flex flex-col gap-4 p-5 sm:p-6">
			<div className="flex flex-wrap items-start justify-between gap-x-3 gap-y-2">
				<div className="flex min-w-0 flex-1 flex-col gap-1">
					<div className="flex flex-wrap items-center gap-x-2 gap-y-1">
						<h1 className="break-words text-3xl font-bold leading-none sm:text-4xl">
							{item.term}
						</h1>
						<AudioButton
							label={m["vocabulary.card.listenUs"]()}
							src={vocabAudioSrc(item)}
							word={item.term}
							accent="us"
							onPlay={onPlay}
							onRequestSrc={() => ensureVocabularyAudio(item.id)}
							className="shrink-0"
						/>
					</div>
					{ipa ? (
						<p
							className="text-base font-bold text-muted-foreground"
							title={m["vocabulary.card.ipaSource"]()}
						>
							/{ipa}/
						</p>
					) : null}
					<div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs font-semibold text-muted-foreground">
						{item.partOfSpeech ? (
							<span>{POS_LABELS[item.partOfSpeech]()}</span>
						) : null}
						{item.cefr ? <CefrBadge value={item.cefr} /> : null}
						{showSource ? (
							<SourcePill source={state.sourceType} suffix={state.sourceId} />
						) : null}
						<DefinitionLanguageToggle />
					</div>
					{encounteredForm ? (
						<FormOfCard
							form={encounteredForm}
							formType={encounteredType}
							item={item}
							link={false}
						/>
					) : null}
				</div>
				<Button
					type="button"
					size="sm"
					variant={mastered ? "outline" : "default"}
					onClick={onToggleMastered}
					className={cn(
						"btn btn-wrap shrink-0",
						mastered ? "btn-outline" : "btn-primary",
						mastered && "text-accuracy",
					)}
				>
					<Check data-icon="inline-start" />
					{mastered
						? m["vocabulary.card.mastered"]()
						: m["vocabulary.card.markAsMastered"]()}
				</Button>
			</div>

			<div className="border-t-2 border-border/60" aria-hidden="true" />

			<div className="flex flex-col gap-2">
				<p className="text-lg font-medium leading-relaxed text-foreground">
					{definition || m["vocabulary.detail.noDefinition"]()}
				</p>
				<CopyButton
					value={definition ? `${item.term} — ${definition}` : item.term}
					showLabel
					className="w-fit"
				/>
			</div>
		</div>
	);
}
