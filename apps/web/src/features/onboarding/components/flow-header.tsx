import { cn } from "cn";

import { Logo } from "#/components/common/logo";
import { m } from "#/paraglide/messages";

export function FlowHeader({ className }: { className?: string }) {
	return (
		<div className={cn("flex min-w-0 items-center gap-3 p-4", className)}>
			<Logo variant="mark" />
			<div
				data-testid="flow-header-copy"
				className="flex min-w-0 flex-col leading-tight"
			>
				<span className="text-sm font-bold tracking-tight">
					{m["common.brand.appName"]()}
				</span>
				<span className="truncate text-[11px] text-muted-foreground">
					{m["onboarding.tagline"]()}
				</span>
			</div>
		</div>
	);
}
