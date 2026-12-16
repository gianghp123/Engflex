import type {
	ExamSkill,
	ExamSubType,
	UploadedExamMedia,
} from "@engflex/contracts";
import { EXAM_SKILL_VALUES, EXAM_SUB_TYPE_VALUES } from "@engflex/contracts";
import {
	AlertTriangle,
	Copy,
	ExternalLink,
	FileJson,
	Image,
	Music,
	Upload,
} from "lucide-react";
import { useId, useRef, useState } from "react";
import { toast } from "sonner";
import { APP_ROUTES } from "#/app/app-route";
import { Button } from "#/components/ui/button";
import { Field, FieldError, FieldLabel } from "#/components/ui/field";
import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "#/components/ui/select";
import { Textarea } from "#/components/ui/textarea";
import { ResourceFormDialog } from "#/features/admin/components/resource-form-dialog";
import {
	EXAM_SLUG_PATTERN,
	type IeltsExamDraft,
	summarizeIeltsJson,
} from "#/features/admin/exams/store";
import { m } from "#/paraglide/messages";
import { AuthorField } from "./exam-editor";
import { ExamMediaUploader } from "./exam-media-uploader";

const IELTS_SKILLS = EXAM_SKILL_VALUES.filter((s) => s !== "full");

export const IELTS_SKILL_LABEL: Record<ExamSkill, () => string> = {
	reading: () => m["admin.exams.ielts.skill.reading"](),
	listening: () => m["admin.exams.ielts.skill.listening"](),
	writing: () => m["admin.exams.ielts.skill.writing"](),
	speaking: () => m["admin.exams.ielts.skill.speaking"](),
	full: () => m["admin.exams.ielts.skill.full"](),
};

export const IELTS_SUBTYPE_LABEL: Record<ExamSubType, () => string> = {
	academic: () => m["admin.exams.ielts.subType.academic"](),
	general_training: () => m["admin.exams.ielts.subType.generalTraining"](),
};

export interface SavedIeltsExam {
	id: string;
	slug: string;
	title: string;
	skill: ExamSkill;
	subType: ExamSubType;
	content: Record<string, unknown>;
}

export function IeltsExamEditor({
	initial,
	categorySlug,
	pending = false,
	onSave,
	onClose,
}: {
	initial: IeltsExamDraft;
	categorySlug: string;
	pending?: boolean;
	onSave: (value: SavedIeltsExam) => void;
	onClose: () => void;
}) {
	const [draft, setDraft] = useState<IeltsExamDraft>(() => ({ ...initial }));
	const [submitError, setSubmitError] = useState<string | null>(null);
	const jsonFileRef = useRef<HTMLInputElement>(null);
	const skillId = useId();
	const subTypeId = useId();
	const jsonId = useId();

	const summary = summarizeIeltsJson(draft.contentJson);

	function handleMediaUploaded(media: UploadedExamMedia) {
		if (!summary.ok) {
			toast.error(m["admin.exams.ielts.invalidJson"]());
			return;
		}
		const existing = Array.isArray(summary.value.assets)
			? (summary.value.assets as Array<Record<string, unknown>>)
			: [];
		const alreadyHas = existing.some((a) => a.sourceId === media.sourceId);
		const nextAssets = alreadyHas
			? existing
			: [
					...existing,
					{
						sourceId: media.sourceId,
						type: media.type,
						sha256: media.sha256,
					},
				];
		const updated = { ...summary.value, assets: nextAssets };
		setDraft((prev) => ({
			...prev,
			contentJson: JSON.stringify(updated, null, 2),
		}));
	}

	async function handleImportJson(file: File | undefined) {
		if (!file) return;
		try {
			const text = await file.text();
			const parsed = summarizeIeltsJson(text);
			if (!parsed.ok) {
				toast.error(m["admin.exams.ielts.invalidJson"]());
				return;
			}
			const obj = parsed.value;
			const importedTitle =
				typeof obj.title === "string" && obj.title.trim()
					? obj.title.trim()
					: undefined;
			const importedSlug =
				typeof obj.testId === "string" &&
				EXAM_SLUG_PATTERN.test(obj.testId.trim())
					? obj.testId.trim()
					: undefined;
			const importedSkill =
				typeof obj.skill === "string" &&
				(IELTS_SKILLS as readonly string[]).includes(obj.skill)
					? (obj.skill as ExamSkill)
					: undefined;
			const importedSubType =
				typeof obj.subType === "string" &&
				(EXAM_SUB_TYPE_VALUES as readonly string[]).includes(obj.subType)
					? (obj.subType as ExamSubType)
					: undefined;

			setDraft((prev) => ({
				...prev,
				title: importedTitle ?? prev.title,
				slug: importedSlug ?? prev.slug,
				skill: importedSkill ?? prev.skill,
				subType: importedSubType ?? prev.subType,
				contentJson: JSON.stringify(obj, null, 2),
			}));
			setSubmitError(null);
			toast.success(m["admin.exams.ielts.importedJson"]());
		} catch {
			toast.error(m["admin.exams.ielts.invalidJson"]());
		}
	}

	function handleFormatJson() {
		if (!summary.ok) {
			toast.error(m["admin.exams.ielts.invalidJson"]());
			return;
		}
		setDraft((prev) => ({
			...prev,
			contentJson: JSON.stringify(summary.value, null, 2),
		}));
	}

	function handleSubmit() {
		const slug = draft.slug.trim();
		const title = draft.title.trim();
		if (!title || !EXAM_SLUG_PATTERN.test(slug)) {
			setSubmitError(m["admin.exams.ielts.invalidMeta"]());
			return;
		}
		if (!summary.ok) {
			setSubmitError(m["admin.exams.ielts.invalidJson"]());
			return;
		}
		setSubmitError(null);
		const synced: Record<string, unknown> = {
			...summary.value,
			testId: slug,
			title,
			skill: draft.skill,
			subType: draft.subType,
		};
		onSave({
			id: draft.id,
			slug,
			title,
			skill: draft.skill,
			subType: draft.subType,
			content: synced,
		});
	}

	return (
		<ResourceFormDialog
			open
			pending={pending}
			onOpenChange={(open) => {
				if (!open) onClose();
			}}
			title={m["admin.exams.ielts.editorTitle"]()}
			onSubmit={handleSubmit}
		>
			{initial.validationError ? (
				<div
					role="alert"
					className="flex items-start gap-2 rounded-lg border border-amber-500/40 bg-amber-500/10 p-3 text-xs text-amber-800 dark:text-amber-300"
				>
					<AlertTriangle className="mt-0.5 size-4 shrink-0" />
					<div className="flex flex-col gap-0.5">
						<span className="font-semibold">
							{m["admin.exams.editor.validationWarning"]()}
						</span>
						<span className="break-all font-mono">
							{initial.validationError}
						</span>
					</div>
				</div>
			) : null}

			<AuthorField
				label={m["admin.exams.fields.title"]()}
				value={draft.title}
				onChange={(title) => setDraft({ ...draft, title })}
			/>
			<AuthorField
				label={m["admin.exams.fields.slug"]()}
				value={draft.slug}
				onChange={(slug) => setDraft({ ...draft, slug })}
			/>

			<div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
				<Field>
					<FieldLabel htmlFor={skillId}>
						{m["admin.exams.ielts.skillLabel"]()}
					</FieldLabel>
					<Select
						value={draft.skill}
						onValueChange={(value) =>
							setDraft({ ...draft, skill: value as ExamSkill })
						}
					>
						<SelectTrigger id={skillId}>
							<SelectValue />
						</SelectTrigger>
						<SelectContent>
							{IELTS_SKILLS.map((value) => (
								<SelectItem key={value} value={value}>
									{IELTS_SKILL_LABEL[value]()}
								</SelectItem>
							))}
						</SelectContent>
					</Select>
				</Field>
				<Field>
					<FieldLabel htmlFor={subTypeId}>
						{m["admin.exams.ielts.subTypeLabel"]()}
					</FieldLabel>
					<Select
						value={draft.subType}
						onValueChange={(value) =>
							setDraft({ ...draft, subType: value as ExamSubType })
						}
					>
						<SelectTrigger id={subTypeId}>
							<SelectValue />
						</SelectTrigger>
						<SelectContent>
							{EXAM_SUB_TYPE_VALUES.map((value) => (
								<SelectItem key={value} value={value}>
									{IELTS_SUBTYPE_LABEL[value]()}
								</SelectItem>
							))}
						</SelectContent>
					</Select>
				</Field>
			</div>

			<div className="flex flex-col gap-2">
				<h3 className="text-sm font-semibold">
					{m["admin.exams.editor.assets"]()}
				</h3>
				<ExamMediaUploader
					examType="ielts"
					categorySlug={categorySlug}
					testSlug={draft.slug}
					onUploaded={handleMediaUploaded}
				/>
				{summary.ok && summary.assets.length > 0 ? (
					<ul className="flex flex-col gap-1.5 rounded-lg border border-border p-2 text-xs">
						{summary.assets.map((asset) => {
							const mediaUrl = APP_ROUTES.MEDIA.DETAIL.replace(
								"$",
								asset.sourceId,
							);
							return (
								<li
									key={asset.sourceId}
									className="flex items-center justify-between gap-2 rounded-md bg-muted/40 px-2 py-1"
								>
									<span className="flex min-w-0 items-center gap-1.5 font-mono">
										{asset.type === "audio" ? (
											<Music className="size-3.5 shrink-0 text-primary" />
										) : (
											<Image className="size-3.5 shrink-0 text-primary" />
										)}
										<span className="truncate">{asset.sourceId}</span>
									</span>
									<span className="flex shrink-0 items-center gap-1">
										<Button
											type="button"
											variant="ghost"
											size="icon-sm"
											aria-label={m["admin.exams.media.copySourceId"]()}
											title={m["admin.exams.media.copySourceId"]()}
											onClick={() => {
												void navigator.clipboard?.writeText(asset.sourceId);
												toast.success(m["admin.exams.media.copied"]());
											}}
										>
											<Copy className="size-3.5" />
										</Button>
										<Button asChild variant="ghost" size="icon-sm">
											<a
												href={mediaUrl}
												target="_blank"
												rel="noreferrer"
												aria-label={m["admin.exams.media.preview"]()}
												title={m["admin.exams.media.preview"]()}
											>
												<ExternalLink className="size-3.5" />
											</a>
										</Button>
									</span>
								</li>
							);
						})}
					</ul>
				) : null}
			</div>

			<div className="flex flex-col gap-2">
				<div className="flex flex-wrap items-center justify-between gap-2">
					<FieldLabel htmlFor={jsonId}>
						{m["admin.exams.ielts.jsonLabel"]()}
					</FieldLabel>
					<div className="flex items-center gap-2">
						<input
							ref={jsonFileRef}
							type="file"
							accept=".json,application/json"
							className="hidden"
							onChange={(event) => {
								const file = event.target.files?.[0];
								event.target.value = "";
								void handleImportJson(file);
							}}
						/>
						<Button
							type="button"
							variant="outline"
							size="sm"
							onClick={() => jsonFileRef.current?.click()}
						>
							<Upload data-icon="inline-start" />
							{m["admin.exams.ielts.importJson"]()}
						</Button>
						<Button
							type="button"
							variant="outline"
							size="sm"
							onClick={handleFormatJson}
						>
							<FileJson data-icon="inline-start" />
							{m["admin.exams.ielts.formatJson"]()}
						</Button>
					</div>
				</div>

				{summary.ok ? (
					<div className="flex flex-wrap gap-2 text-xs text-muted-foreground">
						<span className="chip px-2 py-0.5">
							{m["admin.exams.ielts.summarySections"]({
								count: summary.sectionsCount,
							})}
						</span>
						<span className="chip px-2 py-0.5">
							{m["admin.exams.ielts.summaryQuestions"]({
								count: summary.questionsCount,
							})}
						</span>
						<span className="chip px-2 py-0.5">
							{m["admin.exams.ielts.summaryAssets"]({
								count: summary.assets.length,
							})}
						</span>
					</div>
				) : (
					<FieldError>{summary.error}</FieldError>
				)}

				<Textarea
					id={jsonId}
					value={draft.contentJson}
					onChange={(event) =>
						setDraft({ ...draft, contentJson: event.target.value })
					}
					rows={14}
					className="min-h-64 font-mono text-xs"
					spellCheck={false}
				/>
			</div>

			{submitError ? <FieldError>{submitError}</FieldError> : null}
		</ResourceFormDialog>
	);
}
