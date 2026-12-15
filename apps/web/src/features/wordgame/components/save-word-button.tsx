import { BookmarkCheck, BookmarkPlus } from "lucide-react";
import { SubmitButton } from "#/components/common/submit-button";
import {
	useLookupVocabulary,
	useSaveUserVocabulary,
	useUnsaveUserVocabulary,
} from "#/features/vocabulary/queries";
import { m } from "#/paraglide/messages";

export function SaveWordButton({ term }: { term: string }) {
	const lookup = useLookupVocabulary(term);
	const save = useSaveUserVocabulary();
	const unsave = useUnsaveUserVocabulary();
	const item = lookup.data?.item;
	if (!item) return null;
	if (lookup.data?.saved) {
		return (
			<SubmitButton
				type="button"
				size="sm"
				variant="outline"
				pending={unsave.isPending}
				onClick={() => unsave.mutate(item.id)}
			>
				<BookmarkCheck className="size-4" aria-hidden="true" />
				{m["wordgame.chapter.savedWord"]()}
			</SubmitButton>
		);
	}
	return (
		<SubmitButton
			type="button"
			size="sm"
			variant="outline"
			pending={save.isPending}
			onClick={() => save.mutate({ itemId: item.id })}
		>
			<BookmarkPlus className="size-4" aria-hidden="true" />
			{m["wordgame.chapter.saveWord"]()}
		</SubmitButton>
	);
}
