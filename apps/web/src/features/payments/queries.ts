import type { Checkout } from "@engflex/contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { invalidateEntitlements } from "#/features/payments/entitlements";
import {
	getPricingCatalog,
	getSepayStatus,
	startCheckout,
	startSepayCheckout,
} from "#/features/payments/service";

/** Payment-flow cache keys. Entitlement invalidation lives in
 *  `entitlements.ts` (`invalidateEntitlements`) so every access view moves
 *  under one prefix. */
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
 *  `enabled` lets the caller stop polling once the dialog closes.
 *
 *  A succeeded poll is the client's only signal that the webhook granted the
 *  plan, so it also refreshes the entitlement views here — the hook owns the
 *  key and the cache, while `service.ts` stays plain transport. */
export function useSepayStatus(reference: string | null, enabled: boolean) {
	const queryClient = useQueryClient();
	return useQuery({
		queryKey: keys.sepayStatus(reference ?? "none"),
		queryFn: async () => {
			const status = await getSepayStatus(reference ?? "");
			if (status.status === "succeeded") {
				void invalidateEntitlements(queryClient);
			}
			return status;
		},
		enabled: enabled && Boolean(reference),
		refetchInterval: (query) =>
			query.state.data?.status === "pending" ? 3000 : false,
	});
}
