import type { ActivityState, AttemptProgress } from "@engflex/contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import {
	checkAnswer,
	getLessonAttemptHistory,
	getLessonAttemptSummary,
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
	saveLessonActivityState,
	saveLessonCurrentActivity,
	scoreWriting,
	startLessonAttempt,
} from "#/features/lessons/service";
import { ApiError } from "#/lib/api/api";
import { m } from "#/paraglide/messages";

export const lessonKeys = {
	sections: ["lesson-sections"] as const,
	progress: ["lessons", "progress"] as const,
	detail: (id: string) => ["lesson", id] as const,
	detailBySlug: (slug: string) => ["lesson", "slug", slug] as const,
	openAttempt: (id: string) => ["lesson", id, "open-attempt"] as const,
	writingState: (activityId: string, attemptId: string) =>
		["lesson", "writing-state", activityId, attemptId] as const,
	summary: (id: string) => ["lesson", id, "summary"] as const,
	attemptHistory: (id: string) => ["lesson", id, "attempt-history"] as const,
	attemptSummary: (lessonId: string, attemptId: string) =>
		["lesson", lessonId, "attempt-summary", attemptId] as const,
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

export function useCheckAnswer(lessonId?: string) {
	const queryClient = useQueryClient();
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
		onSuccess: (result, input) => {
			if (!lessonId) return;
			queryClient.setQueryData<AttemptProgress>(
				lessonKeys.openAttempt(lessonId),
				(old) => {
					if (!old) return old;
					const current = old.checks[input.activityId] ?? [];
					const next = current.filter(
						(item) => item.index !== input.questionIndex,
					);
					next.push({
						index: input.questionIndex,
						key: input.key,
						correct: result.correct,
						correctKey: result.correctKey,
						explanation: result.explanation,
					});
					next.sort((a, b) => a.index - b.index);
					return {
						...old,
						checks: { ...old.checks, [input.activityId]: next },
					};
				},
			);
		},
	});
}

export function usePronounceAttempt(lessonId?: string) {
	const queryClient = useQueryClient();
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
		onSuccess: (result, input) => {
			if (!lessonId) return;
			queryClient.setQueryData<AttemptProgress>(
				lessonKeys.openAttempt(lessonId),
				(old) => {
					if (!old) return old;
					const existing = old.speaking?.[input.activityId]?.items ?? [];
					const next = existing
						.filter((item) => item.index !== input.itemIndex)
						.concat({ index: input.itemIndex, result })
						.sort((a, b) => a.index - b.index);
					return {
						...old,
						speaking: {
							...old.speaking,
							[input.activityId]: { items: next },
						},
					};
				},
			);
		},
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

export function attemptSummaryQueryOptions(
	lessonId: string,
	attemptId: string,
) {
	return {
		queryKey: lessonKeys.attemptSummary(lessonId, attemptId),
		queryFn: () => getLessonAttemptSummary(lessonId, attemptId),
		retry: (failureCount: number, error: unknown) =>
			!(error instanceof ApiError && error.status === 404) && failureCount < 3,
	};
}

export function lessonAttemptHistoryQueryOptions(lessonId: string) {
	return {
		queryKey: lessonKeys.attemptHistory(lessonId),
		queryFn: () => getLessonAttemptHistory(lessonId),
	};
}

export function useLessonAttemptHistory(lessonId: string | undefined) {
	return useQuery({
		...lessonAttemptHistoryQueryOptions(lessonId ?? "none"),
		enabled: Boolean(lessonId),
	});
}

export function useSaveCurrentActivity(lessonId: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (input: {
			attemptId: string;
			activityId: string;
			partNumber: number;
		}) =>
			saveLessonCurrentActivity(lessonId, input.attemptId, input.activityId),
		onSuccess: (_data, input) => {
			queryClient.setQueryData<AttemptProgress>(
				lessonKeys.openAttempt(lessonId),
				(old) =>
					old
						? {
								...old,
								currentActivityId: input.activityId,
								currentPartNumber: input.partNumber,
							}
						: old,
			);
		},
		onError: (error) => {
			if (error instanceof ApiError && error.status === 409) return;
			toast.error(m["lessons.state.saveFailed"]());
		},
	});
}

export function useSaveActivityState(lessonId: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (input: {
			activityId: string;
			attemptId: string;
			state: ActivityState;
		}) =>
			saveLessonActivityState(input.activityId, input.attemptId, input.state),
		onSuccess: (_data, input) => {
			queryClient.setQueryData<AttemptProgress>(
				lessonKeys.openAttempt(lessonId),
				(old) =>
					old
						? {
								...old,
								activityStates: {
									...old.activityStates,
									[input.activityId]: input.state,
								},
							}
						: old,
			);
		},
		onError: (error) => {
			if (error instanceof ApiError && error.status === 409) return;
			toast.error(m["lessons.state.saveFailed"]());
		},
	});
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

export function useScoreWriting(lessonId?: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (input: {
			activityId: string;
			attemptId: string;
			text: string;
		}) => scoreWriting(input.activityId, input.attemptId, input.text),
		onSuccess: (_data, input) => {
			if (lessonId) {
				queryClient.setQueryData<AttemptProgress>(
					lessonKeys.openAttempt(lessonId),
					(old) =>
						old
							? {
									...old,
									completedParts: old.completedParts.includes(input.activityId)
										? old.completedParts
										: [...old.completedParts, input.activityId],
								}
							: old,
				);
			}
			void queryClient.invalidateQueries({
				queryKey: lessonKeys.writingState(input.activityId, input.attemptId),
			});
		},
	});
}
