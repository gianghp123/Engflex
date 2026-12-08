import type {
	AttemptStatus,
	ExamSkill,
	ExamSubType,
	ExamType,
	PatchExamAttempt,
	PublishStatus,
	StartExamAttempt,
} from "@engflex/contracts";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
	cancelExamAttempt,
	getAiReview,
	getExamAttempt,
	getExamStatistics,
	getExamTest,
	getExamTestBySlug,
	getStudyPlan,
	listExamAttempts,
	listExamCategories,
	listExamTests,
	patchExamAttempt,
	startExamAttempt,
} from "#/features/exams/service";

export const examKeys = {
	all: ["exams"] as const,
	statistics: () => [...examKeys.all, "statistics"] as const,
	categories: (params?: { type?: ExamType }) =>
		[...examKeys.all, "categories", params?.type ?? "all"] as const,
	tests: (
		categoryId: string,
		params?: {
			page?: number;
			pageSize?: number;
			search?: string;
			publishStatus?: PublishStatus;
			skill?: ExamSkill;
			subType?: ExamSubType;
		},
	) => [...examKeys.all, "categories", categoryId, "tests", params] as const,
	attempts: (params?: {
		page?: number;
		pageSize?: number;
		type?: ExamType;
		status?: AttemptStatus;
		from?: string;
		to?: string;
	}) => [...examKeys.all, "attempts", params] as const,
	attempt: (id: string) => [...examKeys.all, "attempt", id] as const,
	test: (id: string) => [...examKeys.all, "test", id] as const,
	testBySlug: (slug: string) =>
		[...examKeys.all, "test-by-slug", slug] as const,
};

export function useCancelExamAttempt() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: cancelExamAttempt,
		retry: false,
		onSuccess: () => {
			void queryClient.invalidateQueries({ queryKey: examKeys.statistics() });
		},
	});
}

export function useContinueExamAttempt() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: getExamAttempt,
		retry: false,
		onSuccess: (attempt) => {
			if (attempt.status === "completed")
				void queryClient.invalidateQueries({ queryKey: examKeys.statistics() });
		},
	});
}

export function examStatisticsQueryOptions() {
	return { queryKey: examKeys.statistics(), queryFn: getExamStatistics };
}

export function examTestQueryOptions(id: string) {
	return {
		queryKey: examKeys.test(id),
		queryFn: () => getExamTest(id),
	};
}

export function examTestBySlugQueryOptions(slug: string) {
	return {
		queryKey: examKeys.testBySlug(slug),
		queryFn: () => getExamTestBySlug(slug),
	};
}

export function examCategoriesQueryOptions(params?: { type?: ExamType }) {
	return {
		queryKey: examKeys.categories(params),
		queryFn: () => listExamCategories(params),
	};
}

export function examTestsQueryOptions(
	categoryId: string,
	params?: {
		page?: number;
		pageSize?: number;
		search?: string;
		publishStatus?: PublishStatus;
		skill?: ExamSkill;
		subType?: ExamSubType;
	},
) {
	return {
		queryKey: examKeys.tests(categoryId, params),
		queryFn: () => listExamTests(categoryId, params),
	};
}

export function examAttemptsQueryOptions(params?: {
	page?: number;
	pageSize?: number;
	type?: ExamType;
	status?: AttemptStatus;
	from?: string;
	to?: string;
}) {
	return {
		queryKey: examKeys.attempts(params),
		queryFn: () => listExamAttempts(params),
	};
}

export function examAttemptQueryOptions(id: string) {
	return {
		queryKey: examKeys.attempt(id),
		queryFn: () => getExamAttempt(id),
	};
}

/** Free cached read of a previously generated AI review (no credit spent).
 *  A 404 means nothing was generated yet — the caller renders its CTA. */
export function aiReviewQueryOptions(id: string, language: string) {
	return {
		queryKey: [...examKeys.attempt(id), "ai-review", language] as const,
		queryFn: () => getAiReview(id, language),
	};
}

/** Free cached read of a previously generated study plan. */
export function studyPlanQueryOptions(id: string, language: string) {
	return {
		queryKey: [...examKeys.attempt(id), "study-plan", language] as const,
		queryFn: () => getStudyPlan(id, language),
	};
}

export function useExamCategories(params?: { type?: ExamType }) {
	return useQuery(examCategoriesQueryOptions(params));
}

export function useExamTests(
	categoryId: string | undefined,
	params?: { page?: number; pageSize?: number },
) {
	return useQuery({
		...examTestsQueryOptions(categoryId ?? "none", params),
		enabled: !!categoryId,
	});
}

export function useExamAttempts(params?: {
	page?: number;
	pageSize?: number;
	type?: ExamType;
}) {
	return useQuery(examAttemptsQueryOptions(params));
}

export function useExamAttempt(id: string | undefined) {
	return useQuery({
		...examAttemptQueryOptions(id ?? "none"),
		enabled: !!id,
	});
}

export function useStartExamAttempt() {
	const queryClient = useQueryClient();
	return useMutation({
		retry: false,
		mutationFn: (input: { testId: string; req: StartExamAttempt }) =>
			startExamAttempt(input.testId, input.req),
		onSuccess: (_, input) => {
			void queryClient.invalidateQueries({
				queryKey: [...examKeys.all, "categories"],
			});
			void queryClient.invalidateQueries({
				queryKey: examKeys.test(input.testId),
			});
		},
	});
}

export function usePatchExamAttempt() {
	const queryClient = useQueryClient();
	return useMutation({
		retry: false,
		mutationFn: (input: { attemptId: string; req: PatchExamAttempt }) =>
			patchExamAttempt(input.attemptId, input.req),
		onSuccess: (attempt) => {
			if (attempt.status === "completed")
				void queryClient.invalidateQueries({ queryKey: examKeys.statistics() });
		},
	});
}
