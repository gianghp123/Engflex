import { createFileRoute } from "@tanstack/react-router";
import { APP_ROUTES } from "#/app/app-route";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { BackButton } from "#/components/common/back-button";
import { PageLayout } from "#/components/common/page-layout";
import { ChapterPlayer } from "#/features/wordgame/components/chapter-player";
import { m } from "#/paraglide/messages";

export const Route = createFileRoute("/_app/word-game/chapter/$order")({
	component: WordGameChapterPage,
});

function WordGameChapterPage() {
	const { order } = Route.useParams();
	const parsed = Number.parseInt(order, 10);
	const valid = Number.isInteger(parsed) && parsed > 0;
	useBreadcrumbs([
		{ label: m["nav.item.wordGame"](), to: APP_ROUTES.WORD_GAME.LIST },
		{ label: m["wordgame.chapter.crumb"]({ order: valid ? parsed : 0 }) },
	]);
	if (!valid) {
		return (
			<PageLayout
				action={
					<BackButton
						to={APP_ROUTES.WORD_GAME.LIST}
						label={m["wordgame.chapter.backToMap"]()}
					/>
				}
			>
				<div className="surface-card p-6 text-center text-sm">
					{m["wordgame.chapter.notFound"]()}
				</div>
			</PageLayout>
		);
	}
	return <ChapterPlayer key={parsed} order={parsed} />;
}
