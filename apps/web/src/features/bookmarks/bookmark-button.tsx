import { Bookmark } from "lucide-react";
import { toast } from "sonner";
import { SubmitButton } from "#/components/common/submit-button";
import { m } from "#/paraglide/messages";
import {
	useContentBookmarks,
	useRemoveSavedItem,
	useSaveContentBookmark,
} from "./queries";
import { type BookmarkTarget, targetKey } from "./service";

export function BookmarkButton(
	props:
		| { lessonId: string }
		| { videoExerciseId: string }
		| { storyId: string },
) {
	const target = props as BookmarkTarget;
	const bookmarks = useContentBookmarks(target);
	const save = useSaveContentBookmark();
	const remove = useRemoveSavedItem();
	const saved =
		bookmarks.data?.some((b) => targetKey(b) === targetKey(target)) ?? false;
	const onError = () => toast.error(m["notes.toast.error"]());

	return (
		<SubmitButton
			size="sm"
			variant="outline"
			aria-pressed={saved}
			pending={bookmarks.isPending || save.isPending || remove.isPending}
			onClick={() => {
				if (bookmarks.isError) {
					void bookmarks.refetch();
				} else if (saved) {
					remove.mutate(target, { onError });
				} else {
					save.mutate(target, { onError });
				}
			}}
		>
			<Bookmark
				data-icon="inline-start"
				fill={saved ? "currentColor" : "none"}
			/>
			{bookmarks.isError
				? m["notes.actions.retry"]()
				: saved
					? m["notes.actions.unsave"]()
					: m["notes.actions.bookmark"]()}
		</SubmitButton>
	);
}
