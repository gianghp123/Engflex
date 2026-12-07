import { useMatchRoute } from "@tanstack/react-router";
import { MessageCircle, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { APP_ROUTES } from "#/app/app-route";
import { Button } from "#/components/ui/button";
import { ChatRoom } from "#/features/chat/components/chat-room";
import { m } from "#/paraglide/messages";

/** The community room as an app-wide floating launcher instead of a
 *  dedicated page: one connection, reachable from anywhere, instead of a
 *  sidebar entry that navigates away from whatever the learner was doing. */
export function ChatBubble() {
	const [open, setOpen] = useState(false);
	const containerRef = useRef<HTMLDivElement>(null);
	const matchRoute = useMatchRoute();
	// A live, timed TOEIC/IELTS exam-taking screen, but not its result review
	// page — only the timed screen is a declared "focus mode" (its own fixed
	// inset-0 overlay), and the bubble has no business floating on top of
	// that.
	const isFocusedExamSession =
		!!matchRoute({ to: APP_ROUTES.EXAMS.TOEIC.SESSION }) ||
		!!matchRoute({ to: APP_ROUTES.EXAMS.IELTS.SESSION });

	useEffect(() => {
		if (!open) return;
		function onKeyDown(event: KeyboardEvent) {
			if (event.key === "Escape") setOpen(false);
		}
		function onPointerDown(event: PointerEvent) {
			if (!containerRef.current?.contains(event.target as Node)) {
				setOpen(false);
			}
		}
		document.addEventListener("keydown", onKeyDown);
		document.addEventListener("pointerdown", onPointerDown);
		return () => {
			document.removeEventListener("keydown", onKeyDown);
			document.removeEventListener("pointerdown", onPointerDown);
		};
	}, [open]);

	if (isFocusedExamSession) return null;

	return (
		<div
			ref={containerRef}
			className="fixed right-5 bottom-28 z-50 flex flex-col items-end gap-3"
		>
			{open ? (
				<div className="h-[480px] max-h-[calc(100dvh-12rem)] w-[360px] max-w-[calc(100vw-2.5rem)]">
					<ChatRoom onClose={() => setOpen(false)} />
				</div>
			) : null}
			<Button
				type="button"
				size="icon"
				className="size-14 rounded-full shadow-lg"
				aria-label={m["chat.title"]()}
				aria-expanded={open}
				onClick={() => setOpen((current) => !current)}
			>
				{open ? <X className="size-6" /> : <MessageCircle className="size-6" />}
			</Button>
		</div>
	);
}
