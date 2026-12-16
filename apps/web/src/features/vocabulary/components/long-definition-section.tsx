import { m } from "#/paraglide/messages";

type Sense = {
	number?: string;
	text: string;
};

function parseSenses(value: string): Sense[] {
	return value
		.split(/\r?\n/)
		.map((line) => line.trim())
		.filter(Boolean)
		.map((line) => {
			const match = /^(\d+)\.\s*(.*)$/.exec(line);
			return match ? { number: match[1], text: match[2] } : { text: line };
		});
}

/** WordNet's remaining senses arrive as numbered lines; render them as a list. */
export function LongDefinitionSection({
	text,
	primary,
}: {
	text: string;
	primary?: string;
}) {
	const primaryText = primary?.trim() ?? "";
	if (!text.trim()) return null;
	const senses = [
		...(primaryText ? [{ number: "1", text: primaryText }] : []),
		...parseSenses(text),
	];
	const numbered = senses.some((sense) => sense.number);

	return (
		<section className="rounded-xl border bg-card p-5">
			<h2 className="text-sm font-bold tracking-tight text-foreground">
				{m["vocabulary.card.fullDefinition"]()}
			</h2>
			{numbered ? (
				<ol className="mt-2 flex list-none flex-col gap-2 pl-0">
					{senses.map((sense) => (
						<li
							key={`${sense.number ?? "sense"}-${sense.text}`}
							className="flex gap-2 text-sm text-muted-foreground"
						>
							{sense.number ? (
								<span className="shrink-0 font-mono text-xs font-semibold text-foreground">
									{sense.number}.
								</span>
							) : (
								<span aria-hidden className="shrink-0 text-muted-foreground">
									•
								</span>
							)}
							<span className="whitespace-pre-line">{sense.text}</span>
						</li>
					))}
				</ol>
			) : (
				<p className="mt-2 text-sm whitespace-pre-line text-muted-foreground">
					{text}
				</p>
			)}
		</section>
	);
}
