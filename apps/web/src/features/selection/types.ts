import type { VocabularySource } from "@engflex/contracts";

/** Where a capture started; rides the save payload. */
export type SelectionSource = {
	type: Extract<VocabularySource, "lesson" | "video" | "story">;
	id: string;
};
