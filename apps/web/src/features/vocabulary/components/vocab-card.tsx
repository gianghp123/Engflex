import type { VocabularyItem } from "@engflex/contracts";
import { Link } from "@tanstack/react-router";
import { cn } from "cn";
import { Check, CircleCheck } from "lucide-react";
import { APP_ROUTES } from "#/app/app-route";
import { AudioButton } from "#/components/common/audio-button";
import { CefrBadge } from "#/components/common/cefr-badge";
import { SourcePill } from "#/components/common/source-pill";
import { Button } from "#/components/ui/button";
import { vocabAudioSrc } from "#/features/vocabulary/audio";
import { isDue } from "#/features/vocabulary/dates";
import {
	pickDefinition,
	useDefinitionLanguage,
} from "#/features/vocabulary/definition-language";
import { ensureVocabularyAudio } from "#/features/vocabulary/service";
import { m } from "#/paraglide/messages";

export function VocabCard({
	item,
	onToggleMastered,
}: {
	item: VocabularyItem;
	onToggleMastered: () => void;
}) {
	const state = item.userState;
	const mastered = state?.mastered ?? false;
	const due = isDue(state?.srsDueAt);
	const context = item.details?.contexts?.[0];
	const ipa = item.details?.ipa ?? "";
	const definitionLanguage = useDefinitionLanguage();
	const definition = pickDefinition(definitionLanguage, item);

	return (
		<article className="surface-card flex flex-col gap-3 p-5">
			<div className="flex items-start justify-between gap-2">
				<div className="min-w-0">
					<h3 className="break-words text-base font-bold text-foreground">
						{item.term}
					</h3>
					{ipa ? (
						<p
							className="font-mono text-xs text-muted-foreground"
							title={m["vocabulary.card.ipaSource"]()}
						>
							/{ipa}/
						</p>
					) : null}
					{state?.encounteredForm ? (
						<p className="text-[11px] font-medium text-muted-foreground">
							{m["vocabulary.card.savedForm"]({ form: state.encounteredForm })}
						</p>
					) : null}
				</div>
				{mastered ? (
					<span className="chip shrink-0 border-cefr-b1-border bg-cefr-b1-bg px-2 py-0.5 text-xs text-cefr-b1">
						<Check className="size-3.5" />
						{m["vocabulary.card.mastered"]()}
					</span>
				) : due ? (
					<button
						type="button"
						onClick={onToggleMastered}
						className="chip chip-accent shrink-0 px-2 py-0.5 text-xs"
					>
						<CircleCheck className="size-3.5" />
						{m["vocabulary.card.markMastered"]()}
					</button>
				) : (
					<button
						type="button"
						onClick={onToggleMastered}
						className="chip shrink-0 px-2 py-0.5 text-xs hover:border-primary"
					>
						<Check className="size-3.5" />
						{m["vocabulary.card.markMastered"]()}
					</button>
				)}
			</div>

			<div className="flex flex-wrap items-center gap-1.5">
				{item.partOfSpeech ? (
					<span className="chip bg-accent px-1.5 py-0 text-[11px]">
						{item.partOfSpeech}
					</span>
				) : null}
				{state && state.sourceType !== "manual" ? (
					<SourcePill source={state.sourceType} />
				) : null}
			</div>

			<p className="text-[15px] font-medium text-muted-foreground">
				{definition}
			</p>

			{context ? (
				<div className="bubble bubble-partner text-[15px]">
					“{context.quote}”
				</div>
			) : null}

			<div className="mt-auto flex flex-wrap items-center gap-2 pt-1">
				<AudioButton
					label={m["vocabulary.card.playTerm"]({ term: item.term })}
					src={vocabAudioSrc(item)}
					word={item.term}
					onRequestSrc={() => ensureVocabularyAudio(item.id)}
				/>
				{item.cefr ? <CefrBadge value={item.cefr} /> : null}
				{state?.sourceId ? (
					<span className="min-w-0 flex-1 truncate text-[11px] font-medium text-muted-foreground">
						{state.sourceType === "lesson"
							? m["vocabulary.sourceLine.lesson"]({ id: state.sourceId })
							: m["vocabulary.sourceLine.note"]({ id: state.sourceId })}
					</span>
				) : null}
				<Button asChild className="btn btn-primary ml-auto">
					<Link to={APP_ROUTES.VOCABULARY.DETAIL} params={{ itemId: item.id }}>
						{m["vocabulary.card.review"]()}
					</Link>
				</Button>
			</div>

			<span
				className={cn(
					"text-[11px] font-bold",
					mastered
						? "text-accuracy"
						: due
							? "text-ai-coral"
							: "text-muted-foreground",
				)}
			>
				{mastered
					? m["vocabulary.card.retained"]()
					: due
						? m["vocabulary.card.dueToday"]()
						: state?.srsDueAt?.slice(0, 10)}
			</span>
		</article>
	);
}
