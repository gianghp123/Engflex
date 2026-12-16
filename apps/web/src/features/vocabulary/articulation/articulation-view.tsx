// Copied from engclaw @ 1afe29e (GPL-3.0) — private graduation project, not published (spec D12).
import { useEffect, useRef, useState } from "react";
import { usePrefersReducedMotion } from "#/hooks/use-prefers-reduced-motion";
import { m } from "#/paraglide/messages";
import "./articulation.css";
import { Mouth } from "./mouth";
import { movement } from "./mouth-sync";
import { type ArticulationFrame, REST_POSE } from "./poses";
import { Tongue } from "./tongue";
import { REST } from "./visemes";

const RESTING: ArticulationFrame = {
	phone: "",
	viseme: REST,
	pose: REST_POSE,
	ms: 0,
};

/**
 * Front-view mouth and side-view tongue, side by side and driven by one timeline so they always
 * show the same sound. `phones` animate in sequence each time `playId` changes, stretched to
 * `durationMs` when given (to match a spoken word) and starting after `delayMs`; a change of
 * `stopId` ends it early. It ends on the rest pose, or on `holdPhones` when given. With reduced
 * motion a still picture is shown instead.
 */
export function ArticulationView({
	phones,
	playId,
	delayMs,
	durationMs,
	stopId = 0,
	showProfile = false,
	holdPhones,
}: {
	phones: readonly string[];
	playId: number;
	delayMs?: number;
	durationMs?: number;
	stopId?: number;
	showProfile?: boolean;
	holdPhones?: readonly string[];
}) {
	const reduced = usePrefersReducedMotion();
	const key = phones.join(" ");
	const [frame, setFrame] = useState<ArticulationFrame>(RESTING);
	const timers = useRef<number[]>([]);
	const clear = (): void => {
		timers.current.forEach(window.clearTimeout);
		timers.current = [];
	};

	const holdKey = holdPhones?.join(" ");
	const options = { playId, delayMs, durationMs, holdPhones };

	// biome-ignore lint/correctness/useExhaustiveDependencies: keyed by the joined phone strings so array identity never restarts a movement
	useEffect(() => {
		clear();
		if (!phones.length) {
			setFrame(RESTING);
			return;
		}
		const frames = movement(phones, options);
		if (reduced) {
			const still = holdPhones ? frames.at(-1) : frames.find((f) => f.phone);
			setFrame(still ?? RESTING);
			return;
		}
		let at = 0;
		for (const f of frames) {
			timers.current.push(window.setTimeout(() => setFrame(f), at));
			at += f.ms;
		}
		return clear;
		// The keys stand in for the arrays; options is rebuilt every render.
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, [key, holdKey, playId, reduced, delayMs, durationMs]);

	// biome-ignore lint/correctness/useExhaustiveDependencies: only a new stopId ends the movement
	useEffect(() => {
		if (!stopId) return;
		clear();
		setFrame(
			holdPhones
				? (movement(holdPhones, { playId: 0, holdPhones }).at(-1) ?? RESTING)
				: RESTING,
		);
		// Only a new stop ends the movement.
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, [stopId]);

	return (
		<div className="art-view art-scope" data-testid="articulation">
			<Mouth
				viseme={frame.viseme}
				alt={m["common.articulation.mouthAlt"]({ shape: frame.viseme })}
			/>
			<Tongue pose={frame.pose} phone={frame.phone} showProfile={showProfile} />
		</div>
	);
}
