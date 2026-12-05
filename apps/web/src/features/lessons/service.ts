import type {
	ActivityState,
	Attempt,
	AttemptProgress,
	CheckResult,
	LessonAttemptHistory,
	LessonDetail,
	LessonProgressSummary,
	LessonRunSummary,
	PronunciationResult,
	RespeakResponse,
	UnitSection,
	WritingScoreResponse,
	WritingStateResponse,
} from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { ApiError, api } from "#/lib/api/api";
import { explanationLanguage } from "#/lib/language/explanation-language";

/** Whole path, unpaginated: sections arrive with units attached. */
export function listSections(params?: {
	level?: string;
}): Promise<UnitSection[]> {
	return api<UnitSection[]>(API_ROUTES.LESSONS.LIST, undefined, {
		query: params?.level ? { level: params.level } : undefined,
	});
}

export function getLessonDetail(id: string): Promise<LessonDetail> {
	return api<LessonDetail>(API_ROUTES.LESSONS.BY_ID(id));
}

export function getLessonDetailBySlug(slug: string): Promise<LessonDetail> {
	return api<LessonDetail>(API_ROUTES.LESSONS.BY_SLUG(slug));
}

export function listLessonProgress(): Promise<LessonProgressSummary[]> {
	return api<LessonProgressSummary[]>(API_ROUTES.LESSONS.PROGRESS, undefined, {
		withCredentials: true,
	});
}

export function checkAnswer(
	activityId: string,
	attemptId: string,
	questionIndex: number,
	key: string,
): Promise<CheckResult> {
	return api<CheckResult>(API_ROUTES.LESSONS.CHECK(activityId), {
		method: "POST",
		body: JSON.stringify({ attemptId, questionIndex, key }),
	});
}

export function pronounceAttempt(
	activityId: string,
	attemptId: string,
	itemIndex: number,
	audio: Blob,
	mime: string,
): Promise<PronunciationResult> {
	const form = new FormData();
	form.append("attemptId", attemptId);
	form.append("itemIndex", String(itemIndex));
	form.append(
		"audio",
		audio,
		mime.includes("wav") ? "attempt.wav" : "attempt.webm",
	);
	return api<PronunciationResult>(API_ROUTES.LESSONS.PRONOUNCE(activityId), {
		method: "POST",
		body: form,
	});
}

export function respeak(
	expectedText: string,
	audio: Blob,
	mime: string,
): Promise<RespeakResponse> {
	const form = new FormData();
	form.append("expectedText", expectedText);
	form.append(
		"audio",
		audio,
		mime.includes("wav") ? "attempt.wav" : "attempt.webm",
	);
	return api<RespeakResponse>(API_ROUTES.PRONUNCIATION.RESPEAK, {
		method: "POST",
		body: form,
	});
}

export function startLessonAttempt(lessonId: string): Promise<Attempt> {
	return api<Attempt>(API_ROUTES.LESSONS.START_ATTEMPT(lessonId), {
		method: "POST",
	});
}

/** Open run with graded questions for resume; 404 when no run is open. */
export function getOpenAttempt(lessonId: string): Promise<AttemptProgress> {
	return api<AttemptProgress>(API_ROUTES.LESSONS.OPEN_ATTEMPT(lessonId));
}

/** Newest completed run with per-part scores; 404 until a run finishes. */
export function getLessonLatestSummary(
	lessonId: string,
): Promise<LessonRunSummary> {
	return api<LessonRunSummary>(API_ROUTES.LESSONS.LATEST_ATTEMPT(lessonId));
}

export function scoreWriting(
	activityId: string,
	attemptId: string,
	text: string,
): Promise<WritingScoreResponse> {
	return api<WritingScoreResponse>(API_ROUTES.LESSONS.SCORE(activityId), {
		method: "POST",
		body: JSON.stringify({
			attemptId,
			text,
			language: explanationLanguage(),
		}),
	});
}

/** Irreversibly clears the stored prose on one attempt; feedback and hash
 *  stay so aggregates remain valid. */
export function redactWriting(attemptId: string): Promise<void> {
	return api<void>(API_ROUTES.LESSONS.REDACT_WRITING(attemptId), {
		method: "DELETE",
	});
}

/** Owner-only rehydration of one writing part. A 404 means the part was never
 *  scored, which the activity renders as an empty history, not an error. */
export function getWritingState(
	activityId: string,
	attemptId: string,
): Promise<WritingStateResponse | null> {
	return api<WritingStateResponse>(
		API_ROUTES.LESSONS.WRITING_STATE(activityId, attemptId),
	).catch((error) => {
		if (error instanceof ApiError && error.status === 404) return null;
		throw error;
	});
}

export function getLessonAttemptHistory(
	lessonId: string,
): Promise<LessonAttemptHistory> {
	return api<LessonAttemptHistory>(API_ROUTES.LESSONS.ATTEMPTS(lessonId));
}

export function getLessonAttemptSummary(
	lessonId: string,
	attemptId: string,
): Promise<LessonRunSummary> {
	return api<LessonRunSummary>(API_ROUTES.LESSONS.ATTEMPT(lessonId, attemptId));
}

export function saveLessonCurrentActivity(
	lessonId: string,
	attemptId: string,
	activityId: string,
): Promise<void> {
	return api<void>(API_ROUTES.LESSONS.ATTEMPT(lessonId, attemptId), {
		method: "PATCH",
		body: JSON.stringify({ currentActivityId: activityId }),
	});
}

export function saveLessonActivityState(
	activityId: string,
	attemptId: string,
	state: ActivityState,
): Promise<void> {
	return api<void>(API_ROUTES.LESSONS.STATE(activityId, attemptId), {
		method: "PUT",
		body: JSON.stringify({ state }),
	});
}

export type {
	Attempt,
	AttemptProgress,
	CheckResult,
	LessonDetail,
	LessonProgressSummary,
	LessonRunSummary,
	PronunciationResult,
	RespeakResponse,
	UnitSection,
	WritingScoreResponse,
	WritingStateResponse,
};
