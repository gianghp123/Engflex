import { fileURLToPath } from "node:url";
import { paraglideVitePlugin } from "@inlang/paraglide-js";
import babel from "@rolldown/plugin-babel";
import { sentryTanstackStart } from "@sentry/tanstackstart-react/vite";
import tailwindcss from "@tailwindcss/vite";
import { devtools } from "@tanstack/devtools-vite";
import { tanstackStart } from "@tanstack/react-start/plugin/vite";
import viteReact, { reactCompilerPreset } from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// Vite's workspace-root search stops at the app package here, so a fresh
// dev server 403s direct /@fs requests into the hoisted pnpm store (route
// module preloads, TanStack devtools fonts). That breaks hydration on the
// first load. Allow the monorepo root explicitly; this is dev-only.
const workspaceRoot = fileURLToPath(new URL("../..", import.meta.url));

const config = defineConfig({
	resolve: { tsconfigPaths: true },
	server: { fs: { allow: [workspaceRoot] } },
	plugins: [
		devtools(),
		paraglideVitePlugin({
			project: "./project.inlang",
			outdir: "./src/paraglide",
			strategy: ["cookie", "baseLocale"],
		}),
		tailwindcss(),
		tanstackStart(),
		viteReact(),
		babel({ presets: [reactCompilerPreset()] }),
		sentryTanstackStart(),
	],
});

export default config;
