import { Layers, LayoutGrid } from "lucide-react";
import { Button } from "#/components/ui/button";
import { storyViewPreferences } from "#/features/stories/store";
import { m } from "#/paraglide/messages";

export function StoryViewSwitcher() {
	const [{ mode }, set] = storyViewPreferences.usePreferences();
	return (
		<div className="flex shrink-0 gap-1 rounded-xl border border-border bg-card p-1">
			<Button
				type="button"
				size="sm"
				variant={mode === "3d" ? "secondary" : "ghost"}
				aria-pressed={mode === "3d"}
				onClick={() => set({ mode: "3d" })}
			>
				<Layers className="size-4" />
				{m["stories.view.shelf3d"]()}
			</Button>
			<Button
				type="button"
				size="sm"
				variant={mode === "grid" ? "secondary" : "ghost"}
				aria-pressed={mode === "grid"}
				onClick={() => set({ mode: "grid" })}
			>
				<LayoutGrid className="size-4" />
				{m["stories.view.grid"]()}
			</Button>
		</div>
	);
}
