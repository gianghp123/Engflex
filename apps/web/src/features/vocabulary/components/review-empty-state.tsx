import type { ReviewCard, ReviewQueue } from "@engflex/contracts";
import { Link } from "@tanstack/react-router";
import { cn } from "cn";
import { Check } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { APP_ROUTES } from "#/app/app-route";
import { SubmitButton } from "#/components/common/submit-button";
import { Button } from "#/components/ui/button";
import {
	useRelearnReviews,
	type useReviewToday,
} from "#/features/vocabulary/queries";
import { m } from "#/paraglide/messages";

type TodayRow = {
	item: NonNullable<ReviewCard["item"]>;
	userState: NonNullable<ReviewCard["userState"]>;
};

/**
 * The empty session's honest state: nothing is due, but what the learner
 * graded TODAY stays reachable as a multi-select list. Picking one or more
 * words and pressing Relearn resets them (memory wiped, due immediately)
 * and starts one scoped session on exactly that selection — the server
 * serves the chosen cards directly, so a spent daily cap can never swallow
 * the request.
 */
export function ReviewEmptyState({
	today,
	onStart,
}: {
	today: ReturnType<typeof useReviewToday>;
	onStart: (queue: ReviewQueue) => void;
}) {
	const relearn = useRelearnReviews();
	const [selected, setSelected] = useState<Set<string>>(new Set());
	const rows: TodayRow[] = (today.data?.items ?? []).flatMap((card) =>
		card.item && card.userState
			? [{ item: card.item, userState: card.userState }]
			: [],
	);
	// Display order (most recent grade first) is the session order.
	const chosenIds = rows
		.map((row) => row.userState.itemId)
		.filter((id) => selected.has(id));
	const allSelected = rows.length > 0 && chosenIds.length === rows.length;

	function toggle(id: string) {
		setSelected((prev) => {
			const next = new Set(prev);
			if (next.has(id)) next.delete(id);
			else next.add(id);
			return next;
		});
	}

	function toggleAll() {
		setSelected(
			allSelected
				? new Set()
				: new Set(rows.map((row) => row.userState.itemId)),
		);
	}

	async function startRelearn() {
		if (chosenIds.length === 0) return;
		try {
			const payload = await relearn.mutateAsync(chosenIds);
			setSelected(new Set());
			onStart(payload);
		} catch {
			toast.error(m["common.toast.error"]());
		}
	}

	return (
		<div className="mx-auto flex w-full max-w-xl flex-col items-center gap-4 py-10 text-center">
			<div>
				<h2 className="text-lg font-bold text-foreground">
					{m["vocabulary.review.empty"]()}
				</h2>
				<p className="text-sm font-medium text-muted-foreground">
					{m["vocabulary.review.emptyHint"]()}
				</p>
			</div>

			{today.isPending ? (
				<div className="skeleton h-24 w-full" />
			) : rows.length > 0 ? (
				<div className="surface-card flex w-full flex-col gap-2 p-3 text-left">
					<div className="flex items-center justify-between gap-2 px-2">
						<p className="text-[11px] font-bold text-muted-foreground">
							{m["vocabulary.review.todayTitle"]()}
						</p>
						{rows.length > 1 ? (
							<button
								type="button"
								className="text-[11px] font-semibold text-primary hover:underline"
								onClick={toggleAll}
							>
								{allSelected
									? m["vocabulary.review.clearSelection"]()
									: m["vocabulary.review.selectAll"]()}
							</button>
						) : null}
					</div>
					<div className="flex max-h-80 flex-col gap-0.5 overflow-y-auto">
						{rows.map(({ item, userState }) => {
							const isSelected = selected.has(userState.itemId);
							return (
								<button
									key={userState.itemId}
									type="button"
									aria-pressed={isSelected}
									onClick={() => toggle(userState.itemId)}
									className={cn(
										"flex w-full items-center gap-3 rounded-lg px-2 py-1.5 text-left transition-colors hover:bg-accent",
										isSelected && "bg-accent",
									)}
								>
									<span
										aria-hidden="true"
										className={cn(
											"flex size-4 shrink-0 items-center justify-center rounded border-2 border-border text-primary-foreground",
											isSelected && "border-primary bg-primary",
										)}
									>
										{isSelected ? <Check className="size-3" /> : null}
									</span>
									<span className="min-w-0 flex-1">
										<span className="block truncate text-sm font-bold text-foreground">
											{item.term}
										</span>
										{item.details?.ipa ? (
											<span className="block truncate text-xs text-muted-foreground">
												/{item.details.ipa}/
											</span>
										) : null}
									</span>
								</button>
							);
						})}
					</div>
					<SubmitButton
						pending={relearn.isPending}
						disabled={chosenIds.length === 0}
						className="btn btn-primary mt-1 w-full"
						onClick={() => void startRelearn()}
					>
						{chosenIds.length === 0
							? m["vocabulary.review.relearn"]()
							: chosenIds.length === 1
								? m["vocabulary.review.relearnOne"]()
								: m["vocabulary.review.relearnMany"]({
										count: chosenIds.length,
									})}
					</SubmitButton>
				</div>
			) : null}

			<Button asChild className="btn btn-outline">
				<Link to={APP_ROUTES.VOCABULARY.LIST}>
					{m["vocabulary.review.back"]()}
				</Link>
			</Button>
		</div>
	);
}
