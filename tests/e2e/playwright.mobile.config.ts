import path from "node:path";
import { defineConfig, devices } from "@playwright/test";
import { loadEnv } from "vite";

// Dev-stack config: unlike the main e2e config it starts no servers, because
// the layout sweep needs the seeded dev database (lessons/scenarios/stories).
// Prerequisite: `pnpm dev` on :3000, the Go API on :8002, a seeded DB, and
// `cd apps/api && make migration-up` (a stale dev schema 500s scenario detail).
// `apps/api/.env` is loaded first so helpers.db() targets the same database
// the dev API uses; tests/e2e/.env only contributes E2E-specific values.
const E2E_DIR = import.meta.dirname;
const API_DIR = path.join(E2E_DIR, "../../apps/api");
const WEB_DIR = path.join(E2E_DIR, "../../apps/web");
for (const dir of [API_DIR, E2E_DIR, WEB_DIR]) {
	for (const [key, value] of Object.entries(loadEnv("development", dir, ""))) {
		process.env[key] ??= value;
	}
}
process.env.CLERK_PUBLISHABLE_KEY ??= process.env.VITE_CLERK_PUBLISHABLE_KEY;

// helpers.ts reads this for API-backed fixture setup.
process.env.E2E_API_PORT ??= process.env.MOBILE_E2E_API_PORT ?? "8002";

const BASE_URL = process.env.MOBILE_E2E_BASE_URL ?? "http://localhost:3000";

export default defineConfig({
	testDir: ".",
	fullyParallel: false,
	workers: 1,
	retries: 0,
	reporter: [["list"]],
	use: {
		baseURL: BASE_URL,
		trace: "retain-on-failure",
	},
	projects: [
		{ name: "global setup", testMatch: /global\.setup\.ts/ },
		{
			name: "mobile-320",
			testMatch: /mobile-320\.spec\.ts/,
			dependencies: ["global setup"],
			use: {
				...devices["Desktop Chrome"],
				viewport: { width: 320, height: 720 },
				isMobile: true,
				hasTouch: true,
				// Admins use a separate context inside the spec; the sweep
				// itself always runs as the normal E2E learner.
				storageState: "playwright/.clerk/user.json",
			},
		},
	],
});
