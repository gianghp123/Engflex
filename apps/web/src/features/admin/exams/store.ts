import type { ExamReviewContent } from "@engflex/contracts";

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
}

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
