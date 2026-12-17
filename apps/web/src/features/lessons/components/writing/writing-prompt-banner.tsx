import type { TaskCompletion } from "@engflex/contracts";
import { cn } from "cn";
import { Check, Minus, X } from "lucide-react";
import { m } from "#/paraglide/messages";

function statusLabel(status: string): string {
	if (status === "covered") return m["lessons.writing.score.covered"]();
	if (status === "partial") return m["lessons.writing.score.partial"]();
	if (status === "missing") return m["lessons.writing.score.missing"]();
	return status;
}

function statusTextTone(status: string): string {
	if (status === "covered") return "text-accuracy";
	if (status === "partial") return "text-warning";
	if (status === "missing") return "text-ai-coral";
	return "text-muted-foreground";
}

function statusCircleTone(status: string | undefined): string {
	if (status === "covered") {
		return "border-accuracy bg-accuracy-tint text-accuracy";
	}
	if (status === "partial") {
		return "border-warning bg-card text-warning";
	}
	if (status === "missing") {
		return "border-ai-coral bg-ai-coral-tint text-ai-coral";
	}
	return "border-border bg-card text-muted-foreground";
}

function StatusIcon({ status }: { status: string | undefined }) {
	if (status === "covered") {
		return <Check aria-hidden="true" className="size-3" strokeWidth={3} />;
	}
	if (status === "partial") {
		return <Minus aria-hidden="true" className="size-3" strokeWidth={3} />;
	}
	if (status === "missing") {
		return <X aria-hidden="true" className="size-3" strokeWidth={3} />;
	}
	return null;
}

export function WritingPromptBanner({
	partNumber,
	partCount,
	task,
	instructions,
	stimulus,
	checklist,
	completion,
}: {
	partNumber: number;
	partCount: number;
	task: string;
	instructions: string;
	stimulus: string;
	checklist: string[];
	/** Score task completion once submitted; verdicts align 1:1 with checklist. */
	completion?: TaskCompletion;
}) {
	return (
		<div className="surface-card flex h-full flex-col gap-3 p-5">
			<div className="flex flex-wrap items-center gap-2">
				<span className="chip bg-accent px-2 py-0.5 text-[11px] font-bold">
					{m["lessons.detail.partOf"]({ number: partNumber, total: partCount })}
				</span>
				<h2 className="text-xl font-bold text-foreground">
					{m["lessons.writing.prompt"]({ title: task })}
				</h2>
			</div>
			<div className="grid gap-4 md:grid-cols-[1.15fr_1fr] md:gap-5">
				<div className="flex min-w-0 flex-col">
					<p className="text-[15px] leading-[24px] font-medium text-foreground">
						{stimulus}
					</p>
					<div className="my-3 h-0.5 rounded-full bg-border" />
					<span className="text-xs font-bold text-muted-foreground">
						{m["lessons.writing.hint"]()}
					</span>
					<p className="mt-1 text-[15px] leading-[24px] font-medium text-foreground">
						{instructions}
					</p>
				</div>
				<div className="flex min-w-0 flex-col gap-2 border-t-2 border-border pt-4 md:border-t-0 md:border-l-2 md:pt-0 md:pl-5">
					<span className="text-[11px] font-bold tracking-wide text-primary uppercase">
						{m["lessons.writing.objectivesTitle"]()}
					</span>
					<ul className="flex flex-col gap-2.5">
						{checklist.map((item, index) => {
							const status = completion?.verdicts[index]?.status;
							return (
								<li
									key={item}
									className="flex items-start gap-2 text-[15px] leading-[22px] font-medium text-foreground"
								>
									<span
										aria-hidden="true"
										className={cn(
											"mt-0.5 inline-flex size-[18px] shrink-0 items-center justify-center rounded-full border-2",
											statusCircleTone(status),
										)}
									>
										<StatusIcon status={status} />
									</span>
									<span className="min-w-0 flex-1">{item}</span>
									{status ? (
										<span
											className={cn(
												"shrink-0 pt-0.5 text-xs font-bold",
												statusTextTone(status),
											)}
										>
											{statusLabel(status)}
										</span>
									) : null}
								</li>
							);
						})}
					</ul>
				</div>
			</div>
		</div>
	);
}
