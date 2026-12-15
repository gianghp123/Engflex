import { createFileRoute } from "@tanstack/react-router";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { WordGameHub } from "#/features/wordgame/components/word-game-hub";
import { m } from "#/paraglide/messages";

export const Route = createFileRoute("/_app/word-game/")({
	component: WordGamePage,
});

function WordGamePage() {
	useBreadcrumbs([{ label: m["nav.item.wordGame"]() }]);
	return <WordGameHub />;
}
