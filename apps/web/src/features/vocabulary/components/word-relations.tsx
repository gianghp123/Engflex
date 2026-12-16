import { m } from "#/paraglide/messages";

function RelationRow({ label, words }: { label: string; words: string[] }) {
	return (
		<div className="flex flex-col gap-1.5">
			<span className="text-[11px] font-semibold tracking-wide text-muted-foreground uppercase">
				{label}
			</span>
			<div className="flex flex-wrap gap-1.5">
				{words.map((word) => (
					<span
						key={word}
						className="chip bg-accent px-2 py-0.5 text-xs text-foreground"
					>
						{word}
					</span>
				))}
			</div>
		</div>
	);
}

/** Synonyms and antonyms are present on seeded rows; show them instead of a
 * dead card full of empty labels. */
export function WordRelations({
	synonyms,
	antonyms,
}: {
	synonyms?: string[] | null;
	antonyms?: string[] | null;
}) {
	const syn = (synonyms ?? []).filter((word) => word.trim().length > 0);
	const ant = (antonyms ?? []).filter((word) => word.trim().length > 0);
	if (syn.length === 0 && ant.length === 0) return null;

	return (
		<section className="flex flex-col gap-3 rounded-xl border bg-card p-5">
			<h2 className="text-sm font-bold tracking-tight text-foreground">
				{m["vocabulary.detail.relationsTitle"]()}
			</h2>
			{syn.length > 0 ? (
				<RelationRow label={m["vocabulary.lookup.synonyms"]()} words={syn} />
			) : null}
			{ant.length > 0 ? (
				<RelationRow label={m["vocabulary.lookup.antonyms"]()} words={ant} />
			) : null}
		</section>
	);
}
