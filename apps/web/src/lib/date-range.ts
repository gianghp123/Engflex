export const RANGE_VALUES = ["all", "7d", "30d", "90d"] as const;
export type RangeParam = (typeof RANGE_VALUES)[number];

/** RFC3339 lower bound for a relative range; undefined = no bound. */
export function rangeToFrom(
	range: RangeParam,
	now = new Date(),
): string | undefined {
	if (range === "all") return undefined;
	const days = range === "7d" ? 7 : range === "30d" ? 30 : 90;
	return new Date(now.getTime() - days * 24 * 60 * 60 * 1000).toISOString();
}
