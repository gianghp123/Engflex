import type { LandingCatalog } from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { api } from "#/lib/api";

/** Public landing read model. No Clerk token: the route is anonymous. */
export function getLandingCatalog(): Promise<LandingCatalog> {
	return api<LandingCatalog>(API_ROUTES.MARKETING.LANDING, undefined, {
		withCredentials: false,
	});
}
