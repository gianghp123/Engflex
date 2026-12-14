import { ChevronDown } from "lucide-react";
import {
	Collapsible,
	CollapsibleContent,
	CollapsibleTrigger,
} from "#/components/ui/collapsible";
import { m } from "#/paraglide/messages";

type Prosody = { f0: number[]; energy: number[] };

function median(values: number[]): number {
	const voiced = values.filter((value) => value > 0).sort((a, b) => a - b);
	if (!voiced.length) return 0;
	return voiced[Math.floor(voiced.length / 2)];
}

function pitchSegments(f0: number[]): string[] {
	const base = median(f0);
	if (!base) return [];
	const step = f0.length > 1 ? 100 / (f0.length - 1) : 0;
	const segments: string[] = [];
	let current: string[] = [];
	for (const [index, hz] of f0.entries()) {
		if (!(hz > 0)) {
			if (current.length > 1) segments.push(current.join(" "));
			current = [];
			continue;
		}
		const semitones = 12 * Math.log2(hz / base);
		const y = 30 - Math.max(-12, Math.min(12, semitones));
		current.push(`${(index * step).toFixed(2)},${y.toFixed(2)}`);
	}
	if (current.length > 1) segments.push(current.join(" "));
	return segments;
}

function energyArea(energy: number[]): string {
	if (!energy.length) return "";
	const peak = Math.max(...energy, 1);
	const step = energy.length > 1 ? 100 / (energy.length - 1) : 0;
	const top = energy
		.map((value, index) => {
			const y = 60 - Math.max(0, Math.min(1, value / peak)) * 36;
			return `${(index * step).toFixed(2)},${y.toFixed(2)}`;
		})
		.join(" ");
	return `M0,60 L${top.replaceAll(" ", " L")} L100,60 Z`;
}

/**
 * Phase-1 display of what the engine already ships: a word-alignment strip
 * (model vs learner contours) and the learner's pitch contour with energy
 * behind it. No fluency number is invented.
 */
export function CurvesSection({
	modelCurve,
	learnerCurve,
	prosody,
}: {
	modelCurve?: number[];
	learnerCurve?: number[];
	prosody?: Prosody;
}) {
	const model = modelCurve ?? [];
	const learner = learnerCurve ?? [];
	const cells = Math.min(model.length, learner.length);
	const pitch = prosody?.f0 ?? [];
	const pitchLines = pitchSegments(pitch);
	const energy = prosody?.energy ?? [];
	if (!cells && !pitch.length) return null;

	return (
		<Collapsible>
			<CollapsibleTrigger asChild>
				<button
					type="button"
					className="flex w-fit items-center gap-1 text-sm font-bold text-muted-foreground"
				>
					<ChevronDown className="size-4" />
					{m["lessons.speaking.curves.title"]()}
				</button>
			</CollapsibleTrigger>
			<CollapsibleContent className="flex flex-col gap-4 pt-2">
				{cells ? (
					<div className="flex flex-col gap-1">
						<p className="text-xs font-bold text-muted-foreground">
							{m["lessons.speaking.curves.alignment"]()}
						</p>
						<div className="flex h-4 w-full gap-px overflow-hidden rounded-sm">
							{Array.from({ length: cells }, (_, index) => {
								const matched =
									Math.abs((model[index] ?? 0) - (learner[index] ?? 0)) <= 0.05;
								return (
									<span
										// biome-ignore lint/suspicious/noArrayIndexKey: fixed, read-only contour cells keyed by their position.
										key={index}
										title={`${index}`}
										className={
											matched
												? "flex-1 bg-primary/40"
												: "flex-1 bg-destructive/50"
										}
									/>
								);
							})}
						</div>
						<p className="flex gap-3 text-[11px] text-muted-foreground">
							<span>
								<span className="mr-1 inline-block size-2 bg-primary/40" />
								{m["lessons.speaking.curves.match"]()}
							</span>
							<span>
								<span className="mr-1 inline-block size-2 bg-destructive/50" />
								{m["lessons.speaking.curves.mismatch"]()}
							</span>
						</p>
					</div>
				) : null}

				{pitchLines.length ? (
					<div className="flex flex-col gap-1">
						<p className="text-xs font-bold text-muted-foreground">
							{m["lessons.speaking.curves.pitch"]()}
						</p>
						<svg
							viewBox="0 0 100 64"
							preserveAspectRatio="none"
							className="h-24 w-full"
							role="img"
							aria-label={m["lessons.speaking.curves.pitch"]()}
						>
							{energy.length ? (
								<path d={energyArea(energy)} className="fill-primary/10" />
							) : null}
							<line
								x1="0"
								y1="30"
								x2="100"
								y2="30"
								className="stroke-border"
								strokeWidth="0.5"
							/>
							{pitchLines.map((points) => (
								<polyline
									key={points}
									points={points}
									fill="none"
									strokeWidth="1.5"
									strokeLinejoin="round"
									strokeLinecap="round"
									className="stroke-primary"
									vectorEffect="non-scaling-stroke"
								/>
							))}
						</svg>
					</div>
				) : null}
			</CollapsibleContent>
		</Collapsible>
	);
}
