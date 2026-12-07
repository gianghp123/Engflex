import { createFileRoute, redirect } from "@tanstack/react-router";
import { APP_ROUTES } from "#/app/app-route";

// The community room moved from a dedicated page to the floating chat
// bubble (mounted app-wide in AppShell). This keeps old /chat bookmarks and
// shared links landing on a real page instead of a bare 404.
export const Route = createFileRoute("/_app/chat")({
	beforeLoad: () => {
		throw redirect({ to: APP_ROUTES.HOME });
	},
});
