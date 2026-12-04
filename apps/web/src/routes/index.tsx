import { createFileRoute } from "@tanstack/react-router";
import { MarketingShell } from "#/features/marketing/marketing-shell";
import { LandingPageMarkup } from "#/features/marketing/pages/landing-page";
import { getLandingCatalog } from "#/features/marketing/service";
import { m } from "#/paraglide/messages";

/**
 * The public front door. Lives at the route root — deliberately OUTSIDE `_app`,
 * which redirects signed-out visitors to sign-in. No AppShell, no Clerk session:
 * a visitor who has never signed up must be able to read this page.
 *
 * `MarketingShell` supplies the marketing chrome and the scoping the mockup's
 * stylesheet needs; the page supplies its own sections and closing band.
 *
 * The catalog is public, so the loader asks for it without credentials. A
 * failure or an unseeded database falls back to the page's static snapshot
 * rather than taking the front door down.
 */
export const Route = createFileRoute("/")({
	loader: async () => {
		const catalog = await getLandingCatalog().catch(() => null);
		if (!catalog) return null;
		if (catalog.lessons.total === 0 && catalog.scenarios.total === 0) {
			return null;
		}
		return catalog;
	},
	head: ({ loaderData }) => ({
		meta: [
			{ title: m["landing.meta.title"]() },
			{
				name: "description",
				content: loaderData
					? m["landing.meta.description"]({
							lessons: loaderData.lessons.total,
							questions: loaderData.lessons.questions,
							scenarios: loaderData.scenarios.total,
						})
					: m["landing.meta.descriptionFallback"](),
			},
		],
	}),
	component: LandingPage,
});

function LandingPage() {
	const catalog = Route.useLoaderData();
	return (
		<MarketingShell>
			<LandingPageMarkup catalog={catalog} />
		</MarketingShell>
	);
}
