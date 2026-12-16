import { existsSync, readFileSync } from "node:fs";

const file = "src/features/vocabulary/articulation/visemes.ts";
const src = readFileSync(file, "utf8");
const values = [...src.matchAll(/:\s*['"]([A-Z]+)['"]/g)].map(
	(match) => match[1],
);
const visemes = [...new Set(values)];
const missing = visemes.filter(
	(viseme) => !existsSync(`src/assets/mouths/${viseme}.png`),
);

if (!existsSync("src/assets/mouths/rest.png")) {
	console.error("articulation: missing src/assets/mouths/rest.png");
	process.exit(1);
}
if (missing.length) {
	console.error("articulation: missing mouth images for", missing.join(", "));
	process.exit(1);
}
if (visemes.length < 30) {
	console.error("articulation: viseme map looks truncated:", visemes.length);
	process.exit(1);
}
console.log(`✓ articulation assets ok — ${visemes.length} visemes + rest.png`);
