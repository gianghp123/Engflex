import { SlidersHorizontal } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { SubmitButton } from "#/components/common/submit-button";
import { Input } from "#/components/ui/input";
import {
	useUpdateUserSettings,
	useUserSettings,
} from "#/features/profiles/queries";
import { m } from "#/paraglide/messages";

/** The hub's collapsible daily-limits row: two steppers saved to the
 *  central user_settings row (GET/PUT /profiles/settings). The number
 *  bounds live server-side (CHECK + binding tags); the inputs only coerce. */
export function ReviewSettingsRow() {
	const [open, setOpen] = useState(false);
	const settings = useUserSettings();
	const save = useUpdateUserSettings();
	const [newPerDay, setNewPerDay] = useState<string | null>(null);
	const [reviewsPerDay, setReviewsPerDay] = useState<string | null>(null);

	if (settings.isError) {
		return (
			<p className="text-xs font-medium text-muted-foreground">
				{m["vocabulary.limits.loadError"]()}
			</p>
		);
	}
	const data = settings.data;
	const effectiveNew = newPerDay ?? String(data?.newPerDay ?? "");
	const effectiveReviews = reviewsPerDay ?? String(data?.reviewsPerDay ?? "");

	function saveLimits() {
		save.mutate(
			{
				newPerDay: Number(effectiveNew),
				reviewsPerDay: Number(effectiveReviews),
			},
			{
				onSuccess: () => {
					setNewPerDay(null);
					setReviewsPerDay(null);
				},
				onError: () => toast.error(m["common.toast.error"]()),
			},
		);
	}

	return (
		<div className="surface-card flex flex-col gap-3 p-4">
			<button
				type="button"
				onClick={() => setOpen((value) => !value)}
				className="flex items-center gap-2 text-[11px] font-bold text-muted-foreground"
			>
				<SlidersHorizontal className="size-3.5" />
				{m["vocabulary.limits.title"]()}
			</button>
			{open && data ? (
				<div className="flex flex-wrap items-end gap-3">
					<label
						htmlFor="limits-new-per-day"
						className="flex flex-col gap-1 text-xs font-medium text-muted-foreground"
					>
						{m["vocabulary.limits.newPerDay"]()}
						<Input
							id="limits-new-per-day"
							type="number"
							className="field w-24"
							value={effectiveNew}
							min={5}
							max={100}
							onChange={(event) => setNewPerDay(event.target.value)}
						/>
					</label>
					<label
						htmlFor="limits-reviews-per-day"
						className="flex flex-col gap-1 text-xs font-medium text-muted-foreground"
					>
						{m["vocabulary.limits.reviewsPerDay"]()}
						<Input
							id="limits-reviews-per-day"
							type="number"
							className="field w-24"
							value={effectiveReviews}
							min={10}
							max={500}
							onChange={(event) => setReviewsPerDay(event.target.value)}
						/>
					</label>
					<SubmitButton
						pending={save.isPending}
						onClick={() => void saveLimits()}
					>
						{m["vocabulary.limits.save"]()}
					</SubmitButton>
				</div>
			) : null}
		</div>
	);
}
