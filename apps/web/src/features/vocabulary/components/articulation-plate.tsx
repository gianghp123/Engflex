import { cn } from "cn";
import { useEffect, useState } from "react";
import { ArticulationView } from "#/features/vocabulary/articulation/articulation-view";
import { ipaPhones } from "#/features/vocabulary/articulation/poses";
import { m } from "#/paraglide/messages";

/**
 * The one articulation specimen plate: the engclaw mouth+tongue pair framed
 * with an IPA caption and a selectable phone filmstrip. It owns only which
 * phone is spotlighted; playback state (playId/span) stays with the caller's
 * audio button. Renders nothing without phones — a word without IPA has no
 * plate, and a dictionary miss never invents one.
 */
export function ArticulationPlate({
	ipa,
	playId,
	delayMs,
	durationMs,
	className,
}: {
	ipa: string;
	playId: number;
	delayMs?: number;
	durationMs?: number;
	className?: string;
}) {
	const phones = ipa ? ipaPhones(ipa) : [];
	const phoneKey = phones.join(" ");
	const keyedPhones = phones.map((phone, index) => ({
		phone,
		key: `${phone}-${index}`,
	}));
	const [selectedPhone, setSelectedPhone] = useState<string | null>(null);

	// A new word must not inherit the previous word's spotlighted phone.
	// biome-ignore lint/correctness/useExhaustiveDependencies: reset on phone change only
	useEffect(() => {
		setSelectedPhone(null);
	}, [phoneKey]);

	if (!phones.length) return null;
	const viewPhones = selectedPhone ? [selectedPhone] : phones;
	const holdPhones = selectedPhone ? [selectedPhone] : undefined;

	return (
		<div className={cn("art-plate art-scope", className)}>
			<div className="art-plate-head">
				<span className="art-plate-title">
					{m["vocabulary.detail.pronunciationTitle"]()}
				</span>
				<span
					className="art-plate-ipa"
					title={m["vocabulary.card.ipaSource"]()}
				>
					/{ipa}/
				</span>
			</div>
			<div className="art-plate-body">
				<ArticulationView
					phones={viewPhones}
					playId={playId}
					delayMs={delayMs}
					durationMs={durationMs}
					holdPhones={holdPhones}
				/>
			</div>
			<div className="art-plate-phones">
				<span className="art-plate-title">
					{m["vocabulary.lookup.soundChips"]()}
				</span>
				{keyedPhones.map(({ phone, key }) => (
					<button
						key={key}
						type="button"
						className="art-plate-phone"
						aria-pressed={selectedPhone === phone}
						onClick={() =>
							setSelectedPhone((current) => (current === phone ? null : phone))
						}
					>
						{phone}
					</button>
				))}
			</div>
		</div>
	);
}
