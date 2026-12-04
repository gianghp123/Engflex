/** One currency formatter for every payment surface. The currency always
 *  comes from the API row; never hardcode VND in a plan card. */
export function formatMoney(amount: number, currency: string): string {
	return new Intl.NumberFormat("vi-VN", {
		style: "currency",
		currency,
	}).format(amount);
}
