import { cn } from "cn";
import { type ReactNode, useId } from "react";
import { CardShell } from "#/components/common/card-shell";

/**
 * A titled group of setting rows rendered as one card. Pending frames follow
 * the house contract: `pending` + a shape-matched `skeleton` renders inside
 * the same card frame.
 */
export function SettingsSection({
	title,
	hint,
	pending = false,
	skeleton,
	children,
}: {
	title: string;
	hint?: string;
	pending?: boolean;
	skeleton?: ReactNode;
	children?: ReactNode;
}) {
	const headingId = useId();
	return (
		<section aria-labelledby={headingId} className="flex flex-col gap-3">
			<div>
				<h2 id={headingId} className="text-base font-semibold text-foreground">
					{title}
				</h2>
				{hint ? (
					<p className="mt-0.5 text-sm text-muted-foreground">{hint}</p>
				) : null}
			</div>
			<CardShell
				surface=""
				className="divide-y divide-border overflow-hidden rounded-xl border border-border bg-card shadow-xs"
				pending={pending}
				skeleton={skeleton}
			>
				{children}
			</CardShell>
		</section>
	);
}

/** One label + description on the left, its control on the right. */
export function SettingRow({
	label,
	hint,
	labelId,
	className,
	children,
}: {
	label: string;
	hint?: string;
	labelId?: string;
	className?: string;
	children: ReactNode;
}) {
	return (
		<div
			className={cn(
				"flex flex-wrap items-center justify-between gap-x-6 gap-y-3 px-4 py-3.5",
				className,
			)}
		>
			<div className="min-w-0 flex-1 basis-56">
				<div id={labelId} className="text-sm font-medium text-foreground">
					{label}
				</div>
				{hint ? (
					<p className="mt-0.5 text-xs text-muted-foreground">{hint}</p>
				) : null}
			</div>
			<div className="shrink-0">{children}</div>
		</div>
	);
}
