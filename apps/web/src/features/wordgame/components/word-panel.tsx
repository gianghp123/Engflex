import type { ReactNode } from "react";
import {
	Popover,
	PopoverContent,
	PopoverTrigger,
} from "#/components/ui/popover";
import {
	pickDefinition,
	useDefinitionLanguage,
} from "#/features/vocabulary/definition-language";
import { useLookupVocabulary } from "#/features/vocabulary/queries";
import { m } from "#/paraglide/messages";

/** Clickable target word: opens a compact dictionary popover from the shared vocabulary lookup. */
export function WordPanel({
	term,
	ipa,
	meaning,
	children,
}: {
	term: string;
	ipa: string;
	meaning: string;
	children: ReactNode;
}) {
	const lookup = useLookupVocabulary(term);
	const language = useDefinitionLanguage();
	const item = lookup.data?.item;
	const itemIpa = item?.details?.ipa || ipa;
	const definition = item ? pickDefinition(language, item) : "";
	const contexts = item?.details?.contexts?.slice(0, 3) ?? [];
	return (
		<Popover>
			<PopoverTrigger asChild>
				<button
					type="button"
					aria-label={m["wordgame.chapter.openDictionary"]({ text: term })}
					className="cursor-pointer rounded-md text-left transition-colors hover:text-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
				>
					{children}
				</button>
			</PopoverTrigger>
			<PopoverContent align="start" className="w-80 space-y-2">
				<div className="flex items-baseline justify-between gap-2">
					<span className="text-lg font-bold">{term}</span>
					{itemIpa ? (
						<span className="text-sm text-muted-foreground">/{itemIpa}/</span>
					) : null}
				</div>
				{definition ? (
					<p className="text-sm leading-relaxed">{definition}</p>
				) : (
					<p className="text-sm leading-relaxed text-muted-foreground">
						{meaning || m["wordgame.chapter.noEntry"]()}
					</p>
				)}
				{contexts.length > 0 && (
					<ul className="list-disc space-y-1 pl-4 text-xs text-muted-foreground">
						{contexts.map((context, index) => (
							<li
								// biome-ignore lint/suspicious/noArrayIndexKey: contexts are stable lookup rows.
								key={`${context.quote}-${index}`}
							>
								{context.quote}
							</li>
						))}
					</ul>
				)}
			</PopoverContent>
		</Popover>
	);
}
