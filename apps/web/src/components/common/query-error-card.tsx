import { cn } from "cn";
import { CardShell } from "#/components/common/card-shell";
import { SubmitButton } from "#/components/common/submit-button";
import { m } from "#/paraglide/messages";

/**
 * The shared inline error frame for a data surface whose query failed.
 * Distinct from ErrorPage (route-level 404/500): this renders where the
 * content would have been, with a retry that refetches instead of reloading.
 */
export function QueryErrorCard({
	title,
	body,
	onRetry,
	pending = false,
	className,
}: {
	title?: string;
	body?: string;
	onRetry?: () => void;
	pending?: boolean;
	className?: string;
}) {
	return (
		<CardShell className={cn("space-y-3 p-5", className)}>
			<div role="alert" className="space-y-3">
				{title ? <h2 className="text-base font-bold">{title}</h2> : null}
				<p className="text-sm text-muted-foreground">
					{body ?? m["common.toast.error"]()}
				</p>
				{onRetry ? (
					<SubmitButton
						type="button"
						size="sm"
						variant="outline"
						pending={pending}
						onClick={onRetry}
					>
						{m["common.actions.retry"]()}
					</SubmitButton>
				) : null}
			</div>
		</CardShell>
	);
}
