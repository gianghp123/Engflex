import type {
	AIReviewOutput,
	AttemptStatus,
	ExamAnswer,
	ExamAttempt,
	ExamAttemptSummary,
	ExamCategory,
	ExamReviewAttempt,
	ExamReviewContent,
	ExamSkill,
	ExamStatistics,
	ExamSubType,
	ExamTakingContent,
	ExamTestDetail,
	ExamTestMetadata,
	ExamType,
	GenerateAIReview,
	Pagination,
	PatchExamAttempt,
	PublishStatus,
	StartExamAttempt,
} from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { api, apiPage, withQuery } from "#/lib/api/api";

export function getExamStatistics(): Promise<ExamStatistics> {
	return api<ExamStatistics>(API_ROUTES.EXAMS.ATTEMPTS.STATISTICS);
}

export function listExamCategories(params?: {
	type?: ExamType;
}): Promise<ExamCategory[]> {
	return api<ExamCategory[]>(API_ROUTES.EXAMS.CATEGORIES.LIST, undefined, {
		query: params?.type ? { type: params.type } : undefined,
	});
}

export function listExamTests(
	categoryId: string,
	params?: {
		page?: number;
		pageSize?: number;
		search?: string;
		publishStatus?: PublishStatus;
		skill?: ExamSkill;
		subType?: ExamSubType;
	},
): Promise<{ items: ExamTestMetadata[]; pagination: Pagination }> {
	const query: Record<string, string | number> = {};
	if (params?.page) query.page = params.page;
	if (params?.pageSize) query.pageSize = params.pageSize;
	if (params?.search?.trim()) query.search = params.search.trim();
	if (params?.publishStatus) query.publishStatus = params.publishStatus;
	if (params?.skill) query.skill = params.skill;
	if (params?.subType) query.subType = params.subType;
	return apiPage<ExamTestMetadata>(
		API_ROUTES.EXAMS.CATEGORIES.TESTS(categoryId),
		undefined,
		{ query: Object.keys(query).length > 0 ? query : undefined },
	);
}

export function getExamTest(testId: string): Promise<ExamTestDetail> {
	return api<ExamTestDetail>(API_ROUTES.EXAMS.TESTS.BY_ID(testId));
}

export function getExamTestBySlug(slug: string): Promise<ExamTestDetail> {
	return api<ExamTestDetail>(API_ROUTES.EXAMS.TESTS.BY_SLUG(slug));
}

export function startExamAttempt(
	testId: string,
	req: StartExamAttempt,
): Promise<ExamAttempt> {
	return api<ExamAttempt>(API_ROUTES.EXAMS.TESTS.START_ATTEMPT(testId), {
		method: "POST",
		body: JSON.stringify(req),
	});
}

export function listExamAttempts(params?: {
	page?: number;
	pageSize?: number;
	type?: ExamType;
	status?: AttemptStatus;
	from?: string;
	to?: string;
}): Promise<{ items: ExamAttemptSummary[]; pagination: Pagination }> {
	const query: Record<string, string | number> = {};
	if (params?.page) query.page = params.page;
	if (params?.pageSize) query.pageSize = params.pageSize;
	if (params?.type) query.type = params.type;
	if (params?.status) query.status = params.status;
	if (params?.from) query.from = params.from;
	if (params?.to) query.to = params.to;
	return apiPage<ExamAttemptSummary>(
		API_ROUTES.EXAMS.ATTEMPTS.LIST,
		undefined,
		{ query: Object.keys(query).length > 0 ? query : undefined },
	);
}

export function cancelExamAttempt(
	attemptId: string,
): Promise<ExamAttemptSummary> {
	return api<ExamAttemptSummary>(API_ROUTES.EXAMS.ATTEMPTS.CANCEL(attemptId), {
		method: "POST",
	});
}

export function getExamAttempt(
	attemptId: string,
): Promise<ExamAttempt | ExamReviewAttempt> {
	return api<ExamAttempt | ExamReviewAttempt>(
		API_ROUTES.EXAMS.ATTEMPTS.BY_ID(attemptId),
	);
}

export function patchExamAttempt(
	attemptId: string,
	req: PatchExamAttempt,
): Promise<ExamAttempt | ExamReviewAttempt> {
	return api<ExamAttempt | ExamReviewAttempt>(
		API_ROUTES.EXAMS.ATTEMPTS.BY_ID(attemptId),
		{
			method: "PATCH",
			body: JSON.stringify(req),
		},
	);
}

export function getAiReview(
	attemptId: string,
	language: string,
): Promise<AIReviewOutput> {
	return api<AIReviewOutput>(
		withQuery(API_ROUTES.EXAMS.ATTEMPTS.AI_REVIEW(attemptId), { language }),
	);
}

export function generateAiReview(
	attemptId: string,
	language: string,
): Promise<AIReviewOutput> {
	return api<AIReviewOutput>(API_ROUTES.EXAMS.ATTEMPTS.AI_REVIEW(attemptId), {
		method: "POST",
		body: JSON.stringify({ language } satisfies GenerateAIReview),
	});
}

export function getStudyPlan(
	attemptId: string,
	language: string,
): Promise<AIReviewOutput> {
	return api<AIReviewOutput>(
		withQuery(API_ROUTES.EXAMS.ATTEMPTS.STUDY_PLAN(attemptId), { language }),
	);
}

export function generateStudyPlan(
	attemptId: string,
	language: string,
): Promise<AIReviewOutput> {
	return api<AIReviewOutput>(API_ROUTES.EXAMS.ATTEMPTS.STUDY_PLAN(attemptId), {
		method: "POST",
		body: JSON.stringify({ language } satisfies GenerateAIReview),
	});
}

export function isExamReviewAttempt(
	attempt: ExamAttempt | ExamReviewAttempt,
): attempt is ExamReviewAttempt {
	return attempt.status === "completed";
}

export type {
	ExamAnswer,
	ExamAttempt,
	ExamAttemptSummary,
	ExamCategory,
	ExamReviewAttempt,
	ExamReviewContent,
	ExamTakingContent,
	ExamTestMetadata,
	ExamType,
	ExamStatistics,
	PatchExamAttempt,
	StartExamAttempt,
};
