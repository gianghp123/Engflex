/** Centralized app route URLs. Use these instead of hardcoding paths. */
export const APP_ROUTES = {
	/** Public landing page — the front door for signed-out visitors. */
	LANDING: "/",
	HOME: "/home",
	MISTAKES: "/mistakes",
	ABOUT: "/about",
	PRICING: "/pricing",
	ONBOARDING: "/onboarding",
	NOTES: {
		LIST: "/notes",
	},
	CHAT: {
		ROOM: "/chat",
		/** Same-origin SSE proxy, not a backend path: EventSource cannot
		 *  send an Authorization header, so the stream goes through our own
		 *  server route (routes/api/chat/stream.ts) which mints the Bearer. */
		STREAM: "/api/chat/stream",
	},
	LESSONS: {
		LIST: "/lessons",
		DETAIL: "/lessons/$slug",
		PRACTICE: "/lessons/$slug/practice",
		SUMMARY: "/lessons/$slug/summary",
		SUMMARY_ATTEMPT: "/lessons/$slug/summary/$attemptId",
	},
	VOCABULARY: {
		LIST: "/vocabulary",
		DETAIL: "/vocabulary/$itemId",
	},
	VOICE: {
		LIST: "/voice",
		SCENARIOS: "/voice/scenarios",
		SCENARIO: "/voice/scenarios/$slug",
		ROOM: "/voice/room/$conversationId",
		/** Past sessions: the list and one session's review. */
		HISTORY: {
			LIST: "/voice/history",
			DETAIL: "/voice/history/$conversationId",
		},
		SIGNAL_START: "/api/voice/$conversationId/start",
		SIGNAL_OFFER: "/api/voice/$conversationId/offer",
		SIGNAL_END: "/api/voice/$conversationId/end",
	},
	VIDEOS: {
		LIST: "/videos",
		DICTATION: "/videos/$slug/dictation",
		SHADOWING: "/videos/$slug/shadowing",
		CATEGORY: "/videos/categories/$categorySlug",
	},
	STORIES: {
		LIST: "/stories",
		DETAIL: "/stories/$slug",
	},
	MEDIA: {
		DETAIL: "/api/media/$",
	},
	/** Static audio under `public/` — not a backend path. */
	AUDIO: {
		MINIMAL_PAIRS: "/audio/minimal-pairs",
	},
	EXAMS: {
		TOEIC: {
			LIST: "/exams/toeic",
			CATEGORY: "/exams/toeic/$categorySlug",
			TEST: "/exams/toeic/$categorySlug/$testSlug",
			SESSION: "/exams/toeic/session/$id",
			RESULT: "/exams/toeic/session/$id/result",
			HISTORY: "/exams/toeic/history",
		},
		IELTS: {
			LIST: "/exams/ielts",
			CATEGORY: "/exams/ielts/$categorySlug",
			TEST: "/exams/ielts/$categorySlug/$testSlug",
			SESSION: "/exams/ielts/session/$id",
			RESULT: "/exams/ielts/session/$id/result",
			HISTORY: "/exams/ielts/history",
		},
	},
	/**
	 * Clerk's catch-all pages. The file routes are `/sign-in/$` splats, so a
	 * typed `to` needs the splat id — but `redirect({ href })` bypasses route
	 * resolution entirely and must carry a plain URL, or the browser navigates
	 * to a literal `$`. These values are therefore href-only.
	 */
	AUTH: {
		SIGN_IN: "/sign-in",
		SIGN_UP: "/sign-up",
	},
	/** Dedicated status pages, both rendered by `components/common/error-page`. */
	ERROR: {
		NOT_FOUND: "/not-found",
		SERVER: "/error",
	},
	ADMIN: {
		EXAMS: "/admin/exams",
		OVERVIEW: "/admin",
		VOCABULARY: "/admin/vocabulary",
		VIDEOS: "/admin/videos",
		SCENARIOS: "/admin/scenarios",
		LESSONS: "/admin/lessons",
		STORIES: "/admin/stories",
		USERS: "/admin/users",
		PREMIUM: "/admin/premium",
		REPORTS: "/admin/reports",
	},
	PAYMENTS: {
		PRICING: "/payments/pricing",
		USAGE: "/payments/usage",
		RETURN: "/payments/vnpay/return",
	},
} as const;
