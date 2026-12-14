import { useMatchRoute } from "@tanstack/react-router";
import { BookOpen } from "lucide-react";
import { useEffect, useState } from "react";
import { APP_ROUTES } from "#/app/app-route";
import { Button } from "#/components/ui/button";
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogHeader,
	DialogTitle,
	DialogTrigger,
} from "#/components/ui/dialog";
import {
	Popover,
	PopoverContent,
	PopoverTrigger,
} from "#/components/ui/popover";
import { LookupPanel } from "#/features/lookup/components/lookup-panel";
import { useIsMobile } from "#/hooks/use-mobile";
import { m } from "#/paraglide/messages";

/**
 * App-wide fast lookup: dictionary or translation. Hidden on the timed
 * exam-taking screens (same focus-mode rule as ChatBubble); Ctrl/Cmd+K opens
 * it anywhere else.
 */
export function LookupButton() {
	const matchRoute = useMatchRoute();
	const isExamSession =
		!!matchRoute({ to: APP_ROUTES.EXAMS.TOEIC.SESSION }) ||
		!!matchRoute({ to: APP_ROUTES.EXAMS.IELTS.SESSION });
	const [open, setOpen] = useState(false);
	const isMobile = useIsMobile();

	useEffect(() => {
		if (isExamSession) return;
		const onKeyDown = (event: KeyboardEvent) => {
			if (!(event.metaKey || event.ctrlKey)) return;
			if (event.key.toLowerCase() !== "k") return;
			const target = event.target;
			if (
				target instanceof HTMLElement &&
				target.closest("input, textarea, [contenteditable], select")
			) {
				return;
			}
			event.preventDefault();
			setOpen((value) => !value);
		};
		window.addEventListener("keydown", onKeyDown);
		return () => window.removeEventListener("keydown", onKeyDown);
	}, [isExamSession]);

	if (isExamSession) return null;

	const trigger = (
		<Button
			type="button"
			variant="ghost"
			size="sm"
			aria-label={m["common.lookup.trigger"]()}
			className="h-8 shrink-0 gap-1 whitespace-nowrap rounded-full border border-border bg-card px-2.5 text-xs shadow-xs hover:bg-accent hover:text-foreground dark:hover:bg-accent"
			onClick={() => setOpen(true)}
		>
			<BookOpen
				aria-hidden
				className="size-3.5 shrink-0 text-muted-foreground"
			/>
			<span className="hidden sm:inline">{m["common.lookup.pill"]()}</span>
		</Button>
	);

	if (isMobile) {
		return (
			<Dialog open={open} onOpenChange={setOpen}>
				<DialogTrigger asChild>{trigger}</DialogTrigger>
				<DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto p-0 pt-6 scrollbar-none">
					<DialogHeader className="sr-only">
						<DialogTitle>{m["common.lookup.trigger"]()}</DialogTitle>
						<DialogDescription>
							{m["common.lookup.description"]()}
						</DialogDescription>
					</DialogHeader>
					<LookupPanel onSettled={() => setOpen(false)} />
				</DialogContent>
			</Dialog>
		);
	}

	return (
		<Popover open={open} onOpenChange={setOpen}>
			<PopoverTrigger asChild>{trigger}</PopoverTrigger>
			<PopoverContent
				align="end"
				className="w-[min(22rem,calc(100vw-2rem))] p-0"
			>
				<LookupPanel onSettled={() => setOpen(false)} />
			</PopoverContent>
		</Popover>
	);
}
