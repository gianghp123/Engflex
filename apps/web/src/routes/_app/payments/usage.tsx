import type { AccessAction, UsageEventStatus } from "@engflex/contracts";
import { ACCESS_ACTION_VALUES } from "@engflex/contracts";
import { createFileRoute } from "@tanstack/react-router";
import { APP_ROUTES } from "#/app/app-route";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { BackButton } from "#/components/common/back-button";
import { PageLayout } from "#/components/common/page-layout";
import { UsagePage } from "#/features/payments/components/usage/usage-page";
import { RANGE_VALUES, type RangeParam, rangeToFrom } from "#/lib/date-range";
import { parseEnumParam, parsePage } from "#/lib/router/search-params";
import { m } from "#/paraglide/messages";

const USAGE_HISTORY_STATUSES = ["committed", "reserved"] as const;

type UsageSearch = {
	page?: number;
	action?: AccessAction;
	status?: UsageEventStatus;
	range?: RangeParam;
};

export const Route = createFileRoute("/_app/payments/usage")({
	validateSearch: (search: Record<string, unknown>): UsageSearch => ({
		page: parsePage(search.page),
		action: parseEnumParam(ACCESS_ACTION_VALUES, search.action),
		status: parseEnumParam(USAGE_HISTORY_STATUSES, search.status),
		range: parseEnumParam(RANGE_VALUES, search.range),
	}),
	component: UsageRoutePage,
});

function UsageRoutePage() {
	useBreadcrumbs([{ label: m["payments.usage.crumb"]() }]);
	const { page = 1, action, status, range = "all" } = Route.useSearch();
	const navigate = Route.useNavigate();
	return (
		<PageLayout
			action={
				<BackButton
					to={APP_ROUTES.PAYMENTS.PRICING}
					label={m["payments.usage.back"]()}
				/>
			}
		>
			<UsagePage
				page={page}
				range={range}
				filters={{ action, status, from: rangeToFrom(range) }}
				onPageChange={(next, opts) =>
					void navigate({
						search: {
							page: next,
							action,
							status,
							range: range === "all" ? undefined : range,
						},
						replace: opts?.replace,
					})
				}
				onFiltersChange={(nextRange, nextFilters) =>
					void navigate({
						search: {
							action: nextFilters.action,
							status: nextFilters.status,
							range: nextRange === "all" ? undefined : nextRange,
						},
					})
				}
			/>
		</PageLayout>
	);
}
