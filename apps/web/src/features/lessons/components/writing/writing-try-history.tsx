import type { WritingTry } from "@engflex/contracts";
import { ChevronDownIcon } from "lucide-react";
import {
	ScoreFeedback,
	ScorePoints,
} from "#/features/lessons/components/writing/score-card";
import { m } from "#/paraglide/messages";
import { getLocale } from "#/paraglide/runtime";

function formatWhen(iso: string | undefined): string | null {
	if (!iso) return null;
	const date = new Date(iso);
	if (Number.isNaN(date.getTime())) return null;
	return new Intl.DateTimeFormat(getLocale(), {
		day: "numeric",
		month: "short",
		hour: "2-digit",
		minute: "2-digit",
	}).format(date);
}

/** Archived writing submissions, newest first: each row opens the draft the
 *  learner submitted and the feedback it earned. The card always renders —
 *  with an empty state before the first archived try — so the side column
 *  never collapses into blank space. */
export function WritingTryHistory({ tries }: { tries: WritingTry[] }) {
	return (
		<div className="surface-card flex flex-col gap-2 p-5">
			<span className="text-xs font-bold text-accent-violet">
				{m["lessons.writing.history.title"]()}
			</span>
			{tries.length === 0 ? (
				<p className="rounded-[16px] border-2 border-dashed border-border px-3 py-3 text-center text-xs font-semibold text-muted-foreground">
					{m["lessons.writing.history.empty"]()}
				</p>
			) : (
				<ul className="flex flex-col gap-2">
					{tries.map((entry, index) => {
						const when = formatWhen(entry.scoredAt);
						return (
							<li key={entry.id || entry.scoredAt || "try"}>
								<details className="group rounded-[16px] border-2 border-border bg-accent px-3 py-2">
									<summary className="flex cursor-pointer list-none flex-wrap items-center justify-between gap-2 [&::-webkit-details-marker]:hidden">
										<span className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
											<span className="text-[11px] font-bold text-muted-foreground">
												{m["lessons.writing.history.label"]({
													number: tries.length - index,
												})}
											</span>
											<ScorePoints score={entry} />
										</span>
										<span className="flex shrink-0 items-center gap-2">
											{when ? (
												<span className="text-xs font-normal text-muted-foreground">
													{when}
												</span>
											) : null}
											<ChevronDownIcon
												aria-hidden="true"
												className="size-4 text-muted-foreground transition-transform group-open:rotate-180"
											/>
										</span>
									</summary>
									<div className="mt-3 flex flex-col gap-3 border-t-2 border-border pt-3">
										{entry.text ? (
											<div className="flex flex-col gap-1">
												<span className="text-[11px] font-bold text-muted-foreground">
													{m["lessons.writing.history.draft"]()}
												</span>
												<p className="text-[15px] leading-[24px] font-medium break-words whitespace-pre-wrap text-foreground">
													{entry.text}
												</p>
											</div>
										) : null}
										<ScoreFeedback score={entry} />
									</div>
								</details>
							</li>
						);
					})}
				</ul>
			)}
		</div>
	);
}
