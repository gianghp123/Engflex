import type { ContentType } from "@engflex/contracts";

/**
 * The content kinds a bookmark can point at. Deliberately narrower than
 * CONTENT_TYPE_VALUES, which this used to spread: 'exam' is commentable but
 * not bookmarkable, and the API's bookmark payload rejects it. `satisfies`
 * keeps the list tied to the enum so a typo still fails the build.
 */
export const BOOKMARKABLE_CONTENT_TYPES = [
	"lesson",
	"video",
	"story",
] as const satisfies readonly ContentType[];

export const NOTE_KINDS = ["vocab", ...BOOKMARKABLE_CONTENT_TYPES] as const;
export type NoteKind = (typeof NOTE_KINDS)[number];
export type NoteTabFilter = "all" | NoteKind;
