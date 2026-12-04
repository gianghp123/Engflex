import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
	checkAnswer,
	getLessonDetail,
	getLessonDetailBySlug,
	getLessonLatestSummary,
	getOpenAttempt,
	getWritingState,
	listLessonProgress,
	listSections,
	pronounceAttempt,
	redactWriting,
	respeak,
	scoreWriting,
	startLessonAttempt,
} from "#/features/lessons/service";
import { ApiError } from "#/lib/api/api";

export const lessonKeys = {
	sections: ["lesson-sections"] as const,
	progress: ["lessons", "progress"] as const,
	detail: (id: string) => ["lesson", id] as const,
	detailBySlug: (slug: string) => ["lesson", "slug", slug] as const,
	openAttempt: (id: string) => ["lesson", id, "open-attempt"] as const,
	writingState: (activityId: string, attemptId: string) =>
		["lesson", "writing-state", activityId, attemptId] as const,
	summary: (id: string) => ["lesson", id, "summary"] as const,
};

export function useLessonSections() {
	return useQuery(lessonSectionsQueryOptions());
}

/** Shared config so hub-level aggregates can `useQueries` the same objects
 *  the cards fetch (React Query dedupes identical keys). */
export function lessonDetailQueryOptions(id: string) {
	return {
		queryKey: lessonKeys.detail(id),
		queryFn: () => getLessonDetail(id),
	};
}

export function lessonDetailBySlugQueryOptions(slug: string) {
	return {
		queryKey: lessonKeys.detailBySlug(slug),
		queryFn: () => getLessonDetailBySlug(slug),
	};
}

export function lessonSectionsQueryOptions() {
	return {
		queryKey: lessonKeys.sections,
		queryFn: () => listSections(),
	};
}

export function lessonProgressQueryOptions() {
	return {
		queryKey: lessonKeys.progress,
		queryFn: () => listLessonProgress(),
	};
}

export function useLessonProgress() {
	return useQuery(lessonProgressQueryOptions());
}

export function useLessonDetail(id: string | undefined) {
	return useQuery({
		...lessonDetailQueryOptions(id ?? "none"),
		enabled: !!id,
	});
}

export function useLessonDetailBySlug(slug: string | undefined) {
	return useQuery({
		...lessonDetailBySlugQueryOptions(slug ?? "none"),
		enabled: !!slug,
	});
}

export function useCheckAnswer() {
	return useMutation({
		mutationFn: (input: {
			activityId: string;
			attemptId: string;
			questionIndex: number;
			key: string;
		}) =>
			checkAnswer(
				input.activityId,
				input.attemptId,
				input.questionIndex,
				input.key,
			),
	});
}

export function usePronounceAttempt() {
	return useMutation({
		mutationFn: (input: {
			activityId: string;
			attemptId: string;
			itemIndex: number;
			audio: Blob;
			mime: string;
		}) =>
			pronounceAttempt(
				input.activityId,
				input.attemptId,
				input.itemIndex,
				input.audio,
				input.mime,
			),
	});
}

export function useRespeak() {
	return useMutation({
		mutationFn: (input: { expectedText: string; audio: Blob; mime: string }) =>
			respeak(input.expectedText, input.audio, input.mime),
	});
}

export function useStartLessonAttempt() {
	return useMutation({
		mutationFn: (lessonId: string) => startLessonAttempt(lessonId),
	});
}

/** Open-run resume: 404 (no open run) is control flow to the fallback card,
 *  never retried; everything else retries with the default backoff instead
 *  of crashing fail-fast (doc Pattern 7).
 *
 *  Mount-only reads: an attempt can finalize server-side while the learner is
 *  still on the last (retryable AI) part, so a focus/reconnect refetch would
 *  404 and tear down a live speaking session. Practice reacts to the mount
 *  404 itself, and the explicit `refetch()` after starting a run still works. */
export function openAttemptQueryOptions(id: string) {
	return {
		queryKey: lessonKeys.openAttempt(id),
		queryFn: () => getOpenAttempt(id),
		retry: (failureCount: number, error: unknown) =>
			!(error instanceof ApiError && error.status === 404) && failureCount < 3,
		refetchOnWindowFocus: false,
		refetchOnReconnect: false,
	};
}

/** Post-lesson recap: 404 (no completed run) redirects to lesson detail, so
 *  it is control flow, never retried; transient failures retry normally. */
export function lessonSummaryQueryOptions(id: string) {
	return {
		queryKey: lessonKeys.summary(id),
		queryFn: () => getLessonLatestSummary(id),
		retry: (failureCount: number, error: unknown) =>
			!(error instanceof ApiError && error.status === 404) && failureCount < 3,
	};
}

export function useRedactWriting() {
	return useMutation({
		mutationFn: (attemptId: string) => redactWriting(attemptId),
	});
}

/** Draft + latest score + archived tries for one writing part. 404 is mapped
 *  to `null` inside the service, so this query never surfaces "not scored"
 *  as an error. */
export function useWritingState(
	activityId: string | undefined,
	attemptId: string | null,
) {
	return useQuery({
		queryKey: lessonKeys.writingState(
			activityId ?? "none",
			attemptId ?? "none",
		),
		queryFn: () => getWritingState(activityId ?? "", attemptId ?? ""),
		enabled: Boolean(activityId && attemptId),
	});
}

export function useScoreWriting() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (input: {
			activityId: string;
			attemptId: string;
			text: string;
		}) => scoreWriting(input.activityId, input.attemptId, input.text),
		onSuccess: (_data, input) => {
			void queryClient.invalidateQueries({
				queryKey: lessonKeys.writingState(input.activityId, input.attemptId),
			});
		},
	});
}
