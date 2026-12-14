import { cn } from "cn";
import {
	type DefinitionLanguage,
	setDefinitionLanguage,
	useDefinitionLanguage,
} from "#/features/vocabulary/definition-language";
import { m } from "#/paraglide/messages";

const OPTIONS: DefinitionLanguage[] = ["en", "vi"];

/** Dictionary definition language, separate from the app/explanation locale. */
export function DefinitionLanguageToggle({
	className,
}: {
	className?: string;
}) {
	const language = useDefinitionLanguage();
	return (
		<fieldset
			aria-label={m["vocabulary.definitionLanguage.label"]()}
			className={cn(
				"m-0 inline-flex items-center gap-0.5 rounded-full border border-border bg-card p-0.5",
				className,
			)}
		>
			{OPTIONS.map((code) => (
				<button
					key={code}
					type="button"
					aria-pressed={language === code}
					title={
						code === "en"
							? m["vocabulary.definitionLanguage.english"]()
							: m["vocabulary.definitionLanguage.vietnamese"]()
					}
					className={cn(
						"rounded-full px-2 py-0.5 text-[11px] font-bold transition-colors",
						language === code
							? "bg-primary text-primary-foreground"
							: "text-muted-foreground hover:text-foreground",
					)}
					onClick={() => setDefinitionLanguage(code)}
				>
					{code === "en"
						? m["vocabulary.definitionLanguage.en"]()
						: m["vocabulary.definitionLanguage.vi"]()}
				</button>
			))}
		</fieldset>
	);
}
