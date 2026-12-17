import type {
	Conversation,
	ConversationMode,
	ConversationObjective,
	ConversationSession,
	ConversationSummary,
	ConversationSummaryDTO,
	Feedback,
	ListScenarios,
	Pagination,
	Scenario,
	ScenarioTopic,
	StartConversation,
	TranscribeResult,
	TranscriptResult,
} from "@engflex/contracts";
import { API_ROUTES } from "#/app/api-routes";
import { ApiError, api, apiPage } from "#/lib/api/api";
import { explanationLanguage } from "#/lib/language/explanation-language";

export type { ConversationObjective, ConversationSummaryDTO };

/** A 409 from POST /conversations when this account already has a fresh
 *  pending/live conversation. Render ActiveCallDialog; never derive this
 *  from cached conversation data. */
export function isActiveConversation(error: unknown): error is ApiError {
	return error instanceof ApiError && error.code === "active_conversation";
}

/**
 * Generate (or return the stored) post-session summary. The first view
 * computes it from turns and stores it; later views read the stored column
 * (`POST /conversations/:id/summarize`). The language is read at request
 * time, so a new recap is generated in the chosen explanation language; an
 * already-stored recap keeps its language unless `regenerate` explicitly
 * replaces it.
 */
export function summarizeConversation(
	id: string,
	regenerate = false,
): Promise<ConversationSummaryDTO> {
	return api<ConversationSummaryDTO>(
		API_ROUTES.CONVERSATIONS.SUMMARIZE(id),
		{
			method: "POST",
			body: JSON.stringify({
				language: explanationLanguage(),
				...(regenerate ? { regenerate: true } : {}),
			}),
		},
		{ withCredentials: true },
	);
}

/** The three actions of the correction modal, in the engine's vocabulary. */
export type TranscriptAction = "review" | "send" | "dismiss";

export function createConversation(
	input: StartConversation,
): Promise<Conversation> {
	return api<Conversation>(
		API_ROUTES.CONVERSATIONS.CREATE,
		{
			method: "POST",
			body: JSON.stringify(input),
		},
		{ withCredentials: true },
	);
}

export function getConversation(id: string): Promise<Conversation> {
	return api<Conversation>(API_ROUTES.CONVERSATIONS.BY_ID(id), undefined, {
		withCredentials: true,
	});
}

export function endConversation(id: string): Promise<Conversation> {
	return api<Conversation>(
		API_ROUTES.CONVERSATIONS.END(id),
		{ method: "POST" },
		{ withCredentials: true },
	);
}

export type { Conversation, ConversationSession };

export function analyzeTurn(
	conversationId: string,
	position: number,
): Promise<Feedback> {
	// The body carries only the explanation language, and it is read here at
	// request time from the topbar explanation-language setting, so every
	// call picks it up without a value threaded through the call chain.
	return api<Feedback>(
		API_ROUTES.CONVERSATIONS.ANALYZE_TURN(conversationId, position),
		{
			method: "POST",
			body: JSON.stringify({ language: explanationLanguage() }),
		},
		{ withCredentials: true },
	);
}

/**
 * The correction modal's one command. The engine owns the reviewed turn and
 * resolves which turn is corrected, so nothing here names a turn.
 */
export function transcriptCommand(
	conversationId: string,
	action: TranscriptAction,
	text?: string,
): Promise<TranscriptResult> {
	return api<TranscriptResult>(
		API_ROUTES.CONVERSATIONS.TRANSCRIPT(conversationId),
		{ method: "POST", body: JSON.stringify({ action, text: text ?? "" }) },
		{ withCredentials: true },
	);
}

/**
 * A recorded re-speak for the correction modal. Multipart, so the browser
 * sets its own boundary; the sentence comes back for the field and nothing
 * is committed.
 */
export function transcribeAudio(
	conversationId: string,
	audio: Blob,
	filename: string,
): Promise<TranscribeResult> {
	const form = new FormData();
	form.append("audio", audio, filename);
	return api<TranscribeResult>(
		API_ROUTES.CONVERSATIONS.TRANSCRIBE(conversationId),
		{ method: "POST", body: form },
		{ withCredentials: true },
	);
}

/**
 * One page of the scenario catalog. Params are the generated request DTO
 * (`ListScenarios`) made partial — `random` swaps the newest-first order for
 * `random()`, so the home card can pull two surprises.
 */
export function listScenarios(
	params?: Partial<ListScenarios>,
): Promise<{ items: Scenario[]; pagination: Pagination }> {
	const query: Record<string, string> = {};
	if (params?.topicId) query.topicId = params.topicId;
	if (params?.random) query.random = "true";
	if (params?.page) query.page = String(params.page);
	if (params?.pageSize) query.pageSize = String(params.pageSize);
	return apiPage<Scenario>(
		API_ROUTES.SCENARIOS.LIST,
		{ method: "GET" },
		{ withCredentials: true, query },
	);
}

/** Every topic in position order, each carrying up to `previewK` eligible
 * scenarios with their partner persona — one banner per topic. */
export function listTopicsWithPreview(params?: {
	previewK?: number;
	difficulty?: string;
	search?: string;
}): Promise<ScenarioTopic[]> {
	const query: Record<string, string> = {};
	query.previewK = String(params?.previewK ?? 3);
	if (params?.difficulty) query.difficulty = params.difficulty;
	if (params?.search?.trim()) query.search = params.search.trim();
	return api<ScenarioTopic[]>(
		API_ROUTES.SCENARIOS.TOPICS,
		{ method: "GET" },
		{ withCredentials: true, query },
	);
}

export function getScenarioById(id: string): Promise<Scenario> {
	return api<Scenario>(API_ROUTES.SCENARIOS.BY_ID(id), undefined, {
		withCredentials: true,
	});
}

export function getScenarioBySlug(slug: string): Promise<Scenario> {
	return api<Scenario>(API_ROUTES.SCENARIOS.BY_SLUG(slug), undefined, {
		withCredentials: true,
	});
}

/** One page of the caller's finished conversations, newest first. */
export function listConversations(params: {
	scenarioId?: string;
	page?: number;
	pageSize?: number;
	mode?: ConversationMode;
	from?: string;
	to?: string;
}): Promise<{ items: ConversationSummary[]; pagination: Pagination }> {
	const query: Record<string, string> = {};
	if (params.scenarioId) query.scenarioId = params.scenarioId;
	if (params.page) query.page = String(params.page);
	if (params.pageSize) query.pageSize = String(params.pageSize);
	if (params.mode) query.mode = params.mode;
	if (params.from) query.from = params.from;
	if (params.to) query.to = params.to;
	return apiPage<ConversationSummary>(
		API_ROUTES.CONVERSATIONS.LIST,
		{ method: "GET" },
		{ withCredentials: true, query },
	);
}
