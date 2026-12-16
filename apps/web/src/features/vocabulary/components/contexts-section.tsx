import type { VocabularyContext } from "@engflex/contracts";
import { isRelatedForm } from "#/features/vocabulary/word-forms";
import { m } from "#/paraglide/messages";

function wrap(text: string, index: number, length: number) {
	return (
		<>
			{text.slice(0, index)}
			<mark className="bg-transparent font-semibold text-primary">
				{text.slice(index, index + length)}
			</mark>
			{text.slice(index + length)}
		</>
	);
}

/**
 * Highlights the lemma or one of its surface forms. WordNet examples use the
 * inflected form ("The children ran…"), so an exact `indexOf` alone leaves the
 * word the learner is studying unstyled.
 */
function highlightTerm(text: string, term: string, forms: readonly string[]) {
	const escaped = term.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
	const exact = new RegExp(`\\b${escaped}\\b`, "i").exec(text);
	if (exact?.index !== undefined) {
		return wrap(text, exact.index, exact[0].length);
	}
	const match = [...text.matchAll(/[A-Za-z][A-Za-z'-]*/g)].find((candidate) =>
		isRelatedForm(candidate[0], term, forms),
	);
	if (!match || match.index === undefined) return text;
	return wrap(text, match.index, match[0].length);
}

export function ContextsSection({
	term,
	forms = [],
	contexts,
}: {
	term: string;
	forms?: readonly string[];
	contexts: VocabularyContext[] | null;
}) {
	if (!contexts || contexts.length === 0) return null;
	const labels = new Set(contexts.map((context) => context.label));
	const singleLabel = labels.size === 1 ? contexts[0]?.label : undefined;
	return (
		<section className="flex flex-col gap-3 rounded-xl border bg-card p-5">
			<h2 className="text-sm font-bold tracking-tight text-foreground">
				{m["vocabulary.detail.contextsTitle"]()}
			</h2>
			<ul className="flex flex-col gap-4">
				{contexts.map((context) => (
					<li
						key={`${context.label}-${context.quote}`}
						className="flex flex-col gap-1"
					>
						{singleLabel ? null : (
							<span className="text-[11px] font-semibold tracking-wide text-muted-foreground uppercase">
								{context.label}
							</span>
						)}
						<blockquote className="border-l-2 border-primary pl-3 text-sm text-muted-foreground">
							“{highlightTerm(context.quote, term, forms)}”
						</blockquote>
					</li>
				))}
			</ul>
			{singleLabel ? (
				<span className="text-[11px] font-semibold tracking-wide text-muted-foreground uppercase">
					{singleLabel}
				</span>
			) : null}
		</section>
	);
}
