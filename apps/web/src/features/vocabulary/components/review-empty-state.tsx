import { APP_ROUTES } from "#/app/app-route";
import { SubmitButton } from "#/components/common/submit-button";
import { Button } from "#/components/ui/button";
import type {
  useForgetReview,
  useReviewToday,
} from "#/features/vocabulary/queries";
import { m } from "#/paraglide/messages";
import type { ReviewCard } from "@engflex/contracts";
import { Link } from "@tanstack/react-router";

/**
 * The empty session's honest state: no word is due, but what the learner
 * graded TODAY stays reachable — one "Học lại" per row forgets the word
 * (resets it to new + due now) and restarts the session on it. Forgetting
 * is the Anki-native way to re-drill; the scheduler is never bypassed
 * silently, the card's own record shows the reset.
 */
export function ReviewEmptyState({
  today,
  forget,
  restartSession,
}: {
  today: ReturnType<typeof useReviewToday>;
  forget: ReturnType<typeof useForgetReview>;
  restartSession: () => Promise<void>;
}) {
  const items: ReviewCard[] = today.data?.items ?? [];

  async function reforget(itemId: string) {
    await forget.mutateAsync(itemId);
    await restartSession();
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
      ) : items.length > 0 ? (
        <div className="surface-card w-full flex flex-col gap-1 p-3 text-left">
          <p className="px-2 pb-1 text-[11px] font-bold text-muted-foreground">
            {m["vocabulary.review.todayTitle"]()}
          </p>
          {items.map((card) => {
            const item = card.item;
            const userState = card.userState;
            if (!item || !userState) return null;
            return (
              <div
                key={userState.itemId}
                className="flex items-center justify-between gap-3 rounded-lg px-2 py-1.5"
              >
                <div className="min-w-0">
                  <p className="truncate text-sm font-bold text-foreground">
                    {item.term}
                  </p>
                  {item.details?.ipa ? (
                    <p className="truncate text-xs text-muted-foreground">
                      /{item.details.ipa}/
                    </p>
                  ) : null}
                </div>
                <SubmitButton
                  pending={forget.isPending}
                  variant="outline"
                  className="btn btn-outline shrink-0 px-2 py-1 text-xs"
                  onClick={() => void reforget(item.id)}
                >
                  {m["vocabulary.review.relearnToday"]()}
                </SubmitButton>
              </div>
            );
          })}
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
