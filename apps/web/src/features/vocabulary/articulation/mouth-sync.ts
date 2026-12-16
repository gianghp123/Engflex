// Copied from engclaw @ 1afe29e (GPL-3.0) — private graduation project, not published (spec D12).
/** Lines the mouth animation up with played speech. Pure apart from the phonemizer lookup. */
import {
	type ArticulationFrame,
	articulationFrames,
	scaleFrames,
} from "./poses";

/** A clip that has just started playing. */
export interface Playback {
	text: string;
	/** `text` is a single IPA sound rather than written words. */
	ipa?: boolean;
	samples: Float32Array;
	sampleRate: number;
	/** Playback speed; 1 is normal. */
	rate: number;
}

/** Quieter than this share of the clip's peak counts as silence. */
const SILENCE = 0.04;

/**
 * When the voice in a clip starts and how long it lasts. Generated speech is padded with silence
 * (short sounds most of all), and the mouth must not move through it.
 */
export function voicedSpan({
	samples,
	sampleRate,
	rate,
}: Pick<Playback, "samples" | "sampleRate" | "rate">): {
	delayMs: number;
	durationMs: number;
} {
	let peak = 0;
	for (const x of samples) peak = Math.max(peak, Math.abs(x));
	let from = 0;
	let to = samples.length;
	if (peak > 0) {
		const floor = peak * SILENCE;
		while (Math.abs(samples[from]) < floor) from++;
		while (Math.abs(samples[to - 1]) < floor) to--;
	}
	const ms = (n: number): number => (n / sampleRate / rate) * 1000;
	return { delayMs: ms(from), durationMs: ms(to - from) };
}

/** Shortest closed-mouth moment before a movement, so it is seen to start. */
const MIN_LEAD_MS = 150;
/** Pause before a replayed movement, and after one before the held pose comes back. */
const REPLAY_LEAD_MS = 350;
const AFTER_MS = 400;
/** A replay without audio is slowed to at least this long, so a single sound can be followed. */
const MIN_REPLAY_MS = 900;

const closed = (ms: number): ArticulationFrame => ({
	...articulationFrames([])[0],
	ms,
});

/**
 * The frames of one movement. `delayMs` and `durationMs` place it on a playing clip. With
 * `holdPhones` the diagram does not stay closed: it comes to rest on the last of those sounds,
 * and every requested movement (`playId` above 0) starts from a closed mouth, otherwise a single
 * sound that is already on screen would not appear to move.
 */
export function movement(
	phones: readonly string[],
	{
		playId,
		delayMs,
		durationMs,
		holdPhones,
	}: {
		playId: number;
		delayMs?: number;
		durationMs?: number;
		holdPhones?: readonly string[];
	},
): ArticulationFrame[] {
	const sounds = articulationFrames(phones).slice(0, -1);
	const held = holdPhones && articulationFrames(holdPhones).at(-2);
	const natural = sounds.reduce((sum, f) => sum + f.ms, 0);
	const asked = held && playId > 0;
	let lead = delayMs ?? 0;
	let length = durationMs;
	if (asked) {
		if (delayMs === undefined && durationMs === undefined) {
			lead = REPLAY_LEAD_MS;
			length = Math.max(natural, MIN_REPLAY_MS);
		} else if (lead < MIN_LEAD_MS) {
			if (length) length = Math.max(MIN_LEAD_MS, length - (MIN_LEAD_MS - lead));
			lead = MIN_LEAD_MS;
		}
	}
	return [
		...(lead > 0 ? [closed(lead)] : []),
		...(length ? scaleFrames(sounds, length) : sounds),
		...(held
			? [...(asked ? [closed(AFTER_MS)] : []), { ...held, ms: 0 }]
			: [closed(0)]),
	];
}
