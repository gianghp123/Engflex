import type { UsageItem } from "@engflex/contracts";
import { useState } from "react";

/**
 * Drives a delete-confirm flow whose dialog shows the delete-impact block.
 * The row's usage counts live only on the detail endpoint (GetByID/GetDetail
 * with isAdmin=true), never on the list the row came from, so opening the
 * dialog fetches detail first and the dialog renders the counts once they
 * arrive.
 */
export function useDeleteWithUsage<T extends { id: string }>(
	fetchUsage: (id: string) => Promise<UsageItem[] | null | undefined>,
) {
	const [target, setTarget] = useState<T | null>(null);
	const [usage, setUsage] = useState<UsageItem[] | null>(null);

	function open(row: T) {
		setTarget(row);
		setUsage(null);
		void fetchUsage(row.id).then((result) => setUsage(result ?? null));
	}

	function close() {
		setTarget(null);
		setUsage(null);
	}

	return { target, usage, open, close };
}
