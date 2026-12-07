import { Link } from "@tanstack/react-router";
import { cn } from "cn";
import { Fragment } from "react";
import type { CrumbItem } from "#/app/breadcrumbs";
import {
	Breadcrumb,
	BreadcrumbItem,
	BreadcrumbLink,
	BreadcrumbList,
	BreadcrumbPage,
	BreadcrumbSeparator,
} from "#/components/ui/breadcrumb";

/** Only the current (last) crumb is allowed to shrink/truncate — it's the
 *  one carrying arbitrary content titles (a video/lesson/exam name), so it's
 *  the one that needs a hard stop instead of wrapping the sticky topbar
 *  taller on every long title. Earlier crumbs keep their natural size. */
export function PageCrumbs({
	items,
	className,
}: {
	items: CrumbItem[];
	className?: string;
}) {
	if (items.length === 0) return null;
	return (
		<Breadcrumb className={cn("min-w-0 flex-1", className)}>
			<BreadcrumbList className="flex-nowrap">
				{items.map((item, index) => {
					const isLast = index === items.length - 1;
					return (
						<Fragment key={`${item.to ?? ""}:${item.label}`}>
							{index > 0 ? (
								<BreadcrumbSeparator className="hidden shrink-0 opacity-50 md:block" />
							) : null}
							<BreadcrumbItem
								className={cn(
									index === 0 && items.length > 1
										? "hidden md:block"
										: isLast
											? "min-w-0 flex-1"
											: "shrink-0",
								)}
							>
								{item.to && !isLast ? (
									<BreadcrumbLink
										asChild
										className="font-medium opacity-80 hover:text-foreground hover:opacity-100"
									>
										<Link to={item.to} params={item.params}>
											{item.label}
										</Link>
									</BreadcrumbLink>
								) : (
									<BreadcrumbPage className="block truncate font-semibold">
										{item.label}
									</BreadcrumbPage>
								)}
							</BreadcrumbItem>
						</Fragment>
					);
				})}
			</BreadcrumbList>
		</Breadcrumb>
	);
}
