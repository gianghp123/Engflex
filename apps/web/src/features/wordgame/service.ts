import type {
	WordGameAttemptResponse,
	WordGameChapterResponse,
	WordGameMap,
	WordGameWorldChapters,
} from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { api } from "#/lib/api/api";

export function getWordGameMap(): Promise<WordGameMap> {
	return api<WordGameMap>(API_ROUTES.WORD_GAME.MAP);
}

export function getWordGameWorld(
	world: number,
): Promise<WordGameWorldChapters> {
	return api<WordGameWorldChapters>(API_ROUTES.WORD_GAME.WORLD(world));
}

export function getWordGameChapter(
	order: number,
): Promise<WordGameChapterResponse> {
	return api<WordGameChapterResponse>(API_ROUTES.WORD_GAME.CHAPTER(order));
}

export function submitWordGameAttempt(
	order: number,
	audio: Blob,
	mime: string,
): Promise<WordGameAttemptResponse> {
	const form = new FormData();
	form.append(
		"audio",
		audio,
		mime.includes("wav") ? "attempt.wav" : "attempt.webm",
	);
	return api<WordGameAttemptResponse>(API_ROUTES.WORD_GAME.ATTEMPT(order), {
		method: "POST",
		body: form,
	});
}
