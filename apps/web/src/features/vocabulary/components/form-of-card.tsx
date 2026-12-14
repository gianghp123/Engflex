import type { VocabularyItem } from "@engflex/contracts";
import { Link } from "@tanstack/react-router";
import { ArrowRight } from "lucide-react";
import { APP_ROUTES } from "#/app/app-route";
import { m } from "#/paraglide/messages";

/**
 * A form-of pointer: the surface the learner typed ("ran"), its grammatical
 * label ("past tense"), and the headword it belongs to. It never duplicates the
 * headword's definitions; `link` opens the full entry from the search panel.
 * Rendered as a lean inline line, not a boxed banner — inside the entry it is
 * metadata, not a card.
 */
export function FormOfCard({
	form,
	formType,
	item,
	link = true,
	onNavigate,
}: {
	form: string;
	formType?: string;
	item: VocabularyItem;
	link?: boolean;
	onNavigate?: () => void;
}) {
	const description = formType
		? m["vocabulary.formOf.label"]({ formType, term: item.term })
		: m["vocabulary.formOf.unknown"]({ term: item.term });

	return (
		<div className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-sm">
			<span className="font-bold text-foreground">{form}</span>
			<span className="text-muted-foreground">{description}</span>
			{link ? (
				<Link
					to={APP_ROUTES.VOCABULARY.DETAIL}
					params={{ itemId: item.id }}
					onClick={onNavigate}
					className="inline-flex shrink-0 items-center gap-1 text-xs font-bold text-primary underline-offset-4 hover:underline"
				>
					{m["vocabulary.formOf.see"]({ term: item.term })}
					<ArrowRight className="size-3.5" />
				</Link>
			) : null}
		</div>
	);
}
