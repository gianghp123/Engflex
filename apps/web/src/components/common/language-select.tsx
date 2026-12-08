import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "#/components/ui/select";
import { languageDisplayName } from "#/lib/language/language-label";
import { locales } from "#/paraglide/runtime";

/**
 * The explanation-language control shared by every LLM surface. Options derive
 * from the app's configured locales — a locale added in project.inlang shows
 * up here with no code change — and the value is the BCP-47 code the API
 * resolves to a language name. Controlled: the caller owns the value so its
 * request can carry it.
 */
export function LanguageSelect({
	id,
	value,
	onValueChange,
}: {
	id?: string;
	value: string;
	onValueChange: (code: string) => void;
}) {
	return (
		<Select value={value} onValueChange={onValueChange}>
			<SelectTrigger id={id} className="w-full">
				<SelectValue />
			</SelectTrigger>
			<SelectContent>
				{locales.map((locale) => (
					<SelectItem key={locale} value={locale}>
						{languageDisplayName(locale)}
					</SelectItem>
				))}
			</SelectContent>
		</Select>
	);
}
