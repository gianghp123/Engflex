import { expect, type Page, test } from "@playwright/test";
import {
	apiCreateConversation,
	apiEndConversation,
	clerkUserId,
	db,
} from "./helpers";

const ROUTES = [
	"/",
	"/about",
	"/pricing",
	"/home",
	"/lessons",
	"/lessons/places-and-directions",
	"/videos",
	"/videos/hexed-teaser-trailer/dictation",
	"/stories/too-big-too-small",
	"/vocabulary",
	"/notes",
	"/chat",
	"/mistakes",
	"/voice",
	"/voice/scenarios",
	"/voice/scenarios/ordering-coffee-to-go",
	"/voice/history",
	"/exams/toeic",
	"/exams/toeic/history",
	"/exams/ielts",
	"/exams/ielts/history",
	"/payments/pricing",
];

const ADMIN_ROUTES = [
	"/admin",
	"/admin/users",
	"/admin/lessons",
	"/admin/exams",
	"/admin/stories",
	"/admin/videos",
	"/admin/vocabulary",
	"/admin/scenarios",
	"/admin/premium",
];

/** Every visible element must stay inside the layout viewport unless it is
 *  inside a deliberate horizontal scroller. `data-mobile-ignore` opts out
 *  intentionally off-screen slides. */
export async function expectNoHorizontalOverflow(page: Page) {
	// Web-font metrics decide CTA widths; measure only after they settle.
	await page.evaluate(() => document.fonts.ready);
	const result = await page.evaluate(() => {
		const vw = document.documentElement.clientWidth;
		const bad: Array<{
			tag: string;
			cls: string;
			text: string;
			left: number;
			right: number;
		}> = [];
		for (const el of document.querySelectorAll("body *")) {
			if (
				el.closest(
					'[data-mobile-ignore], #clerk-components, [data-slot="devtools"], .tsqd-parent-container',
				)
			) {
				continue;
			}
			const cs = getComputedStyle(el);
			if (
				cs.display === "none" ||
				cs.visibility === "hidden" ||
				cs.opacity === "0"
			) {
				continue;
			}
			const rect = el.getBoundingClientRect();
			if (rect.width < 2 || rect.height < 2) continue;
			if (rect.right <= vw + 1 && rect.left >= -1) continue;
			let parent = el.parentElement;
			let scrolls = false;
			while (parent && parent !== document.documentElement) {
				const ox = getComputedStyle(parent).overflowX;
				if (ox === "auto" || ox === "scroll") {
					scrolls = true;
					break;
				}
				parent = parent.parentElement;
			}
			if (scrolls) continue;
			bad.push({
				tag: el.tagName.toLowerCase(),
				cls:
					typeof el.className === "string"
						? el.className.slice(0, 120)
						: "",
				text: (el.textContent ?? "").replace(/\s+/g, " ").trim().slice(0, 50),
				left: Math.round(rect.left),
				right: Math.round(rect.right),
			});
		}
		return {
			vw,
			docWidth: document.documentElement.scrollWidth,
			bad: bad.slice(0, 10),
		};
	});
	expect(result.docWidth, `document overflow: ${JSON.stringify(result.bad)}`).toBeLessThanOrEqual(result.vw + 1);
	expect(result.bad, "elements outside the layout viewport").toEqual([]);
}

test.describe("320px route sweep", () => {
	for (const route of ROUTES) {
		test(`${route} does not overflow`, async ({ page }) => {
			const response = await page.goto(route, { waitUntil: "domcontentloaded" });
			expect(response?.status() ?? 0).toBeLessThan(400);
			await page.waitForTimeout(1800);
			await expectNoHorizontalOverflow(page);
		});
	}

	test("voice room and history detail do not overflow", async ({ page }) => {
		const conversation = await apiCreateConversation({ mode: "free_talk" });
		try {
			await page.goto(`/voice/room/${conversation.id}`, {
				waitUntil: "domcontentloaded",
			});
			await page.waitForTimeout(1800);
			await expectNoHorizontalOverflow(page);
			await apiEndConversation(conversation.id);
			await page.goto(`/voice/history/${conversation.id}`, {
				waitUntil: "domcontentloaded",
			});
			await page.waitForTimeout(1200);
			await expectNoHorizontalOverflow(page);
		} finally {
			await apiEndConversation(conversation.id).catch(() => {});
		}
	});
});

test("topbar stays one row with credits and a breadcrumb", async ({ page }) => {
	await page.goto("/videos", { waitUntil: "domcontentloaded" });
	await expect(
		page.locator('header nav[aria-label="breadcrumb"]'),
	).toBeVisible();
	await expect(page.locator('header a[href="/payments/usage"]')).toBeVisible();

	const info = await page.locator("header").first().evaluate((header) => ({
		clientWidth: header.clientWidth,
		scrollWidth: header.scrollWidth,
		children: [...header.children].map((child) => {
			const rect = child.getBoundingClientRect();
			return { height: Math.round(rect.height), width: Math.round(rect.width) };
		}),
	}));
	expect(info.scrollWidth).toBeLessThanOrEqual(info.clientWidth + 1);
	for (const child of info.children) {
		expect(child.height).toBeLessThanOrEqual(57);
	}

	const crumbBox = await page
		.locator('header nav[aria-label="breadcrumb"]')
		.boundingBox();
	expect(crumbBox).not.toBeNull();
	expect(crumbBox!.height).toBeLessThanOrEqual(24);

	const creditBox = await page
		.locator('header a[href="/payments/usage"]')
		.boundingBox();
	expect(creditBox).not.toBeNull();
	expect(creditBox!.width).toBeLessThanOrEqual(80);
});

test("onboarding header fits at 320", async ({ page }) => {
	const userId = await clerkUserId();
	const before = await db().query(
		"select onboarding_completed_at from user_profiles where user_id = $1",
		[userId],
	);
	const original = before.rows[0]?.onboarding_completed_at ?? null;
	await db().query(
		"update user_profiles set onboarding_completed_at = null where user_id = $1",
		[userId],
	);
	try {
		await page.goto("/onboarding", { waitUntil: "domcontentloaded" });
		await page.waitForTimeout(1200);
		await expectNoHorizontalOverflow(page);

		const copy = page.getByTestId("flow-header-copy");
		await expect(copy).toBeVisible();
		const box = await copy.boundingBox();
		expect(box).not.toBeNull();
		expect(box!.width).toBeGreaterThanOrEqual(80);

		const tagline = copy.locator("span").nth(1);
		const truncated = await tagline.evaluate(
			(el) => el.scrollWidth <= el.clientWidth + 1,
		);
		expect(truncated).toBe(true);
	} finally {
		await db().query(
			"update user_profiles set onboarding_completed_at = $1 where user_id = $2",
			[original, userId],
		);
	}
});

test("landing hero is single-column at 320", async ({ page }) => {
	await page.goto("/", { waitUntil: "domcontentloaded" });
	await page.waitForTimeout(800);

	const grid = await page.locator(".l-r4h-inner").evaluate((el) => {
		return getComputedStyle(el).gridTemplateColumns;
	});
	expect(grid.trim().split(/\s+/)).toHaveLength(1);

	const h1 = await page.locator(".l-r4h-copy h1").evaluate((el) => {
		const cs = getComputedStyle(el);
		const rect = el.getBoundingClientRect();
		return { fontSize: cs.fontSize, width: Math.round(rect.width) };
	});
	expect(h1.fontSize).toBe("31px");
	expect(h1.width).toBeGreaterThanOrEqual(200);

	await expectNoHorizontalOverflow(page);
});

test("marketing header navigation is reachable at 320", async ({ page }) => {
	test.setTimeout(90_000);
	const trigger = page.getByRole("button", { name: /menu/i });
	const sheet = page.getByRole("dialog");
	const links = sheet.locator(".l-mnav a");
	// The dev page can paint the trigger before React hydrates. Retry the click
	// until the drawer actually opens instead of assuming it is interactive.
	const openMenu = async () => {
		await expect(trigger).toBeVisible();
		await expect(async () => {
			if (!(await sheet.isVisible().catch(() => false))) {
				await trigger.click();
			}
			await expect(sheet).toBeVisible({ timeout: 1000 });
		}).toPass({ timeout: 30000 });
		// Let the 500ms slide-in finish before measuring the bottom CTA.
		await page.waitForTimeout(600);
	};

	await page.goto("/", { waitUntil: "domcontentloaded" });
	await openMenu();
	await expect(links).toHaveCount(3);
	for (let i = 0; i < 3; i += 1) {
		await expect(links.nth(i)).toBeVisible();
	}

	// The header CTA is mobile-hidden; the drawer owns the action.
	await expect(page.locator(".l-hact")).toBeHidden();
	const drawerCta = sheet.locator(".l-mget");
	await expect(drawerCta).toBeVisible();
	const ctaBox = await drawerCta.boundingBox();
	const vw = await page.evaluate(() => document.documentElement.clientWidth);
	expect(ctaBox).not.toBeNull();
	expect(ctaBox!.x + ctaBox!.width).toBeLessThanOrEqual(vw + 1);

	await page.keyboard.press("Escape");
	await expect(sheet).toBeHidden();

	// The same shell serves every marketing page; navigate inside it once to
	// cover /pricing and /about without paying three full hydration costs.
	await openMenu();
	await links.filter({ hasText: /Bảng giá|Pricing/ }).click();
	await expect(page).toHaveURL(/\/pricing$/);
	await expect(sheet).toBeHidden();

	await openMenu();
	await expect(links).toHaveCount(3);
	await expect(
		sheet.locator('.l-mnav a[href="/pricing"]'),
	).toHaveAttribute("aria-current", "page");
	await links.filter({ hasText: /Giới thiệu|About/ }).click();
	await expect(page).toHaveURL(/\/about$/);
	await expect(sheet).toBeHidden();
});

test("lesson CTAs fit at 320", async ({ page }) => {
	for (const route of ["/lessons", "/lessons/places-and-directions"]) {
		await page.goto(route, { waitUntil: "domcontentloaded" });
		await page.waitForTimeout(1200);
		await expectNoHorizontalOverflow(page);
	}
	const start = page.getByRole("button", { name: /Bắt đầu bài học/i });
	await expect(start).toBeVisible();
	const box = await start.boundingBox();
	const vw = await page.evaluate(() => document.documentElement.clientWidth);
	expect(box).not.toBeNull();
	// NOTE (task-5 deviation): the brief wrote `box!.right`, but Playwright's
	// BoundingBox is {x,y,width,height} with no `right` — that assertion is
	// undefined even when the CTA fits. Right edge = x + width preserves intent
	// (same fix as the task-4 landing CTA assertion).
	expect(box!.x + box!.width).toBeLessThanOrEqual(vw + 1);
});

test("scenario cards and the room fit at 320", async ({ page }) => {
	await page.goto("/voice/scenarios", { waitUntil: "domcontentloaded" });
	await page.waitForTimeout(1200);
	await expectNoHorizontalOverflow(page);

	const cards = page.locator(".surface-card");
	const count = await cards.count();
	expect(count).toBeGreaterThan(0);
	const vw = await page.evaluate(() => document.documentElement.clientWidth);
	for (let i = 0; i < Math.min(count, 3); i += 1) {
		const box = await cards.nth(i).boundingBox();
		expect(box).not.toBeNull();
		// NOTE (task-6 deviation): the brief wrote `box!.right`, but
		// Playwright's BoundingBox is {x,y,width,height} with no `right` —
		// that assertion is undefined even when the card fits. Right edge =
		// x + width preserves intent (same fix as task-4/task-5).
		expect(box!.x + box!.width).toBeLessThanOrEqual(vw + 1);
	}
});

test("story reader settings fit at 320", async ({ page }) => {
	await page.goto("/stories/too-big-too-small", { waitUntil: "networkidle" });
	const settings = page.getByRole("button", { name: /cài đặt|settings/i });
	// Hydration-aware readiness: the settings trigger must be visible and
	// its box stable across polls before the first click (no fixed sleep).
	await expect(settings).toBeVisible({ timeout: 10000 });
	await expect(async () => {
		const first = await settings.boundingBox();
		await page.waitForTimeout(250);
		const second = await settings.boundingBox();
		expect(first).not.toBeNull();
		expect(second).not.toBeNull();
		expect(second!.x).toBe(first!.x);
		expect(second!.y).toBe(first!.y);
	}).toPass({ timeout: 10000 });
	const popover = page.locator('[data-slot="popover-content"]');
	// Normal click only (no force): retry the click + visibility assertion
	// together so a slow-to-hydrate trigger gets repeated chances. If the
	// button demonstrably receives pointer events yet this never passes,
	// that is a real first-click defect, not flakiness.
	await expect(async () => {
		if (!(await popover.isVisible().catch(() => false))) {
			await settings.click();
		}
		await expect(popover).toBeVisible({ timeout: 1500 });
	}).toPass({ timeout: 10000 });
	const box = await popover.boundingBox();
	const vw = await page.evaluate(() => document.documentElement.clientWidth);
	expect(box).not.toBeNull();
	// NOTE (task-8 deviation): the brief wrote `box!.right`, but Playwright's
	// BoundingBox is {x,y,width,height} with no `right` — that assertion is
	// undefined even when the popover fits. Right edge = x + width preserves
	// intent (same fix as task-4/task-5/task-6).
	expect(box!.x + box!.width).toBeLessThanOrEqual(vw + 1);
	await expectNoHorizontalOverflow(page);
});

/** Minimal serializer for the TanStack Start serverFn wire shape the app
 *  actually returns (`{t,i,p:{k,v},o}` — t:1 string, t:0 number, t:10 object
 *  with depth-first pre-order ids). Keeps the fake payloads below readable
 *  without hand-writing the envelope skeleton twice. */
function serverFnEnvelope(
	message: string,
	data: Record<string, string | number>,
): string {
	let nextId = 0;
	const serialize = (value: unknown): unknown => {
		if (typeof value === "string") return { t: 1, s: value };
		if (typeof value === "number") return { t: 0, s: value };
		if (value !== null && typeof value === "object") {
			const entries = Object.entries(value as Record<string, unknown>);
			const id = nextId;
			nextId += 1;
			return {
				t: 10,
				i: id,
				p: {
					k: entries.map(([key]) => key),
					v: entries.map(([, entry]) => serialize(entry)),
				},
				o: 0,
			};
		}
		throw new Error(`serverFnEnvelope: unsupported value ${typeof value}`);
	};
	return JSON.stringify(
		serialize({
			result: { kind: "json", status: 200, envelope: { message, data } },
		}),
	);
}

test("SePay QR fits inside its dialog at 320", async ({ page }) => {
	// NOTE (task-11 deviation): the brief intercepts `**/api/v1/...`, but the
	// browser never calls the Go API directly — every request goes through a
	// TanStack Start serverFn (`POST /_serverFn/...`, see
	// `apps/web/src/lib/api/api.ts`), so the brief's route patterns never
	// fire and the click falls through to the REAL checkout endpoint (a real
	// pending SePay session row in the dev DB). This test intercepts at the
	// transport the app actually uses and fulfills with the brief's fake
	// payload, so no real payment is created. Bodies reuse the observed
	// serverFn serialization byte-for-byte with only the `s` string values
	// swapped; `x-tss-serialized` is required or the client cannot parse the
	// reply (mutation error toast, no dialog).
	const qrUrl =
		"data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='256' height='256'/%3E";
	const checkoutBody = serverFnEnvelope("created", {
		qrUrl: qrUrl,
		reference: "SEPAY-1234567890",
		amount: 199000,
		bankAccountNumber: "0123456789",
		bankShortName: "VCB",
		accountHolderName: "NGUYEN VAN A",
	});
	const statusBody = serverFnEnvelope("ok", { status: "pending" });
	await page.route("**/_serverFn/**", (route) => {
		const postData = route.request().postData() ?? "";
		if (postData.includes("/payments/sepay/checkout")) {
			return route.fulfill({
				status: 200,
				contentType: "application/json",
				// TanStack Start only runs its deserializer when this header
				// is present; without it the client reads `.result.kind` off
				// the raw payload and the mutation fails (toast, no dialog).
				headers: { "x-tss-serialized": "true" },
				body: checkoutBody,
			});
		}
		if (postData.includes("/payments/sepay/status/")) {
			return route.fulfill({
				status: 200,
				contentType: "application/json",
				headers: { "x-tss-serialized": "true" },
				body: statusBody,
			});
		}
		return route.fallback();
	});
	await page.goto("/payments/pricing", { waitUntil: "domcontentloaded" });
	await page.getByRole("button", { name: /Nâng cấp ngay/i }).first().click();

	const dialog = page.locator('[data-slot="dialog-content"]');
	await expect(dialog).toBeVisible();
	// Proves the fake payload rendered (not a real checkout session).
	await expect(dialog.getByText("VCB")).toBeVisible();
	// White-box regression guard for the fix: Tailwind preflight
	// (`img { max-width: 100% }`) and the body's `[overflow-wrap:anywhere]`
	// (`__root.tsx`) already clamp raw geometry, so a pixel assertion alone
	// cannot tell pre-fix from post-fix. These classes are the fix.
	await expect(dialog.locator("img")).toHaveClass(/max-w-64/);
	const valueSpans = dialog.locator("span.min-w-0");
	await expect(valueSpans).toHaveCount(5);
	for (const span of await valueSpans.all()) {
		await expect(span).toHaveClass(/break-all/);
	}
	const dialogBox = await dialog.boundingBox();
	const imageBox = await dialog.locator("img").boundingBox();
	expect(dialogBox).not.toBeNull();
	expect(imageBox).not.toBeNull();
	expect(imageBox!.width).toBeLessThanOrEqual(dialogBox!.width - 40);
	await expectNoHorizontalOverflow(page);
});

test.describe("admin sweep", () => {
	const adminState = process.env.MOBILE_E2E_ADMIN_STORAGE_STATE;
	test.skip(!adminState, "MOBILE_E2E_ADMIN_STORAGE_STATE is not set");

	test.use({
		storageState: adminState ?? "playwright/.clerk/user.json",
	});

	for (const route of ADMIN_ROUTES) {
		test(`${route} does not overflow`, async ({ page }) => {
			const response = await page.goto(route, { waitUntil: "domcontentloaded" });
			expect(response?.status() ?? 0).toBeLessThan(400);
			await page.waitForTimeout(1500);
			await expectNoHorizontalOverflow(page);
		});
	}

	test("premium TabsList scrolls live and the last tab selects", async ({
		page,
	}) => {
		await page.goto("/admin/premium", { waitUntil: "domcontentloaded" });
		const tabsList = page.locator('[data-slot="tabs-list"]');
		// Hydration-aware readiness: the tab strip must exist and hold its
		// tabs before measuring scrollability (no fixed sleep).
		await expect(async () => {
			await expect(tabsList).toBeVisible({ timeout: 5000 });
			expect(await tabsList.locator('[data-slot="tabs-trigger"]').count())
				.toBeGreaterThan(1);
		}).toPass({ timeout: 15000 });
		const scrollable = await tabsList.evaluate((el) => ({
			clientWidth: el.clientWidth,
			scrollWidth: el.scrollWidth,
		}));
		expect(scrollable.scrollWidth).toBeGreaterThan(scrollable.clientWidth);
		const lastTab = tabsList.locator('[data-slot="tabs-trigger"]').last();
		// Touch-tap aware activation: a tap that lands while the horizontal
		// scroller is still settling can miss, so retry the scroll + tap
		// together until selection sticks (same toPass shape as the
		// story-reader settings retry above).
		await expect(async () => {
			if ((await lastTab.getAttribute("aria-selected")) !== "true") {
				await lastTab.scrollIntoViewIfNeeded();
				await lastTab.click();
			}
			await expect(lastTab).toHaveAttribute("aria-selected", "true");
		}).toPass({ timeout: 10000 });
	});
});
