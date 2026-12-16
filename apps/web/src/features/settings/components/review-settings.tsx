import {
	MaxMaximumInterval,
	MaxNewPerDay,
	MaxRequestRetention,
	MaxReviewsPerDay,
	MinMaximumInterval,
	MinNewPerDay,
	MinRequestRetention,
	MinReviewsPerDay,
	type UpdateUserSettings,
} from "@engflex/contracts";
import { toast } from "sonner";
import { QueryErrorCard } from "#/components/common/query-error-card";
import {
	useUpdateUserSettings,
	useUserSettings,
} from "#/features/profiles/queries";
import { m } from "#/paraglide/messages";
import { NumberSettingRow } from "./number-setting-row";
import { SettingsSection } from "./settings-section";

/**
 * The review schedule section: daily caps and the FSRS memory knobs, all read
 * and written through the central user_settings row (GET/PUT
 * /profiles/settings). The server owns the bounds; the generated constants
 * keep the inputs and its clamp in step.
 */
export function ReviewSettings() {
	const settings = useUserSettings();
	const update = useUpdateUserSettings();

	if (settings.isError) {
		return (
			<QueryErrorCard
				title={m["settings.review.loadError"]()}
				onRetry={() => void settings.refetch()}
				pending={settings.isFetching}
			/>
		);
	}

	const current = settings.data;

	async function commit(patch: Partial<UpdateUserSettings>) {
		if (!current) return;
		try {
			await update.mutateAsync({
				newPerDay: current.newPerDay,
				reviewsPerDay: current.reviewsPerDay,
				requestRetention: current.requestRetention,
				maximumInterval: current.maximumInterval,
				...patch,
			});
		} catch (error) {
			toast.error(m["common.toast.error"]());
			throw error;
		}
	}

	return (
		<SettingsSection
			title={m["settings.review.title"]()}
			hint={m["settings.review.hint"]()}
			pending={settings.isPending || !current}
			skeleton={
				<div className="flex flex-col gap-5 p-4">
					{[0, 1, 2, 3].map((slot) => (
						<div key={slot} className="flex items-center justify-between gap-6">
							<div className="flex flex-1 flex-col gap-1.5">
								<div className="skeleton h-4 w-40" />
								<div className="skeleton h-3 w-64 max-w-full" />
							</div>
							<div className="skeleton h-9 w-24" />
						</div>
					))}
				</div>
			}
		>
			{current ? (
				<>
					<NumberSettingRow
						label={m["settings.review.newPerDay.label"]()}
						hint={m["settings.review.newPerDay.hint"]()}
						value={current.newPerDay}
						min={MinNewPerDay}
						max={MaxNewPerDay}
						pending={update.isPending}
						onCommit={(newPerDay) => commit({ newPerDay })}
					/>
					<NumberSettingRow
						label={m["settings.review.reviewsPerDay.label"]()}
						hint={m["settings.review.reviewsPerDay.hint"]()}
						value={current.reviewsPerDay}
						min={MinReviewsPerDay}
						max={MaxReviewsPerDay}
						pending={update.isPending}
						onCommit={(reviewsPerDay) => commit({ reviewsPerDay })}
					/>
					<NumberSettingRow
						label={m["settings.review.requestRetention.label"]()}
						hint={m["settings.review.requestRetention.hint"]()}
						value={current.requestRetention}
						min={MinRequestRetention}
						max={MaxRequestRetention}
						step={0.01}
						roundTo={100}
						pending={update.isPending}
						onCommit={(requestRetention) => commit({ requestRetention })}
					/>
					<NumberSettingRow
						label={m["settings.review.maximumInterval.label"]()}
						hint={m["settings.review.maximumInterval.hint"]()}
						value={current.maximumInterval}
						min={MinMaximumInterval}
						max={MaxMaximumInterval}
						pending={update.isPending}
						onCommit={(maximumInterval) => commit({ maximumInterval })}
					/>
				</>
			) : null}
		</SettingsSection>
	);
}
