import type { Checkout } from "@engflex/contracts";
import { useMutation, useQuery } from "@tanstack/react-query";
import {
	getPricingCatalog,
	getSepayStatus,
	startCheckout,
	startSepayCheckout,
} from "#/features/payments/service";

/** Exported so a completed checkout can invalidate `me` — paying is the one
 *  thing that changes entitlements from outside this module. */
export const PAYMENT_QUERY_KEYS = {
	pricingCatalog: ["pricing", "catalog"] as const,
	sepayStatus: (reference: string) =>
		["payments", "sepay", "status", reference] as const,
};

const keys = PAYMENT_QUERY_KEYS;

export function usePricingCatalog() {
	return useQuery({
		queryKey: keys.pricingCatalog,
		queryFn: getPricingCatalog,
	});
}

export function useStartCheckout() {
	return useMutation({
		mutationFn: (body: Checkout) => startCheckout(body),
	});
}

export function useStartSepayCheckout() {
	return useMutation({
		mutationFn: (body: Checkout) => startSepayCheckout(body),
	});
}

/** Polls a SePay checkout's status every 3s while pending — there's no
 *  redirect to land on once paid (see SepayCheckoutSession), so the
 *  frontend is the one watching for the webhook's result to land.
 *  `enabled` lets the caller stop polling once the dialog closes. */
export function useSepayStatus(reference: string | null, enabled: boolean) {
	return useQuery({
		queryKey: keys.sepayStatus(reference ?? "none"),
		queryFn: () => getSepayStatus(reference ?? ""),
		enabled: enabled && Boolean(reference),
		refetchInterval: (query) =>
			query.state.data?.status === "pending" ? 3000 : false,
	});
}
