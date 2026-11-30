import type { Translate, Translation } from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { api } from "#/lib/api";

export function translateSelection(payload: Translate): Promise<Translation> {
	return api<Translation>(API_ROUTES.ASSIST.TRANSLATE, {
		method: "POST",
		body: JSON.stringify(payload),
	});
}
