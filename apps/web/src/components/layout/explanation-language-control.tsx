import { useState } from "react";
import { toast } from "sonner";
import { LanguagePicker } from "#/components/common/language-picker";
import { setExplanationLanguage } from "#/lib/language/explanation-language";
import { m } from "#/paraglide/messages";

/** The global AI explanation-language control. Per-surface pickers remain
 *  shortcuts; this is the visible place to change the setting for every AI
 *  surface at once. */
export function ExplanationLanguageControl() {
	const [open, setOpen] = useState(false);
	return (
		<LanguagePicker
			open={open}
			onOpenChange={setOpen}
			showDontAsk={false}
			triggerLabel={m["common.language.aiTrigger"]()}
			onConfirm={(code) => {
				setExplanationLanguage(code);
				setOpen(false);
				toast.success(m["common.language.changed"]());
			}}
		/>
	);
}
