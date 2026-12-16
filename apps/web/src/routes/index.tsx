import { createFileRoute } from "@tanstack/react-router";
import { FALLBACK_CATALOG } from "#/features/marketing/landing-fallback";
import { MarketingShell } from "#/features/marketing/marketing-shell";
import { LandingPageMarkup } from "#/features/marketing/pages/landing-page";
import { m } from "#/paraglide/messages";

/**
 * The public front door. Lives at the route root — deliberately OUTSIDE `_app`,
 * which redirects signed-out visitors to sign-in. No AppShell, no Clerk session:
 * a visitor who has never signed up must be able to read this page.
 *
 * `MarketingShell` supplies the marketing chrome and the scoping the mockup's
 * stylesheet needs; the page supplies its own sections and closing band.
 *
 * The catalog is the static snapshot, not a fetch: the deployed database has
 * drifted from the seeded inventory (an extra "Test" section, extra questions),
 * and the front door should advertise the curated numbers, not live drift.
 * Update `FALLBACK_CATALOG` when the published inventory changes.
 */
export const Route = createFileRoute("/")({
	head: () => ({
		meta: [
			{ title: m["landing.meta.title"]() },
			{
				name: "description",
				content: m["landing.meta.description"]({
					lessons: FALLBACK_CATALOG.lessons.total,
					questions: FALLBACK_CATALOG.lessons.questions,
					scenarios: FALLBACK_CATALOG.scenarios.total,
				}),
			},
		],
	}),
	component: LandingPage,
});

function LandingPage() {
	return (
		<MarketingShell>
			<LandingPageMarkup />
		</MarketingShell>
	);
}
