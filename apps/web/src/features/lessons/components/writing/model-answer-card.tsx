import { ChevronDownIcon } from "lucide-react";
import { m } from "#/paraglide/messages";

/** Post-submit reveal: the model answer, collapsed by default. */
export function ModelAnswerCard({ modelAnswer }: { modelAnswer: string }) {
	return (
		<details className="surface-card group flex flex-col gap-4 p-5">
			<summary className="flex cursor-pointer list-none items-center justify-between [&::-webkit-details-marker]:hidden">
				<span className="text-[11px] font-bold text-muted-foreground">
					{m["lessons.writing.model.title"]()}
				</span>
				<ChevronDownIcon
					aria-hidden="true"
					className="size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-180"
				/>
			</summary>
			<p className="text-[15px] leading-[24px] font-medium text-foreground">
				{modelAnswer}
			</p>
		</details>
	);
}
