/** Parses an ISO date string from the wire, returning null for missing or
 *  invalid input instead of an Invalid Date. */
export function parseValidDate(value?: string | null): Date | null {
	if (!value) return null;
	const date = new Date(value);
	return Number.isNaN(date.getTime()) ? null : date;
}
