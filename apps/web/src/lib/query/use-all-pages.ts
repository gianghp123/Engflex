import type { Pagination } from "@engflex/contracts";
import { useQuery } from "@tanstack/react-query";

export interface ServerPage<T> {
	items: T[];
	pagination: Pagination;
}

/**
 * Walks the server's own pagination: page 1, then every page up to
 * `pagination.totalPages`. The caller supplies the page size from the
 * generated contract — never a "big enough" client constant. Use this only
 * for small taxonomies that feed a picker; a real list page belongs in the
 * paged DataTable instead.
 */
export function useAllPages<T>(
	queryKey: readonly unknown[],
	fetchPage: (page: number) => Promise<ServerPage<T>>,
) {
	return useQuery({
		queryKey,
		queryFn: async () => {
			const first = await fetchPage(1);
			const items = [...first.items];
			for (let page = 2; page <= first.pagination.totalPages; page++) {
				const next = await fetchPage(page);
				items.push(...next.items);
			}
			return items;
		},
	});
}
