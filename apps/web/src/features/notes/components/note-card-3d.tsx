import { NoteMaxLength, type SavedItem } from "@engflex/contracts";
import { Link } from "@tanstack/react-router";
import { cn } from "cn";
import { useState } from "react";
import { toast } from "sonner";
import { APP_ROUTES } from "#/app/app-route";
import { CardShell } from "#/components/common/card-shell";
import { SubmitButton } from "#/components/common/submit-button";
import { Badge } from "#/components/ui/badge";
import { Button } from "#/components/ui/button";
import { Textarea } from "#/components/ui/textarea";
import {
	useRemoveSavedItem,
	useUpdateSavedNote,
} from "#/features/bookmarks/queries";
import type { BookmarkTarget } from "#/features/bookmarks/service";
import { m } from "#/paraglide/messages";
import { getLocale } from "#/paraglide/runtime";
import type { NoteKind } from "../types";

const kindLabels: Record<NoteKind, () => string> = {
	vocab: () => m["notes.tabs.vocab"](),
	lesson: () => m["notes.tabs.lesson"](),
	video: () => m["notes.tabs.video"](),
	story: () => m["notes.tabs.story"](),
};

function toTarget(
	kind: NoteKind,
	id: string,
): BookmarkTarget | { vocabId: string } {
	if (kind === "vocab") return { vocabId: id };
	if (kind === "lesson") return { lessonId: id };
	if (kind === "video") return { videoExerciseId: id };
	return { storyId: id };
}

function contentLink(item: SavedItem, id: string) {
	if (item.lesson)
		return {
			to: APP_ROUTES.LESSONS.DETAIL,
			params: { slug: item.lesson.slug },
		};
	if (item.story)
		return { to: APP_ROUTES.STORIES.DETAIL, params: { slug: item.story.slug } };
	if (item.videoExercise)
		return {
			to: APP_ROUTES.VIDEOS.SHADOWING,
			params: { slug: item.videoExercise.slug },
			search: { view: "watch" as const },
		};
	if (item.vocabularyItem)
		return {
			to: APP_ROUTES.VOCABULARY.DETAIL,
			params: { itemId: id },
		};
}

export function NoteCard3D({
	item,
	kind,
	id,
}: {
	item: SavedItem;
	kind: NoteKind;
	id: string;
}) {
	const [showNote, setShowNote] = useState(false);
	const [editing, setEditing] = useState(false);
	const [draft, setDraft] = useState("");
	const update = useUpdateSavedNote();
	const remove = useRemoveSavedItem();
	const link = contentLink(item, id);
	const title =
		item.lesson?.title ??
		item.videoExercise?.title ??
		item.story?.title ??
		item.vocabularyItem?.term ??
		m["notes.card.unavailable"]();
	const summary =
		item.lesson?.description ??
		item.videoExercise?.description ??
		item.vocabularyItem?.definition;
	const date = new Intl.DateTimeFormat(getLocale(), {
		dateStyle: "medium",
	}).format(new Date(item.createdAt));
	const onError = () => toast.error(m["notes.toast.error"]());

	function save(note: string) {
		update.mutate(
			{ target: toTarget(kind, id), note },
			{
				onSuccess: () => {
					setEditing(false);
					toast.success(m["notes.toast.saved"]());
				},
				onError,
			},
		);
	}

	async function removeItem() {
		if (
			kind === "vocab" &&
			!window.confirm(m["notes.actions.confirmUnsaveWord"]())
		) {
			return;
		}
		try {
			await remove.mutateAsync(toTarget(kind, id));
			toast.success(m["notes.toast.removed"]());
		} catch {
			onError();
		}
	}

	return (
		<CardShell className="relative flex min-h-64 flex-col gap-3 rounded-2xl border p-5">
			<button
				type="button"
				aria-label={
					showNote
						? m["notes.actions.flipBack"]()
						: m["notes.actions.flipNote"]()
				}
				className="absolute inset-0 z-10 cursor-pointer rounded-2xl focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
				disabled={update.isPending}
				onClick={() => {
					setShowNote(!showNote);
					setEditing(false);
				}}
			/>
			<div className="flex flex-wrap items-center justify-between gap-2">
				<Badge variant="outline">{kindLabels[kind]()}</Badge>
				<span className="text-xs text-muted-foreground">
					{m["notes.card.savedDatePrefix"]()} {date}
				</span>
			</div>
			<h2 className="text-base font-bold">{title}</h2>
			<div className="pointer-events-none relative z-20 [perspective:1200px]">
				<div
					className={cn(
						"grid [transform-style:preserve-3d] motion-safe:transition-transform motion-safe:duration-500",
						showNote && "[transform:rotateY(180deg)]",
					)}
				>
					<div
						inert={!showNote}
						className="col-start-1 row-start-1 space-y-2 [backface-visibility:hidden] [transform:rotateY(180deg)]"
					>
						<p className="text-xs font-semibold">
							{m["notes.card.personalNoteLabel"]()}
						</p>
						{editing ? (
							<>
								<Textarea
									className="pointer-events-auto"
									aria-label={m["notes.card.personalNoteLabel"]()}
									value={draft}
									maxLength={NoteMaxLength}
									onChange={(event) => setDraft(event.target.value)}
								/>
								<div className="flex justify-end gap-2 *:pointer-events-auto">
									<Button
										size="sm"
										variant="ghost"
										disabled={update.isPending}
										onClick={() => setEditing(false)}
									>
										{m["notes.actions.cancel"]()}
									</Button>
									<SubmitButton
										size="sm"
										pending={update.isPending}
										onClick={() => save(draft)}
									>
										{m["notes.actions.save"]()}
									</SubmitButton>
								</div>
							</>
						) : (
							<>
								<p className="whitespace-pre-wrap break-words text-sm">
									{item.note || m["notes.card.emptyNote"]()}
								</p>
								<div className="flex flex-wrap gap-2 *:pointer-events-auto">
									<Button
										size="sm"
										variant="outline"
										disabled={update.isPending}
										onClick={() => {
											setDraft(item.note ?? "");
											setEditing(true);
										}}
									>
										{m["notes.actions.editNote"]()}
									</Button>
									{item.note && (
										<SubmitButton
											size="sm"
											variant="ghost"
											pending={update.isPending}
											onClick={() => save("")}
										>
											{m["notes.actions.clearNote"]()}
										</SubmitButton>
									)}
								</div>
							</>
						)}
					</div>
					<div
						inert={showNote}
						className="col-start-1 row-start-1 space-y-2 [backface-visibility:hidden]"
					>
						{summary && (
							<p className="line-clamp-2 text-sm text-muted-foreground">
								{summary}
							</p>
						)}
						<p className="line-clamp-2 text-sm italic">
							{item.note || m["notes.card.emptyNote"]()}
						</p>
					</div>
				</div>
			</div>
			<div className="pointer-events-none relative z-20 mt-auto flex flex-wrap items-center gap-2 *:pointer-events-auto">
				{link && (
					<Button asChild size="sm">
						<Link {...link}>{m["notes.actions.openContent"]()}</Link>
					</Button>
				)}
				<SubmitButton
					size="sm"
					variant="ghost"
					pending={remove.isPending}
					disabled={update.isPending}
					onClick={() => void removeItem()}
				>
					{m["notes.actions.unsave"]()}
				</SubmitButton>
			</div>
		</CardShell>
	);
}
