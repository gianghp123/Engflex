import { ChevronDownIcon } from "lucide-react";
import { m } from "#/paraglide/messages";
import { AudioPlayer } from "./audio-player";

/** Listening brief: activity context + player; transcript unlocks on check. */
export function ListeningBriefCard({
	title,
	description,
	audioUrl,
	transcript,
	revealed,
}: {
	title: string;
	description: string;
	audioUrl: string;
	transcript: string;
	revealed: boolean;
}) {
	return (
		<div className="surface-card flex flex-col gap-3 p-5">
			<span className="text-[11px] font-bold text-primary">
				{m["lessons.listening.title"]()}
			</span>
			<h2 className="text-xl font-bold text-foreground">{title}</h2>
			<p className="text-[15px] font-medium text-muted-foreground">
				{m["lessons.listening.context"]()}: {description}
			</p>
			<AudioPlayer src={audioUrl} />
			{revealed ? (
				<details
					key={transcript}
					className="group rounded-[14px] border-2 border-border bg-card px-3 py-2.5"
				>
					<summary className="flex cursor-pointer list-none flex-wrap items-center gap-x-2 gap-y-1 text-[13px] font-bold text-foreground [&::-webkit-details-marker]:hidden">
						<ChevronDownIcon
							aria-hidden="true"
							className="size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-180"
						/>
						<span>{m["lessons.listening.transcript"]()}</span>
						<span className="ml-auto text-[11px] font-semibold text-muted-foreground group-open:hidden">
							{m["lessons.listening.transcriptHint"]()}
						</span>
					</summary>
					<p className="mt-2 text-[15px] font-medium text-foreground">
						“{transcript}”
					</p>
				</details>
			) : (
				<div className="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-[14px] border-2 border-dashed border-border px-3 py-2.5 text-[13px] font-bold text-muted-foreground">
					<ChevronDownIcon aria-hidden="true" className="size-4 shrink-0" />
					<span>{m["lessons.listening.transcript"]()}</span>
					<span className="ml-auto text-right text-[11px] font-semibold">
						{m["lessons.listening.transcriptLocked"]()}
					</span>
				</div>
			)}
		</div>
	);
}
