import type {
	ExamReviewContent,
	ExamSkill,
	ExamSubType,
	IeltsAsset,
	IeltsReviewContent,
} from "@engflex/contracts";

/**
 * The editor's in-memory shape for one test.
 *
 * It is no longer the persistence model — the admin endpoints own that,
 * see features/admin/exams/{service,queries}.ts — just the buffer the
 * editor dialog mutates while someone types. `sourceKey` is intentionally
 * absent: it is server-generated into the "admin:<uuid>" namespace, and
 * letting the editor touch it would mean admins could land in a state the
 * DB's own CHECK constraint forbids.
 *
 * `id` keeps a client-only UUID on a brand-new draft so the editor's
 * inner state has something to key on; it is discarded on Create. On
 * Update we carry the server id instead.
 */
export interface ExamDraft {
	id: string;
	slug: string;
	content: ExamReviewContent;
	validationError?: string;
}

export interface IeltsExamDraft {
	id: string;
	slug: string;
	title: string;
	skill: ExamSkill;
	subType: ExamSubType;
	contentJson: string;
	validationError?: string;
}

export const EXAM_SLUG_PATTERN = /^[a-z0-9]+(-[a-z0-9]+)*$/;

export function newExamDraft(): ExamDraft {
	const id = crypto.randomUUID();
	return {
		id,
		slug: "",
		content: {
			schemaVersion: "0.1.0",
			collectionId: "",
			testId: id,
			testNumber: 1,
			title: "",
			audioAssetId: "",
			assets: [],
			parts: [],
		},
	};
}

export function newIeltsDraft(defaultSubType?: ExamSubType): IeltsExamDraft {
	const id = crypto.randomUUID();
	const subType: ExamSubType = defaultSubType ?? "academic";
	const starter: IeltsReviewContent = {
		schemaVersion: "1.0.0",
		testId: "",
		title: "",
		skill: "reading",
		subType,
		sections: [
			{
				sectionNumber: 1,
				title: "Section 1",
				passages: [
					{
						id: "passage-1",
						title: "Passage 1",
						label: null,
						content: [{ id: "p-1", label: null, text: "" }],
					},
				],
				questionGroups: [
					{
						id: "group-1",
						type: "multiple_choice",
						title: "Questions 1-1",
						instructions: "Choose the correct letter, A, B, C or D.",
						questions: [
							{
								id: "q-1",
								questionNumber: 1,
								stem: "",
								options: [
									{ key: "A", text: "" },
									{ key: "B", text: "" },
									{ key: "C", text: "" },
									{ key: "D", text: "" },
								],
								correctKey: "A",
								correctKeys: [],
								correctAnswers: [],
								explanation: null,
								vietnameseExplanation: null,
								sourceAnswer: null,
							},
						],
						context: [],
					},
				],
				audioAssetId: null,
				transcript: [],
			},
		],
		assets: [],
	};
	return {
		id,
		slug: "",
		title: "",
		skill: "reading",
		subType,
		contentJson: JSON.stringify(starter, null, 2),
	};
}

export type IeltsJsonSummary =
	| {
			ok: true;
			value: Record<string, unknown>;
			sectionsCount: number;
			questionsCount: number;
			assets: IeltsAsset[];
	  }
	| {
			ok: false;
			error: string;
	  };

export function summarizeIeltsJson(raw: string): IeltsJsonSummary {
	try {
		const parsed: unknown = JSON.parse(raw);
		if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
			return { ok: false, error: "JSON root must be an object" };
		}
		const obj = parsed as Record<string, unknown>;
		const sections = Array.isArray(obj.sections) ? obj.sections : [];
		let questionsCount = 0;
		for (const section of sections) {
			if (!section || typeof section !== "object") continue;
			const groups = (section as Record<string, unknown>).questionGroups;
			if (!Array.isArray(groups)) continue;
			for (const group of groups) {
				if (!group || typeof group !== "object") continue;
				const questions = (group as Record<string, unknown>).questions;
				if (Array.isArray(questions)) questionsCount += questions.length;
			}
		}
		const assets: IeltsAsset[] = Array.isArray(obj.assets)
			? obj.assets.filter(
					(a): a is IeltsAsset =>
						Boolean(a) &&
						typeof a === "object" &&
						typeof (a as Record<string, unknown>).sourceId === "string",
				)
			: [];
		return {
			ok: true,
			value: obj,
			sectionsCount: sections.length,
			questionsCount,
			assets,
		};
	} catch (err) {
		return {
			ok: false,
			error: err instanceof Error ? err.message : "Invalid JSON",
		};
	}
}

// The legacy in-memory TanStack store and its CategoryDraft shape used to
// seed a demo category and test at mount — useful when there was no
// backend, misleading now that writes go to the server. Both removed.

/**
 * Draft integrity, not a claim that an incomplete draft is publishable.
 *
 * This is a UX affordance only — it gates the Save button and highlights
 * fields. The authoritative validator is on the server (toeic.ParseContent
 * / ielts.ParseContent), which is strictly stricter: a draft that fails
 * this one is definitely not publishable, and one that passes still might
 * not be.
 */
export function validExamDraft(test: ExamDraft): boolean {
	if (!test.slug.trim() || !test.content.title.trim()) return false;
	const ids = new Set<string>(),
		numbers = new Set<number>(),
		parts = new Set<number>();
	const assets = new Set(test.content.assets.map((asset) => asset.sourceId));
	if (
		assets.size !== test.content.assets.length ||
		test.content.assets.some(
			(asset) =>
				!asset.sourceId.trim() || !/^[a-f0-9]{64}$/i.test(asset.sha256),
		)
	)
		return false;
	if (test.content.audioAssetId && !assets.has(test.content.audioAssetId))
		return false;
	function unique(id: string) {
		if (!id.trim() || ids.has(id)) return false;
		ids.add(id);
		return true;
	}
	for (const part of test.content.parts) {
		if (
			!Number.isInteger(part.partNumber) ||
			part.partNumber < 1 ||
			part.partNumber > 7 ||
			parts.has(part.partNumber) ||
			part.section !== (part.partNumber <= 4 ? "listening" : "reading")
		)
			return false;
		parts.add(part.partNumber);
		for (const item of part.items) {
			if (!unique(item.id) || !["single", "group"].includes(item.type))
				return false;
			const questionIds = new Set(
				item.questions.map((question) => question.id),
			);
			const nodes = new Set<string>();
			for (const block of [
				...item.media,
				...item.passages.flatMap((passage) => passage.blocks),
			]) {
				if (!unique(block.id) || (block.assetId && !assets.has(block.assetId)))
					return false;
				for (const node of block.inline) {
					if (
						!unique(node.id) ||
						(node.questionId && !questionIds.has(node.questionId))
					)
						return false;
					nodes.add(node.id);
				}
			}
			for (const passage of item.passages)
				if (!unique(passage.id)) return false;
			for (const line of item.transcript) if (!unique(line.id)) return false;
			for (const audio of [item.itemAudio, item.stimulusAudio]) {
				if (
					audio &&
					(!assets.has(audio.assetId) ||
						audio.startTime == null ||
						audio.endTime == null ||
						!Number.isFinite(audio.startTime) ||
						!Number.isFinite(audio.endTime) ||
						audio.startTime < 0 ||
						audio.endTime <= audio.startTime)
				)
					return false;
			}
			for (const question of item.questions) {
				if (
					!unique(question.id) ||
					!Number.isInteger(question.questionNumber) ||
					question.questionNumber < 1 ||
					question.questionNumber > 200 ||
					numbers.has(question.questionNumber)
				)
					return false;
				numbers.add(question.questionNumber);
				if (
					!question.options.length ||
					new Set(question.options.map((option) => option.key)).size !==
						question.options.length ||
					!question.options.some(
						(option) => option.key === question.correctKey,
					) ||
					question.targetIds.some((id) => !nodes.has(id))
				)
					return false;
			}
		}
	}
	return true;
}
