import { APP_ROUTES } from "#/app/app-route";
import { MoMascot } from "#/components/common/mo-mascot";
import { MarketingFooter } from "#/features/marketing/marketing-footer";
import { formatMoney } from "#/features/payments/format-money";
import { m } from "#/paraglide/messages";
import type {
  AccessAction,
  PricingCatalog,
  UsagePeriod,
} from "@engflex/contracts";

function perMonth(amount: number, months: number, currency: string): string {
  return formatMoney(Math.round(amount / months), currency);
}

/** UsagePeriod is a wire enum — render the localized prose, never the raw code. */
function periodLabel(period: UsagePeriod): string {
  switch (period) {
    case "day":
      return m["pricing.period.day"]();
    case "month":
      return m["pricing.period.month"]();
    case "total":
      return m["pricing.period.total"]();
  }
}

function planName(months: number): string {
  return months === 1
    ? m["pricing.plans.nameOne"]()
    : m["pricing.plans.name"]({ months });
}

type PlanCosts = PricingCatalog["costs"];

/** The cost of one action, or 0 when the catalog has no such action. */
function actionCost(costs: PlanCosts, action: AccessAction): number {
  return costs.find((cost) => cost.action === action)?.credits ?? 0;
}

/** How many whole actions fit in a credit allowance. */
function estimateCount(credits: number, cost: number): number {
  return cost > 0 ? Math.floor(credits / cost) : 0;
}

/**
 * The per-plan benefit list. Every number comes from the live catalog:
 * credits from the plan limit, voice/roleplay counts from the action costs.
 * The raw cost table is deliberately not shown; these are estimates per
 * credit period, not a price list.
 */
function PlanBenefits({
  credits,
  period,
  costs,
}: {
  credits: number;
  period: UsagePeriod;
  costs: PlanCosts;
}) {
  const voice = estimateCount(credits, actionCost(costs, "free_talk_start"));
  const roleplay = estimateCount(credits, actionCost(costs, "scenario_start"));
  // Study plans are the costliest AI learning request, so this count is a
  // deliberately conservative floor (exam reviews cost less).
  const requests = estimateCount(credits, actionCost(costs, "study_plan"));

  return (
    <>
      <li>
        {m["pricing.plans.entitlements.credits"]({
          credits,
          period: periodLabel(period),
        })}
      </li>
      {voice > 0 ? (
        <li>
          {voice === 1
            ? m["pricing.plans.entitlements.voiceOne"]()
            : m["pricing.plans.entitlements.voice"]({ count: voice })}
        </li>
      ) : null}
      {roleplay > 0 ? (
        <li>
          {roleplay === 1
            ? m["pricing.plans.entitlements.roleplayOne"]()
            : m["pricing.plans.entitlements.roleplay"]({ count: roleplay })}
        </li>
      ) : null}
      {requests > 0 ? (
        <li>
          {requests === 1
            ? m["pricing.plans.entitlements.requestsOne"]()
            : m["pricing.plans.entitlements.requests"]({ count: requests })}
        </li>
      ) : null}
    </>
  );
}

/**
 * The pricing page, rendered from the live catalog (GET /pricing): the Free
 * card reads catalog.free, every paid card reads one catalog plan, and each
 * card derives its voice/roleplay/AI-request estimates from catalog.costs.
 * No price or count on this page is written by hand.
 *
 * The split follows the landing page's own two halves — "you can work through a
 * lesson, or just talk" — so Free is the lesson path and the paid cards are the
 * voice half. Both CTAs lead to sign-up.
 *
 * Every product claim is one the landing already makes. Do not add a price, a
 * count or a promise here without the evidence to back it.
 */
export function PricingPageMarkup({ catalog }: { catalog: PricingCatalog }) {
  return (
    <>
      {/* HERO */}
      <div className="l-band l-white">
        <div className="l-wrap">
          <div className="l-hero-split">
            <div>
              <h1>{m["pricing.hero.title"]()}</h1>
              <p
                className="l-lede"
                style={{ margin: "14px 0 28px", maxWidth: "46ch" }}
              >
                {m["pricing.hero.body"]()}
              </p>
              <div
                style={{
                  display: "flex",
                  alignItems: "center",
                  gap: "18px",
                  flexWrap: "wrap",
                }}
              >
                <a className="l-btn" href={APP_ROUTES.AUTH.SIGN_UP}>
                  {m["pricing.hero.cta"]()}
                </a>
                <a className="l-btn l-link" href={APP_ROUTES.AUTH.SIGN_IN}>
                  {m["pricing.hero.ctaSecondary"]()}
                </a>
              </div>
            </div>
            {/* Same shape as About: Mo in the right column, below the copy
						    once the hero stacks. */}
            <div className="l-hero-mo">
              <MoMascot variant="surprised" size={240} />
            </div>
          </div>
        </div>
      </div>

      {/* THE PLANS */}
      <div className="l-band">
        <div className="l-wrap">
          <div className="l-plans">
            <div className="l-plan" key="free">
              <h2 className="l-plan-name">{m["pricing.plans.free.name"]()}</h2>
              <div className="l-plan-for">{m["pricing.plans.free.for"]()}</div>
              <div className="l-plan-price">
                <b>{formatMoney(0, "VND")}</b>
              </div>
              <ul className="l-plan-list">
                <PlanBenefits
                  credits={catalog.free.credits}
                  period={catalog.free.creditsPeriod}
                  costs={catalog.costs}
                />
              </ul>
              <a className="l-btn l-ghost" href={APP_ROUTES.AUTH.SIGN_UP}>
                {m["pricing.plans.free.cta"]()}
              </a>
            </div>
            {catalog.plans.map((plan, index) => (
              <div
                className={index === 0 ? "l-plan l-featured" : "l-plan"}
                key={plan.plan}
              >
                <h2 className="l-plan-name">{planName(plan.months)}</h2>
                <div className="l-plan-for">
                  {m["pricing.plans.paid.for"]()}
                </div>
                <div className="l-plan-price">
                  <b>{formatMoney(plan.amount, plan.currency)}</b>
                  <span>
                    {m["pricing.plans.perMonth"]({
                      amount: perMonth(plan.amount, plan.months, plan.currency),
                    })}
                  </span>
                </div>
                <ul className="l-plan-list mb-5!">
                  <PlanBenefits
                    credits={plan.credits}
                    period={plan.creditsPeriod}
                    costs={catalog.costs}
                  />
                </ul>
                <a
                  className={index === 0 ? "l-btn" : "l-btn l-ghost"}
                  href={APP_ROUTES.AUTH.SIGN_UP}
                >
                  {m["pricing.plans.paid.cta"]()}
                </a>
              </div>
            ))}
          </div>
        </div>
      </div>

      {/* THE SAME EITHER WAY */}
      <div className="l-band l-white">
        <div className="l-wrap">
          <h2>{m["pricing.included.title"]()}</h2>
          <p
            className="l-lede"
            style={{ margin: "10px 0 30px", maxWidth: "64ch" }}
          >
            {m["pricing.included.body"]()}
          </p>
          <div className="l-tiles l-three">
            {FACTS.map((fact) => (
              <span className="l-tile" key={fact.title()}>
                <span>
                  <b>{fact.title()}</b>
                  <small>{fact.body()}</small>
                </span>
              </span>
            ))}
          </div>
        </div>
      </div>

      {/* CLOSING + FOOTER */}
      <MarketingFooter>
        <h1>{m["pricing.closing.title"]()}</h1>
        <p className="l-lede">{m["pricing.closing.body"]()}</p>
        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            gap: "18px",
            flexWrap: "wrap",
          }}
        >
          <a className="l-btn l-light" href={APP_ROUTES.AUTH.SIGN_UP}>
            {m["pricing.closing.cta"]()}
          </a>
          <a className="l-btn l-link l-onpurple" href={APP_ROUTES.AUTH.SIGN_IN}>
            {m["pricing.closing.ctaSecondary"]()}
          </a>
        </div>
      </MarketingFooter>
    </>
  );
}

/** True of both tiers, so they sit below the cards rather than inside either. */
const FACTS = [
  {
    title: m["pricing.included.item1Title"],
    body: m["pricing.included.item1Body"],
  },
  {
    title: m["pricing.included.item2Title"],
    body: m["pricing.included.item2Body"],
  },
  {
    title: m["pricing.included.item3Title"],
    body: m["pricing.included.item3Body"],
  },
] as const;
