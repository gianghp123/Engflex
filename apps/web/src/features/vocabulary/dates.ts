/** A word is due once its FSRS due instant has arrived — a timestamp
 *  comparison, so learning-step cards due minutes from now already read
 *  as due here exactly as the session queue reports them. */
export function isDue(srsDueAt: string | undefined, now = new Date()): boolean {
	if (!srsDueAt) return false;
	return new Date(srsDueAt).getTime() <= now.getTime();
}

/** Minutes until a due instant — negative once overdue. Drives the
 *  grade-button captions ("→ 10 phút" vs "→ 4 ngày") and the session's
 *  learning-step re-queue (≤ 15 min ⇒ re-serve the card in-session). */
export function dueInMinutes(due: string, now = new Date()): number {
	return Math.round((new Date(due).getTime() - now.getTime()) / 60_000);
}

/** Maturity is derived, never stored: a card whose review interval has
 *  grown past 21 days (engclaw's MATURE_DAYS, now FSRS-maintained) reads as
 *  "đã thuộc". */
export const MATURE_INTERVAL_DAYS = 21;

export function isMature(
	state:
		| {
				state: string;
				srsDueAt?: string | null;
				lastReviewedAt?: string | null;
		  }
		| undefined,
): boolean {
	if (!state || state.state !== "review") return false;
	if (!state.lastReviewedAt || !state.srsDueAt) return false;
	const intervalMs =
		new Date(state.srsDueAt).getTime() -
		new Date(state.lastReviewedAt).getTime();
	return intervalMs >= MATURE_INTERVAL_DAYS * 86_400_000;
}
