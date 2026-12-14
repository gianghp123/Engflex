/** A word is due once its FSRS due date has arrived. Learning-step cards
 *  carry time-of-day dues, so comparisons stay timestamp-safe at the day
 *  boundary; the hub's count is day-granular by design (the review session
 *  uses the API's minute-accurate queue). */
export function isDue(srsDueAt: string | undefined): boolean {
	if (!srsDueAt) return false;
	const today = new Date().toISOString().slice(0, 10);
	return srsDueAt.slice(0, 10) <= today;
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
