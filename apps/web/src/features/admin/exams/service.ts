import type {
	CreateExamCategory,
	CreateExamTest,
	ExamAuthoringTest,
	ExamCategory,
	ExamSkill,
	ExamSubType,
	ExamTestMetadata,
	ExamType,
	Pagination,
	PublishStatus,
	UpdateExamCategory,
	UpdateExamTest,
	UploadedExamMedia,
} from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { api } from "#/lib/api";
import { apiPage } from "#/lib/api/api";

export function createExamCategory(
	payload: CreateExamCategory,
): Promise<ExamCategory> {
	return api<ExamCategory>(API_ROUTES.EXAMS.CATEGORIES.CREATE, {
		method: "POST",
		body: JSON.stringify(payload),
	});
}

export function updateExamCategory(
	id: string,
	payload: UpdateExamCategory,
): Promise<ExamCategory> {
	return api<ExamCategory>(API_ROUTES.EXAMS.CATEGORIES.UPDATE(id), {
		method: "PUT",
		body: JSON.stringify(payload),
	});
}

export function deleteExamCategory(id: string): Promise<void> {
	return api<void>(API_ROUTES.EXAMS.CATEGORIES.DELETE(id), {
		method: "DELETE",
	});
}

/** Admin catalogue read: includes draft-only categories and total test counts. */
export function listAdminExamCategories(params?: {
	type?: ExamType;
}): Promise<ExamCategory[]> {
	return api<ExamCategory[]>(
		API_ROUTES.EXAMS.CATEGORIES.ADMIN_LIST,
		undefined,
		{ query: params?.type ? { type: params.type } : undefined },
	);
}

/** Admin test list: includes drafts and honors the publishStatus filter. */
export function listAdminExamTests(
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
		API_ROUTES.EXAMS.CATEGORIES.ADMIN_TESTS(categoryId),
		undefined,
		{ query: Object.keys(query).length > 0 ? query : undefined },
	);
}

/** The full document, answer keys included — the learner-facing
 *  GET /exam-tests/:id deliberately strips those. */
export function getAuthoringTest(id: string): Promise<ExamAuthoringTest> {
	return api<ExamAuthoringTest>(API_ROUTES.EXAMS.TESTS.AUTHORING(id));
}

export function createExamTest(
	payload: CreateExamTest,
): Promise<ExamAuthoringTest> {
	return api<ExamAuthoringTest>(API_ROUTES.EXAMS.TESTS.CREATE, {
		method: "POST",
		body: JSON.stringify(payload),
	});
}

export function updateExamTest(
	id: string,
	payload: UpdateExamTest,
): Promise<ExamAuthoringTest> {
	return api<ExamAuthoringTest>(API_ROUTES.EXAMS.TESTS.UPDATE(id), {
		method: "PUT",
		body: JSON.stringify(payload),
	});
}

export function deleteExamTest(id: string): Promise<void> {
	return api<void>(API_ROUTES.EXAMS.TESTS.DELETE(id), { method: "DELETE" });
}

/** Rejected with 422 unless the content document passes the same
 *  validator the Study4 import scripts run. */
export function publishExamTest(id: string): Promise<ExamAuthoringTest> {
	return api<ExamAuthoringTest>(API_ROUTES.EXAMS.TESTS.PUBLISH(id), {
		method: "POST",
	});
}

export function unpublishExamTest(id: string): Promise<ExamAuthoringTest> {
	return api<ExamAuthoringTest>(API_ROUTES.EXAMS.TESTS.UNPUBLISH(id), {
		method: "POST",
	});
}

export function uploadExamMedia(input: {
	examType: ExamType;
	categorySlug: string;
	testSlug: string;
	kind: "audio" | "image";
	file: File;
}): Promise<UploadedExamMedia> {
	const form = new FormData();
	form.append("examType", input.examType);
	form.append("categorySlug", input.categorySlug);
	form.append("testSlug", input.testSlug);
	form.append("kind", input.kind);
	form.append("file", input.file);
	return api<UploadedExamMedia>(API_ROUTES.EXAMS.TESTS.UPLOAD, {
		method: "POST",
		body: form,
	});
}

/** Imports a TOEIC test straight from a folder (content.json + every image/
 *  audio file it references) — the browser equivalent of
 *  scripts/import_toeic_local.py. Skips the release review gate that
 *  import_toeic.py enforces, so the test always lands as draft. */
export function importToeicLocal(input: {
	categorySlug: string;
	categoryTitle: string;
	testSlug: string;
	content: File;
	files: File[];
}): Promise<ExamAuthoringTest> {
	const form = new FormData();
	form.append("categorySlug", input.categorySlug);
	form.append("categoryTitle", input.categoryTitle);
	form.append("testSlug", input.testSlug);
	form.append("content", input.content);
	for (const file of input.files) form.append("files", file);
	return api<ExamAuthoringTest>(API_ROUTES.EXAMS.TESTS.IMPORT_TOEIC_LOCAL, {
		method: "POST",
		body: form,
	});
}
