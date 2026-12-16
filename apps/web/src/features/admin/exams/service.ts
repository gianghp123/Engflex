import type {
	CreateExamCategory,
	CreateExamTest,
	ExamAuthoringTest,
	ExamCategory,
	ExamType,
	UpdateExamCategory,
	UpdateExamTest,
	UploadedExamMedia,
} from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { api } from "#/lib/api";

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
