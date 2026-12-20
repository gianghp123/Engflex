import type {
	ConfirmImportAsset,
	CreateExamCategory,
	CreateExamTest,
	ExamAuthoringTest,
	ExamCategory,
	ExamSkill,
	ExamSubType,
	ExamTestMetadata,
	ExamType,
	Pagination,
	PresignedImport,
	PublishStatus,
	UpdateExamCategory,
	UpdateExamTest,
	UploadedExamMedia,
} from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { ApiError, api } from "#/lib/api";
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

/** basename() for a content.json asset sourceId/path — "images/foo.png" and
 *  "foo.png" both resolve to "foo.png", matching how the import folder's
 *  files are matched by filename regardless of nesting. */
function basename(sourceId: string): string {
	return sourceId.split("/").pop() ?? sourceId;
}

/** Imports a TOEIC test straight from a folder (content.json + every image/
 *  audio file it references) — the browser equivalent of
 *  scripts/import_toeic_local.py. Skips the release review gate that
 *  import_toeic.py enforces, so the test always lands as draft.
 *
 *  Three steps, none of which proxy file bytes through our own server:
 *  1. presign — send content.json, get one presigned MinIO upload URL per
 *     declared asset back.
 *  2. PUT every selected file straight to its presigned URL (plain fetch,
 *     not the `api()` helper — see uploadStoryAsset for why).
 *  3. confirm — the server re-verifies each upload's real hash against
 *     content.json (it never saw the bytes in transit) and creates the
 *     draft test. */
export async function importToeicLocal(input: {
	categorySlug: string;
	categoryTitle: string;
	testSlug: string;
	content: File;
	files: File[];
}): Promise<ExamAuthoringTest> {
	const content: unknown = JSON.parse(await input.content.text());
	const presigned = await api<PresignedImport>(
		API_ROUTES.EXAMS.TESTS.IMPORT_TOEIC_LOCAL_PRESIGN,
		{
			method: "POST",
			body: JSON.stringify({
				categorySlug: input.categorySlug,
				categoryTitle: input.categoryTitle,
				testSlug: input.testSlug,
				content,
			}),
		},
	);

	const filesByName = new Map(input.files.map((file) => [file.name, file]));
	const assets: ConfirmImportAsset[] = [];
	await Promise.all(
		presigned.assets.map(async (asset) => {
			const file = filesByName.get(basename(asset.sourceId));
			if (!file) {
				throw new ApiError(
					400,
					`Missing uploaded file for ${basename(asset.sourceId)}`,
				);
			}
			const put = await fetch(asset.uploadUrl, {
				method: "PUT",
				body: file,
				headers: { "Content-Type": file.type || asset.contentType },
			});
			if (!put.ok) {
				throw new ApiError(put.status, `Upload failed for ${file.name}`);
			}
			assets.push({ sourceId: asset.sourceId, objectKey: asset.objectKey });
		}),
	);

	return api<ExamAuthoringTest>(
		API_ROUTES.EXAMS.TESTS.IMPORT_TOEIC_LOCAL_CONFIRM,
		{
			method: "POST",
			body: JSON.stringify({
				categorySlug: input.categorySlug,
				categoryTitle: input.categoryTitle,
				testSlug: input.testSlug,
				content,
				assets,
			}),
		},
	);
}
