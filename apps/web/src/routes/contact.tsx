import { createFileRoute } from "@tanstack/react-router";
import { MarketingShell } from "#/features/marketing/marketing-shell";
import { ContactPageMarkup } from "#/features/marketing/pages/contact-page";
import { m } from "#/paraglide/messages";

/**
 * The public Contact page. Deliberately outside `_app`, like About and the
 * landing page: it is marketing copy for people who have not signed up, so
 * it must render without a Clerk session and without the app's sidebar.
 */
export const Route = createFileRoute("/contact")({
	head: () => ({
		meta: [
			{ title: m["contact.meta.title"]() },
			{ name: "description", content: m["contact.meta.description"]() },
		],
	}),
	component: ContactPage,
});

function ContactPage() {
	return (
		<MarketingShell>
			<ContactPageMarkup />
		</MarketingShell>
	);
}
