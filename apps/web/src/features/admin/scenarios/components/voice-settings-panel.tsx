import { useEffect, useState } from "react";
import { toast } from "sonner";
import { CardShell } from "#/components/common/card-shell";
import { SubmitButton } from "#/components/common/submit-button";
import { Field, FieldLabel } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import { Skeleton } from "#/components/ui/skeleton";
import {
	useAdminVoiceSettings,
	useUpdateVoiceSettings,
} from "#/features/admin/scenarios/queries";
import { m } from "#/paraglide/messages";

export function VoiceSettingsPanel() {
	const query = useAdminVoiceSettings();
	const save = useUpdateVoiceSettings();
	const [minutes, setMinutes] = useState("15");

	useEffect(() => {
		if (query.data) {
			setMinutes(String(query.data.freeTalkMaxDurationMin));
		}
	}, [query.data]);

	if (query.isError) {
		return (
			<p className="text-sm text-destructive">
				{m["admin.scenarios.settings.loadError"]()}
			</p>
		);
	}

	return (
		<CardShell
			pending={query.isPending}
			skeleton={<Skeleton className="h-40 w-full" />}
			className="max-w-md p-4 sm:p-5"
		>
			<section className="flex flex-col gap-3">
				<h2 className="text-sm font-bold">
					{m["admin.scenarios.settings.title"]()}
				</h2>
				<p className="text-xs text-muted-foreground">
					{m["admin.scenarios.settings.description"]()}
				</p>
				<Field>
					<FieldLabel htmlFor="voice-free-talk-duration">
						{m["admin.scenarios.settings.freeTalkDuration"]()}
					</FieldLabel>
					<Input
						id="voice-free-talk-duration"
						type="number"
						min={1}
						max={15}
						value={minutes}
						onChange={(event) => setMinutes(event.target.value)}
					/>
				</Field>
				<p className="text-xs text-muted-foreground">
					{m["admin.scenarios.settings.freeTalkDurationHelp"]()}
				</p>
				<SubmitButton
					pending={save.isPending}
					onClick={() => {
						save.mutate(
							{ freeTalkMaxDurationMin: Number(minutes) },
							{
								onSuccess: () =>
									toast.success(m["admin.scenarios.settings.saved"]()),
								onError: () => toast.error(m["admin.toast.error"]()),
							},
						);
					}}
				>
					{m["admin.scenarios.settings.save"]()}
				</SubmitButton>
			</section>
		</CardShell>
	);
}
