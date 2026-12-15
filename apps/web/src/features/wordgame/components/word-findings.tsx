import type { MispronouncedWord } from "@engflex/contracts";
import { m } from "#/paraglide/messages";

export function WordFindings({ findings }: { findings: MispronouncedWord[] }) {
	if (findings.length === 0) return null;
	return (
		<div className="flex flex-col gap-2">
			{findings.map((finding) => (
				<div
					key={finding.word}
					className="rounded-xl border border-warning/40 bg-warning/10 p-3 text-xs leading-relaxed"
				>
					<div className="mb-1 font-bold">
						{finding.word}{" "}
						<span className="font-semibold text-muted-foreground">
							— {m["wordgame.chapter.soundToFix"]()}
						</span>
					</div>
					{finding.phones.length > 0 && (
						<div className="flex flex-wrap gap-1.5">
							{finding.phones.map((phone, index) => (
								<span
									// biome-ignore lint/suspicious/noArrayIndexKey: phone order is stable per finding.
									key={`${phone.expected}-${phone.heard}-${index}`}
									className="inline-flex items-center gap-1 rounded-lg border bg-card px-1.5 py-0.5 text-[11px] font-bold"
								>
									<span className="text-primary">{phone.expected}</span>→{" "}
									{phone.heard}
								</span>
							))}
						</div>
					)}
					{finding.tip && <p className="mt-1.5">{finding.tip}</p>}
				</div>
			))}
		</div>
	);
}
