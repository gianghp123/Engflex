import type {
	CreateExamCategory,
	CreateExamTest,
	ExamAuthoringTest,
	ExamCategory,
	UpdateExamTest,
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
