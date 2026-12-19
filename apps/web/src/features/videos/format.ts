import { getLocale } from "#/paraglide/runtime";

export function formatDuration(seconds: number): string {
	const total = Math.max(0, Math.round(seconds));
	const h = Math.floor(total / 3600);
	const m = Math.floor((total % 3600) / 60);
	const s = String(total % 60).padStart(2, "0");
	return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${s}` : `${m}:${s}`;
}

export function formatViews(views: number): string {
	return new Intl.NumberFormat(getLocale()).format(views);
}

/**
 * Finds the transcript line covering `time` (seconds) during continuous
 * playback. Returns null if `time` is outside every line's span.
 */
export function findTranscriptIndexAt(
	transcripts: { startTimestamp: number; endTimestamp: number }[],
	time: number,
): number | null {
	const index = transcripts.findIndex(
		(line) => time >= line.startTimestamp && time < line.endTimestamp,
	);
	return index >= 0 ? index : null;
}
