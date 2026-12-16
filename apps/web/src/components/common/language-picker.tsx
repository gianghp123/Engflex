import { Languages } from "lucide-react";
import { useState } from "react";
import { LanguageSelect } from "#/components/common/language-select";
import { SubmitButton } from "#/components/common/submit-button";
import { Button } from "#/components/ui/button";
import { FieldDescription, FieldLabel } from "#/components/ui/field";
import {
	Popover,
	PopoverContent,
	PopoverTrigger,
} from "#/components/ui/popover";
import { explanationLanguage } from "#/lib/language/explanation-language";
import { m } from "#/paraglide/messages";

/**
 * The explanation-language picker: a trigger that opens the shared
 * LanguageSelect. Mounted only by the topbar's global control
 * (`ExplanationLanguageControl`) — surfaces never mount their own.
 */
export function LanguagePicker({
	open,
	onOpenChange,
	onConfirm,
	triggerLabel,
}: {
	open: boolean;
	onOpenChange: (open: boolean) => void;
	onConfirm: (code: string) => void;
	/** Label for the shared global control; omitted for an icon-only trigger. */
	triggerLabel?: string;
}) {
	return (
		<Popover open={open} onOpenChange={onOpenChange}>
			<PopoverTrigger asChild>
				<Button
					type="button"
					variant="secondary"
					size={triggerLabel ? "sm" : "icon-sm"}
					aria-label={triggerLabel ?? m["common.language.trigger"]()}
				>
					<Languages />
					{triggerLabel ? (
						<span className="hidden sm:inline">{triggerLabel}</span>
					) : null}
				</Button>
			</PopoverTrigger>
			<PopoverContent align="end" className="w-[min(18rem,calc(100vw-2rem))]">
				{/* key resets the draft on every open — the house pattern for
				    resetting state on an entity change, instead of an effect. */}
				<LanguagePickerForm
					key={open ? "open" : "closed"}
					onConfirm={onConfirm}
				/>
			</PopoverContent>
		</Popover>
	);
}

function LanguagePickerForm({
	onConfirm,
}: {
	onConfirm: (code: string) => void;
}) {
	const [code, setCode] = useState(explanationLanguage);

	return (
		<div className="flex flex-col gap-3">
			<div className="flex flex-col gap-2">
				<FieldLabel htmlFor="explanation-language">
					{m["common.language.label"]()}
				</FieldLabel>
				<LanguageSelect
					id="explanation-language"
					value={code}
					onValueChange={setCode}
				/>
				<FieldDescription>{m["common.language.hint"]()}</FieldDescription>
			</div>
			<SubmitButton type="button" size="sm" onClick={() => onConfirm(code)}>
				{m["common.actions.save"]()}
			</SubmitButton>
		</div>
	);
}
