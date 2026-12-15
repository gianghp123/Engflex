import { useAuth } from "@clerk/tanstack-react-start";
import type { WordGameChapterResponse } from "@engflex/contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "#/lib/api";
import {
	getWordGameChapter,
	getWordGameMap,
	getWordGameWorld,
	submitWordGameAttempt,
} from "./service";

export const wordGameKeys = {
	map: (userId: string | null | undefined) =>
		["wordgame", userId, "map"] as const,
	world: (userId: string | null | undefined, world: number) =>
		["wordgame", userId, "world", world] as const,
	chapter: (userId: string | null | undefined, order: number) =>
		["wordgame", userId, "chapter", order] as const,
};

function retryWordGame(count: number, error: unknown) {
	return (
		!(
			error instanceof ApiError &&
			[401, 403, 404, 409, 422, 429].includes(error.status)
		) && count < 3
	);
}

export function useWordGameMap() {
	const { isLoaded, userId } = useAuth();
	return useQuery({
		queryKey: wordGameKeys.map(userId),
		queryFn: getWordGameMap,
		enabled: isLoaded && !!userId,
		retry: retryWordGame,
	});
}

export function useWordGameWorld(world: number | null) {
	const { isLoaded, userId } = useAuth();
	return useQuery({
		queryKey: wordGameKeys.world(userId, world ?? 0),
		queryFn: () => getWordGameWorld(world ?? 1),
		enabled: isLoaded && !!userId && world !== null,
		retry: retryWordGame,
	});
}

export function useWordGameChapter(order: number) {
	const { isLoaded, userId } = useAuth();
	return useQuery({
		queryKey: wordGameKeys.chapter(userId, order),
		queryFn: () => getWordGameChapter(order),
		enabled: isLoaded && !!userId && Number.isInteger(order) && order > 0,
		retry: retryWordGame,
	});
}

export function useWordGameAttempt(order: number) {
	const client = useQueryClient();
	const { userId } = useAuth();
	return useMutation({
		mutationFn: ({ audio, mime }: { audio: Blob; mime: string }) =>
			submitWordGameAttempt(order, audio, mime),
		onSuccess: (data) => {
			client.setQueryData<WordGameChapterResponse>(
				wordGameKeys.chapter(userId, order),
				(cached) => {
					if (!cached) return cached;
					return {
						...cached,
						run: data.run,
						progress: data.chapterProgress ?? cached.progress,
					};
				},
			);
			void client.invalidateQueries({ queryKey: wordGameKeys.map(userId) });
			void client.invalidateQueries({
				queryKey: ["wordgame", userId, "world"],
			});
		},
	});
}
