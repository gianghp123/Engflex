type ApiId = string | number;

/** Backend paths only. No hardcoded URLs in services — import from here. */
export const API_ROUTES = {
	VIDEO_TRANSCRIPTS: {
		LIST: "/video-transcripts",
		BY_ID: (id: ApiId) => `/video-transcripts/${id}`,
		BY_VIDEO: (id: ApiId) => `/video-transcripts/video-exercise/${id}`,
	},
	PROFILES: {
		ME: "/profiles/me",
		BY_ID: (id: ApiId) => `/profiles/${id}`,
		SETTINGS: "/profiles/settings",
	},
	PRONUNCIATION: {
		RESPEAK: "/pronunciation/respeak",
	},
	VOCABULARY: {
		LIST: "/vocabulary",
		BY_ID: (id: ApiId) => `/vocabulary/${id}`,
	},
	VOCABULARY_ITEMS: {
		LIST: "/vocabulary-items",
		LOOKUP: "/vocabulary-items/lookup",
		IPA: "/vocabulary-items/ipa",
		GENERATE: "/vocabulary-items/generate",
		AUDIO: (id: ApiId) => `/vocabulary-items/${id}/audio`,
		BY_ID: (id: ApiId) => `/vocabulary-items/${id}`,
		REVIEWS: (id: ApiId) => `/vocabulary-items/${id}/reviews`,
	},
	VOCABULARY_REVIEWS: {
		QUEUE: "/vocabulary-reviews/queue",
		SUBMIT: "/vocabulary-reviews",
		RELEARN: "/vocabulary-reviews/relearn",
		TODAY: "/vocabulary-reviews/today",
	},
	VOCABULARY_DECKS: {
		LIST: "/vocabulary-decks",
		BY_ID: (id: ApiId) => `/vocabulary-decks/${id}`,
	},
	VOCABULARY_DECK_ITEMS: {
		LIST: "/vocabulary-deck-items",
		BY_ID: (id: ApiId) => `/vocabulary-deck-items/${id}`,
	},
	VOCABULARY_CATEGORIES: {
		LIST: "/vocabulary-categories",
		BY_ID: (id: ApiId) => `/vocabulary-categories/${id}`,
	},
	USER_VOCABULARY: {
		LIST: "/user-vocabulary",
		WORDS: "/user-vocabulary/words",
		BY_ITEM_ID: (itemId: ApiId) => `/user-vocabulary/${itemId}`,
		NOTE: (itemId: ApiId) => `/user-vocabulary/${itemId}/note`,
	},
	VIDEO_EXERCISES: {
		LIST: "/video-exercises",
		BY_ID: (id: ApiId) => `/video-exercises/${id}`,
	},
	VIDEO_CATEGORIES: {
		LIST: "/video-categories",
		BY_ID: (id: ApiId) => `/video-categories/${id}`,
	},
	LESSON_SECTIONS: {
		LIST: "/lesson-sections",
		BY_ID: (id: ApiId) => `/lesson-sections/${id}`,
	},
	LESSON_ACTIVITIES: {
		LIST: "/lesson-activities",
		BY_ID: (id: ApiId) => `/lesson-activities/${id}`,
		UPLOAD_AUDIO: "/lesson-activities/upload",
	},
	ADMIN: {
		VOCABULARY_DECKS: "/admin/vocabulary-decks",
		VOCABULARY_ITEMS: "/admin/vocabulary-items",
		LESSON_ACTIVITY: (id: ApiId) => `/admin/lesson-activities/${id}`,
		USERS: "/admin/users",
		USER_ROLE: (id: ApiId) => `/admin/users/${id}/role`,
		USER_SUBSCRIPTIONS: (id: ApiId) => `/admin/users/${id}/subscriptions`,
		USER_SUBSCRIPTION_DETAIL: (id: ApiId) =>
			`/admin/users/${id}/subscription-detail`,
		PREMIUM_PLANS: "/admin/premium/plans",
		PREMIUM_PLAN: (plan: ApiId) => `/admin/premium/plans/${plan}`,
		PREMIUM_FEATURES: "/admin/premium/features",
		PREMIUM_FEATURE: (id: ApiId) => `/admin/premium/features/${id}`,
		PREMIUM_SUBSCRIPTIONS: "/admin/premium/subscriptions",
		PREMIUM_LIMITS: "/admin/premium/limits",
		PREMIUM_LIMIT: (plan: ApiId) => `/admin/premium/limits/${plan}`,
		PREMIUM_ACTION_COSTS: "/admin/premium/action-costs",
		USER_USAGE: (id: ApiId) => `/admin/users/${id}/usage`,
		USER_CREDIT_GRANT: (id: ApiId) => `/admin/users/${id}/credits/grant`,
		VOICE_SETTINGS: "/admin/voice-settings",
		CONVERSATION_REPORTS: "/admin/conversation-reports",
		CONVERSATION_REPORT_RESOLVE: (id: ApiId) =>
			`/admin/conversation-reports/${id}/resolve`,
		CONVERSATIONS_ATTENTION: "/admin/conversations/attention",
	},
	PAYMENTS: {
		ME: "/premium/me",
		USAGE: "/premium/usage",
		SEPAY_CHECKOUT: "/payments/sepay/checkout",
		SEPAY_STATUS: (reference: string) => `/payments/sepay/status/${reference}`,
	},
	PRICING: {
		CATALOG: "/pricing",
	},
	PERSONAS: {
		LIST: "/personas",
		BY_ID: (id: ApiId) => `/personas/${id}`,
	},
	SCENARIOS: {
		LIST: "/scenarios",
		BY_ID: (id: ApiId) => `/scenarios/${id}`,
		BY_SLUG: (slug: string) => `/scenarios/by-slug/${slug}`,
		TOPICS: "/scenario-topics",
	},
	CONVERSATIONS: {
		LIST: "/conversations",
		BY_ID: (id: ApiId) => `/conversations/${id}`,
		CREATE: "/conversations",
		START: (id: ApiId) => `/conversations/${id}/start`,
		OFFER: (id: ApiId) => `/conversations/${id}/offer`,
		END: (id: ApiId) => `/conversations/${id}/end`,
		ANALYZE_TURN: (id: ApiId, position: number) =>
			`/conversations/${id}/turns/${position}/analyze`,
		// The correction modal. Go proxies transcript commands and retake audio
		// to the live engine session.
		TRANSCRIPT: (id: ApiId) => `/conversations/${id}/transcript`,
		TRANSCRIBE: (id: ApiId) => `/conversations/${id}/transcribe`,
		SUMMARIZE: (id: ApiId) => `/conversations/${id}/summarize`,
		REPORT: (id: ApiId) => `/conversations/${id}/report`,
	},
	LESSONS: {
		LIST: "/lessons",
		BY_ID: (id: ApiId) => `/lessons/${id}`,
		BY_SLUG: (slug: string) => `/lessons/by-slug/${slug}`,
		PROGRESS: "/lessons/progress",
		START_ATTEMPT: (id: ApiId) => `/lessons/${id}/attempts`,
		OPEN_ATTEMPT: (id: ApiId) => `/lessons/${id}/attempts/open`,
		LATEST_ATTEMPT: (id: ApiId) => `/lessons/${id}/attempts/latest`,
		ATTEMPTS: (id: ApiId) => `/lessons/${id}/attempts`,
		ATTEMPT: (lessonId: ApiId, attemptId: ApiId) =>
			`/lessons/${lessonId}/attempts/${attemptId}`,
		STATE: (activityId: ApiId, attemptId: ApiId) =>
			`/lesson-activities/${activityId}/attempts/${attemptId}/state`,
		CHECK: (activityId: ApiId) => `/lesson-activities/${activityId}/check`,
		SCORE: (activityId: ApiId) => `/lesson-activities/${activityId}/score`,
		PRONOUNCE: (activityId: ApiId) =>
			`/lesson-activities/${activityId}/pronounce`,
		REDACT_WRITING: (attemptId: ApiId) =>
			`/lesson-activities/attempts/${attemptId}/writing`,
		WRITING_STATE: (activityId: ApiId, attemptId: ApiId) =>
			`/lesson-activities/${activityId}/attempts/${attemptId}/writing`,
	},
	PROGRESS: {
		SUMMARY: "/progress",
	},
	VIDEOS: {
		LIST: "/video-exercises",
		BY_ID: (id: ApiId) => `/video-exercises/${id}`,
		BY_SLUG: (slug: string) => `/video-exercises/by-slug/${slug}`,
		CATEGORIES_PREVIEW: "/video-categories/preview",
		ATTEMPTS: {
			START: (id: ApiId) => `/video-exercises/${id}/attempts`,
			OPEN: (id: ApiId) => `/video-exercises/${id}/attempts/open`,
			SAVE_PROGRESS: (id: ApiId, attemptId: ApiId) =>
				`/video-exercises/${id}/attempts/${attemptId}/progress`,
			COMPLETE: (id: ApiId, attemptId: ApiId) =>
				`/video-exercises/${id}/attempts/${attemptId}/complete`,
			PRONOUNCE: (id: ApiId, attemptId: ApiId) =>
				`/video-exercises/${id}/attempts/${attemptId}/pronounce`,
		},
	},
	STORIES: {
		LIST: "/stories",
		BATCH: "/stories/batch",
		BY_ID: (id: ApiId) => `/stories/${id}`,
		BY_SLUG: (slug: string) => `/stories/by-slug/${slug}`,
		TOPICS: "/stories/topics",
		UPLOAD: "/stories/upload",
	},
	BOOKMARKS: {
		LIST: "/bookmarks",
		LIBRARY: "/bookmarks/library",
		CREATE: "/bookmarks",
		LESSON: {
			DELETE: (id: ApiId) => `/bookmarks/lessons/${id}`,
			NOTE: (id: ApiId) => `/bookmarks/lessons/${id}/note`,
		},
		VIDEO: {
			DELETE: (id: ApiId) => `/bookmarks/videos/${id}`,
			NOTE: (id: ApiId) => `/bookmarks/videos/${id}/note`,
		},
		STORY: {
			DELETE: (id: ApiId) => `/bookmarks/stories/${id}`,
			NOTE: (id: ApiId) => `/bookmarks/stories/${id}/note`,
		},
	},
	COMMENTS: {
		LIST: "/comments",
		CREATE: "/comments",
		UPDATE: (id: ApiId) => `/comments/${id}`,
		DELETE: (id: ApiId) => `/comments/${id}`,
	},
	CHAT: {
		// STREAM is reached through the same-origin proxy route, not the
		// serverFn client: EventSource cannot send an Authorization header
		// and the RPC transport buffers the whole body.
		STREAM: "/chat/stream",
		MESSAGES: "/chat/messages",
		SEND: "/chat/messages",
	},
	ASSIST: {
		TRANSLATE: "/assist/translate",
	},
	EXAMS: {
		CATEGORIES: {
			LIST: "/exam-categories",
			ADMIN_LIST: "/admin/exam-categories",
			CREATE: "/exam-categories",
			UPDATE: (id: ApiId) => `/exam-categories/${id}`,
			DELETE: (id: ApiId) => `/exam-categories/${id}`,
			TESTS: (categoryId: ApiId) => `/exam-categories/${categoryId}/tests`,
			ADMIN_TESTS: (categoryId: ApiId) =>
				`/admin/exam-categories/${categoryId}/tests`,
		},
		TESTS: {
			BY_ID: (id: ApiId) => `/exam-tests/${id}`,
			BY_SLUG: (slug: string) => `/exam-tests/by-slug/${slug}`,
			START_ATTEMPT: (id: ApiId) => `/exam-tests/${id}/attempts`,
			CREATE: "/exam-tests",
			UPDATE: (id: ApiId) => `/exam-tests/${id}`,
			DELETE: (id: ApiId) => `/exam-tests/${id}`,
			PUBLISH: (id: ApiId) => `/exam-tests/${id}/publish`,
			UNPUBLISH: (id: ApiId) => `/exam-tests/${id}/unpublish`,
			UPLOAD: "/exam-tests/upload",
			IMPORT_TOEIC_LOCAL: "/exam-tests/import-toeic-local",
			// Separate from BY_ID: that one strips answer keys for
			// learners, authoring needs the whole document.
			AUTHORING: (id: ApiId) => `/admin/exam-tests/${id}`,
		},
		ATTEMPTS: {
			LIST: "/exam-attempts",
			STATISTICS: "/exam-attempts/statistics",
			CANCEL: (id: ApiId) => `/exam-attempts/${id}/cancel`,
			BY_ID: (id: ApiId) => `/exam-attempts/${id}`,
			AI_REVIEW: (id: ApiId) => `/exam-attempts/${id}/ai-review`,
			STUDY_PLAN: (id: ApiId) => `/exam-attempts/${id}/study-plan`,
		},
	},
} as const;

/**
 * Server-side API base fallback for local dev (no Coolify env). The
 * production value comes from the `API_INTERNAL_URL` runtime env (bulk);
 * this literal lives here — the backend-URLs module, exempt from the
 * hardcoded-route guard — so services never spell an origin themselves.
 */
export const API_INTERNAL_URL_FALLBACK = "http://localhost:8000/api/v1";
