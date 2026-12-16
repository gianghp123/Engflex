const modules = import.meta.glob("/src/assets/mouths/*.png", {
	eager: true,
	import: "default",
}) as Record<string, string>;

const REST_SRC = modules["/src/assets/mouths/rest.png"] ?? "";

/** Front-view still for a viseme, falling back to the resting mouth. */
export function mouthSrc(viseme: string): string {
	return modules[`/src/assets/mouths/${viseme}.png`] ?? REST_SRC;
}
