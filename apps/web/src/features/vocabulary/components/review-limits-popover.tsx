import { SlidersHorizontal } from "lucide-react";
import { toast } from "sonner";
import { SubmitButton } from "#/components/common/submit-button";
import { Input } from "#/components/ui/input";
import {
	Popover,
	PopoverContent,
	PopoverTrigger,
} from "#/components/ui/popover";
import {
	useUpdateUserSettings,
	useUserSettings,
} from "#/features/profiles/queries";
import { m } from "#/paraglide/messages";

/** The session's daily-limits popover (Anki puts deck options in the study
 *  flow). Two steppers saved to the central user_settings row; the number
 *  bounds are the server's generated constants, so the client clamp can
 *  never drift from the DB CHECK / binding tags. */
export function ReviewLimitsPopover() {
	const settings = useUserSettings();
	const save = useUpdateUserSettings();

	if (settings.isError) {
		return (
			<span className="text-xs font-medium text-muted-foreground">
				{m["vocabulary.limits.loadError"]()}
			</span>
		);
	}
	const data = settings.data;

	function saveLimits(newPerDay: number, reviewsPerDay: number) {
		save.mutate(
			{ newPerDay, reviewsPerDay },
			{ onError: () => toast.error(m["common.toast.error"]()) },
		);
	}

	return (
		<Popover>
			<PopoverTrigger asChild>
				<button
					type="button"
					aria-label={m["vocabulary.limits.title"]()}
					className="flex size-8 items-center justify-center rounded-lg border border-border text-muted-foreground transition hover:border-primary hover:text-foreground"
				>
					<SlidersHorizontal className="size-4" />
				</button>
			</PopoverTrigger>
			<PopoverContent className="w-72" align="end">
				{data ? (
					<form
						className="flex flex-col gap-3"
						onSubmit={(event) => {
							event.preventDefault();
							saveLimits(
								Number(
									(
										event.currentTarget.elements.namedItem(
											"newPerDay",
										) as HTMLInputElement
									).value,
								),
								Number(
									(
										event.currentTarget.elements.namedItem(
											"reviewsPerDay",
										) as HTMLInputElement
									).value,
								),
							);
						}}
					>
						<p className="text-xs font-bold text-muted-foreground">
							{m["vocabulary.limits.title"]()}
						</p>
						<label
							htmlFor="limits-new-per-day"
							className="flex flex-col gap-1 text-xs font-medium text-muted-foreground"
						>
							{m["vocabulary.limits.newPerDay"]()}
							<Input
								id="limits-new-per-day"
								name="newPerDay"
								type="number"
								className="field w-full"
								defaultValue={data.newPerDay}
								min={5}
								max={100}
							/>
						</label>
						<label
							htmlFor="limits-reviews-per-day"
							className="flex flex-col gap-1 text-xs font-medium text-muted-foreground"
						>
							{m["vocabulary.limits.reviewsPerDay"]()}
							<Input
								id="limits-reviews-per-day"
								name="reviewsPerDay"
								type="number"
								className="field w-full"
								defaultValue={data.reviewsPerDay}
								min={10}
							/>
						</label>
						<SubmitButton
							type="submit"
							pending={save.isPending}
							className="w-full"
						>
							{m["vocabulary.limits.save"]()}
						</SubmitButton>
					</form>
				) : (
					<div className="skeleton h-32 w-full" />
				)}
			</PopoverContent>
		</Popover>
	);
}
