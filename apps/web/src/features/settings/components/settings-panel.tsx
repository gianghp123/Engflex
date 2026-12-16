import { ReviewSettings } from "./review-settings";

/**
 * Settings page body: a plain single-column stack of sections — no sidebar
 * while the list is small. A future setting lives as a row inside an existing
 * section or as a new <SettingsSection> appended here.
 */
export function SettingsPanel() {
	return (
		<div className="mx-auto flex w-full max-w-3xl flex-col gap-8">
			<ReviewSettings />
		</div>
	);
}
