import { Link } from "@tanstack/react-router";
import { Sparkles } from "lucide-react";
import { APP_ROUTES } from "#/app/app-route";
import { useEntitlements } from "#/features/payments/entitlements";
import { m } from "#/paraglide/messages";

/** Header credit meter: remaining AI credits, linking to the usage page.
 *  Renders nothing until the entitlements load (or when signed out, where
 *  the query 401s and stays empty). Admins hold unlimited credits: the pill
 *  shows the Unlimited label, never a numeric 0. */
export function CreditsPill() {
	const { data } = useEntitlements();
	if (!data) return null;
	const unlimited = data.plan === "admin";
	const label = unlimited
		? m["payments.entitlements.unlimited"]()
		: m["payments.entitlements.pill"]({
				remaining: data.credits.remaining,
			});
	return (
		<Link
			to={APP_ROUTES.PAYMENTS.USAGE}
			aria-label={label}
			className="flex h-8 shrink-0 items-center gap-1 whitespace-nowrap rounded-full border bg-card px-2.5 text-xs shadow-xs hover:bg-accent"
		>
			<Sparkles
				aria-hidden
				className="size-3.5 shrink-0 text-muted-foreground"
			/>
			<span className="tabular-nums sm:hidden">{label}</span>
			<span className="hidden tabular-nums sm:inline">{label}</span>
		</Link>
	);
}
