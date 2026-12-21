import type {
	CEFR,
	PublishStatus,
	SentenceInput,
	StoryItem,
} from "@engflex/contracts";
import { DefaultPageSize } from "@engflex/contracts";
import { useQueryClient } from "@tanstack/react-query";
import { Eye, EyeOff, Pencil, Plus, Trash2, Upload } from "lucide-react";
import { useRef, useState } from "react";
import { toast } from "sonner";
import { Button } from "#/components/ui/button";
import { Field, FieldError, FieldLabel } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "#/components/ui/select";
import { Textarea } from "#/components/ui/textarea";
import {
	Tooltip,
	TooltipContent,
	TooltipTrigger,
} from "#/components/ui/tooltip";
import { ConfirmDeleteDialog } from "#/features/admin/components/confirm-delete-dialog";
import {
	DataTable,
	type DataTableColumn,
} from "#/features/admin/components/data-table";
import { ResourceFormDialog } from "#/features/admin/components/resource-form-dialog";
import { StatusBadge } from "#/features/admin/components/status-badge";
import { useDeleteWithUsage } from "#/features/admin/components/use-delete-with-usage";
import {
	useAdminStories,
	useCreateStory,
	useDeleteStory,
	useUpdateStory,
	useUploadStoryAsset,
} from "#/features/admin/stories/queries";
import {
	storyDetailByIdQueryOptions,
	useStoryTopics,
} from "#/features/stories/queries";
import { getStoryById } from "#/features/stories/service";
import { apiErrorMessage } from "#/lib/api";
import { m } from "#/paraglide/messages";

/** File-picker for one media field: just stages a File locally — nothing
 *  is uploaded yet. The actual presign+PUT happens on Save (see
 *  StoriesPanel.submit), so picking the wrong file and picking again is
 *  free (no wasted upload, no race between two in-flight uploads racing to
 *  "win" the field) and the admin never needs the slug filled in first. */
function FilePicker({
	accept,
	onPicked,
}: {
	accept: string;
	onPicked: (file: File) => void;
}) {
	const inputRef = useRef<HTMLInputElement>(null);

	return (
		<>
			<input
				ref={inputRef}
				type="file"
				accept={accept}
				className="hidden"
				onChange={(event) => {
					const file = event.target.files?.[0];
					event.target.value = "";
					if (!file) return;
					onPicked(file);
				}}
			/>
			<Button
				type="button"
				variant="outline"
				size="icon-sm"
				aria-label="Choose file"
				onClick={() => inputRef.current?.click()}
			>
				<Upload />
			</Button>
		</>
	);
}

/** The admin pastes the full sentence timeline as one JSON array — there's
 *  no per-sentence editor (see the Stories admin scoping decision), so this
 *  is the only way to put reading content on a story at all. Empty text
 *  means "leave the existing timeline untouched" on edit (see UpdateStory);
 *  an explicit `[]` clears it. */
function parseSentences(raw: string): SentenceInput[] | undefined {
	const trimmed = raw.trim();
	if (!trimmed) return undefined;
	const parsed: unknown = JSON.parse(trimmed);
	if (!Array.isArray(parsed)) {
		throw new Error("Sentences must be a JSON array");
	}
	return parsed as SentenceInput[];
}

// Mirrors the server's storyAssetSlugPattern — the upload endpoint keys
// assets under <slug>/assets/, so a blank/invalid slug 400s there. Checked
// client-side at Save time (see submit) rather than per-keystroke, since
// uploads are now deferred to Save and never run against a half-typed slug.
const STORY_SLUG_PATTERN = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;

const CEFR_OPTIONS: CEFR[] = ["A1", "A2", "B1", "B2", "C1", "C2"];

interface StoryFormState {
	slug: string;
	title: string;
	titleVietnamese: string;
	cefrLevel: CEFR | "";
	topic: string;
	thumbnailUrl: string;
	audioUrl: string;
	// Staged media, picked but not yet uploaded — see FilePicker. Uploading
	// (and clearing the matching *Url field, which is derived from the
	// upload result) happens in submit(), once, on Save.
	thumbnailFile: File | null;
	audioFile: File | null;
	duration: string;
	status: "draft" | "published";
	sentencesJson: string;
}

const EMPTY_FORM: StoryFormState = {
	slug: "",
	title: "",
	titleVietnamese: "",
	cefrLevel: "",
	topic: "",
	thumbnailUrl: "",
	audioUrl: "",
	thumbnailFile: null,
	audioFile: null,
	duration: "",
	status: "draft",
	sentencesJson: "",
};

export function StoriesPanel() {
	const [page, setPage] = useState(1);
	const [search, setSearch] = useState("");
	const [cefrFilter, setCefrFilter] = useState<CEFR | "">("");
	const [topicFilter, setTopicFilter] = useState("");
	const [statusFilter, setStatusFilter] = useState<PublishStatus | "">("");
	const pageSize = DefaultPageSize;
	const topicsQuery = useStoryTopics();
	const query = useAdminStories(page, pageSize, {
		search,
		cefr: cefrFilter,
		topic: topicFilter || undefined,
		publishStatus: statusFilter || undefined,
	});
	const createMutation = useCreateStory();
	const updateMutation = useUpdateStory();
	const deleteMutation = useDeleteStory();
	const uploadMutation = useUploadStoryAsset();
	const [uploadingMedia, setUploadingMedia] = useState(false);

	const [dialogOpen, setDialogOpen] = useState(false);
	const [editing, setEditing] = useState<StoryItem | null>(null);
	const [form, setForm] = useState<StoryFormState>(EMPTY_FORM);
	const [error, setError] = useState<string | null>(null);
	const {
		target: deleteTarget,
		usage: deleteUsage,
		open: openDeleteTarget,
		close: closeDeleteTarget,
	} = useDeleteWithUsage<StoryItem>((id) =>
		getStoryById(id).then((d) => d.usage),
	);
	const [loadingSentences, setLoadingSentences] = useState(false);
	const queryClient = useQueryClient();

	function openCreate() {
		setEditing(null);
		setForm(EMPTY_FORM);
		setError(null);
		setDialogOpen(true);
	}

	async function openEdit(story: StoryItem) {
		setEditing(story);
		setForm({
			slug: story.slug,
			title: story.title,
			titleVietnamese: story.titleVietnamese ?? "",
			cefrLevel: story.cefrLevel ?? "",
			topic: story.topic,
			thumbnailUrl: story.thumbnailUrl ?? "",
			audioUrl: story.audioUrl,
			thumbnailFile: null,
			audioFile: null,
			duration: String(story.duration),
			status: story.status === "published" ? "published" : "draft",
			sentencesJson: "",
		});
		setError(null);
		setDialogOpen(true);
		// The list row has no sentences (StoryItem omits them) — fetch the
		// full detail just-in-time so the textarea starts from what's
		// actually saved, not blank (which would read as "clear on submit").
		setLoadingSentences(true);
		try {
			const detail = await queryClient.fetchQuery(
				storyDetailByIdQueryOptions(story.id),
			);
			const sentences = detail.sentences
				.filter((sentence) => sentence != null)
				.map(
					({
						sequence,
						englishText,
						vietnameseText,
						imageUrl,
						startTimestamp,
						endTimestamp,
					}) => ({
						sequence,
						englishText,
						vietnameseText,
						imageUrl: imageUrl ?? undefined,
						startTimestamp,
						endTimestamp,
					}),
				);
			setForm((current) => ({
				...current,
				sentencesJson: JSON.stringify(sentences, null, 2),
			}));
		} finally {
			setLoadingSentences(false);
		}
	}

	async function submit() {
		const slug = form.slug.trim();
		const title = form.title.trim();
		if (!slug || !title || (!form.audioUrl.trim() && !form.audioFile)) {
			setError(m["admin.toast.error"]());
			return;
		}
		if (!STORY_SLUG_PATTERN.test(slug)) {
			setError(
				"Slug must be lowercase letters, digits, and hyphens only (e.g. my-story)",
			);
			return;
		}
		let sentences: SentenceInput[] | undefined;
		try {
			sentences = parseSentences(form.sentencesJson);
		} catch {
			setError("Sentences must be valid JSON array");
			return;
		}
		setError(null);

		// Upload whatever was picked (see FilePicker) now, on Save, not when
		// the file was selected — the admin can pick the wrong file and pick
		// again for free, and the slug is guaranteed valid by this point.
		let thumbnailUrl = form.thumbnailUrl.trim() || undefined;
		let audioUrl = form.audioUrl.trim();
		if (form.thumbnailFile || form.audioFile) {
			setUploadingMedia(true);
			try {
				if (form.thumbnailFile) {
					thumbnailUrl = (
						await uploadMutation.mutateAsync({
							file: form.thumbnailFile,
							slug,
						})
					).url;
				}
				if (form.audioFile) {
					audioUrl = (
						await uploadMutation.mutateAsync({ file: form.audioFile, slug })
					).url;
				}
			} catch (err) {
				setUploadingMedia(false);
				toast.error(apiErrorMessage(err, m["admin.toast.error"]()));
				return;
			}
			setUploadingMedia(false);
		}

		const base = {
			slug,
			title,
			titleVietnamese: form.titleVietnamese.trim() || undefined,
			cefrLevel: form.cefrLevel || undefined,
			topic: form.topic.trim() || "general",
			thumbnailUrl,
			audioUrl,
			duration: Number(form.duration) || 0,
			sentences,
		};
		if (editing) {
			updateMutation.mutate(
				{ id: editing.id, payload: { ...base, status: form.status } },
				{
					onSuccess: () => {
						toast.success(m["admin.toast.updated"]());
						setDialogOpen(false);
					},
					onError: (err) =>
						toast.error(apiErrorMessage(err, m["admin.toast.error"]())),
				},
			);
		} else {
			createMutation.mutate(
				{ ...base, sentences: sentences ?? [] },
				{
					onSuccess: () => {
						toast.success(m["admin.toast.created"]());
						setDialogOpen(false);
					},
					onError: (err) =>
						toast.error(apiErrorMessage(err, m["admin.toast.error"]())),
				},
			);
		}
	}

	function togglePublish(story: StoryItem) {
		const nextStatus = story.status === "published" ? "draft" : "published";
		updateMutation.mutate(
			{
				id: story.id,
				payload: {
					slug: story.slug,
					title: story.title,
					titleVietnamese: story.titleVietnamese,
					cefrLevel: story.cefrLevel,
					topic: story.topic,
					thumbnailUrl: story.thumbnailUrl,
					audioUrl: story.audioUrl,
					duration: story.duration,
					status: nextStatus,
				},
			},
			{
				onSuccess: () =>
					toast.success(
						nextStatus === "published"
							? m["admin.toast.published"]()
							: m["admin.toast.unpublished"](),
					),
				onError: (err) =>
					toast.error(apiErrorMessage(err, m["admin.toast.error"]())),
			},
		);
	}

	function confirmDelete() {
		if (!deleteTarget) return;
		deleteMutation.mutate(deleteTarget.id, {
			onSuccess: () => {
				toast.success(m["admin.toast.deleted"]());
				closeDeleteTarget();
			},
			onError: (err) =>
				toast.error(apiErrorMessage(err, m["admin.toast.error"]())),
		});
	}

	const columns: DataTableColumn<StoryItem>[] = [
		{ id: "title", header: "Title", cell: (row) => row.title },
		{
			id: "topic",
			header: "Topic",
			className: "w-36",
			cell: (row) => row.topic,
		},
		{
			id: "cefr",
			header: "CEFR",
			className: "w-20",
			cell: (row) => row.cefrLevel ?? "—",
		},
		{
			id: "status",
			header: m["admin.table.status"](),
			className: "w-28",
			cell: (row) => (
				<StatusBadge
					status={row.status === "published" ? "published" : "draft"}
				/>
			),
		},
		{
			id: "actions",
			header: m["admin.table.actions"](),
			className: "w-28",
			cell: (row) => (
				<div className="flex items-center gap-1">
					<Tooltip>
						<TooltipTrigger asChild>
							<Button
								type="button"
								variant="outline"
								size="icon-sm"
								aria-label={m["admin.actions.edit"]()}
								onClick={() => openEdit(row)}
							>
								<Pencil />
							</Button>
						</TooltipTrigger>
						<TooltipContent>{m["admin.actions.edit"]()}</TooltipContent>
					</Tooltip>
					<Tooltip>
						<TooltipTrigger asChild>
							<Button
								type="button"
								variant="outline"
								size="icon-sm"
								aria-label={
									row.status === "published"
										? m["admin.actions.unpublish"]()
										: m["admin.actions.publish"]()
								}
								onClick={() => togglePublish(row)}
							>
								{row.status === "published" ? <EyeOff /> : <Eye />}
							</Button>
						</TooltipTrigger>
						<TooltipContent>
							{row.status === "published"
								? m["admin.actions.unpublish"]()
								: m["admin.actions.publish"]()}
						</TooltipContent>
					</Tooltip>
					<Tooltip>
						<TooltipTrigger asChild>
							<Button
								type="button"
								variant="ghost"
								size="icon-sm"
								aria-label={m["admin.actions.delete"]()}
								onClick={() => openDeleteTarget(row)}
							>
								<Trash2 />
							</Button>
						</TooltipTrigger>
						<TooltipContent>{m["admin.actions.delete"]()}</TooltipContent>
					</Tooltip>
				</div>
			),
		},
	];

	return (
		<div className="flex flex-col gap-4">
			<div className="flex flex-wrap items-center gap-3">
				<Input
					placeholder="Search by title"
					value={search}
					onChange={(event) => {
						setSearch(event.target.value);
						setPage(1);
					}}
					className="max-w-sm"
				/>
				<Select
					value={cefrFilter || "all"}
					onValueChange={(value) => {
						setCefrFilter(value === "all" ? "" : (value as CEFR));
						setPage(1);
					}}
				>
					<SelectTrigger className="w-32">
						<SelectValue />
					</SelectTrigger>
					<SelectContent>
						<SelectItem value="all">All CEFR</SelectItem>
						{CEFR_OPTIONS.map((option) => (
							<SelectItem key={option} value={option}>
								{option}
							</SelectItem>
						))}
					</SelectContent>
				</Select>
				<Select
					value={topicFilter || "all"}
					onValueChange={(value) => {
						setTopicFilter(value === "all" ? "" : value);
						setPage(1);
					}}
				>
					<SelectTrigger className="w-40">
						<SelectValue />
					</SelectTrigger>
					<SelectContent>
						<SelectItem value="all">All topics</SelectItem>
						{(topicsQuery.data ?? []).map((topic) => (
							<SelectItem key={topic} value={topic}>
								{topic}
							</SelectItem>
						))}
					</SelectContent>
				</Select>
				<Select
					value={statusFilter || "all"}
					onValueChange={(value) => {
						setStatusFilter(value === "all" ? "" : (value as PublishStatus));
						setPage(1);
					}}
				>
					<SelectTrigger className="w-40">
						<SelectValue />
					</SelectTrigger>
					<SelectContent>
						<SelectItem value="all">All statuses</SelectItem>
						<SelectItem value="draft">{m["admin.status.draft"]()}</SelectItem>
						<SelectItem value="published">
							{m["admin.status.published"]()}
						</SelectItem>
					</SelectContent>
				</Select>
				<Button type="button" onClick={openCreate} className="ml-auto">
					<Plus data-icon="inline-start" />
					{m["admin.actions.create"]()}
				</Button>
			</div>
			<DataTable
				columns={columns}
				rows={query.data?.items ?? []}
				rowKey={(row) => row.id}
				isLoading={query.isPending}
				isError={query.isError}
				isRetrying={query.isFetching}
				onRetry={() => void query.refetch()}
				pagination={query.data?.pagination}
				onPageChange={setPage}
			/>
			<ResourceFormDialog
				open={dialogOpen}
				onOpenChange={setDialogOpen}
				title={
					editing ? m["admin.actions.edit"]() : m["admin.actions.create"]()
				}
				onSubmit={submit}
				pending={
					createMutation.isPending || updateMutation.isPending || uploadingMedia
				}
			>
				<Field data-invalid={Boolean(error)}>
					<FieldLabel htmlFor="story-title">Title</FieldLabel>
					<Input
						id="story-title"
						value={form.title}
						onChange={(event) =>
							setForm((current) => ({ ...current, title: event.target.value }))
						}
					/>
				</Field>
				<div className="grid gap-3 sm:grid-cols-2">
					<Field data-invalid={Boolean(error)}>
						<FieldLabel htmlFor="story-slug">Slug</FieldLabel>
						<Input
							id="story-slug"
							value={form.slug}
							onChange={(event) =>
								setForm((current) => ({ ...current, slug: event.target.value }))
							}
						/>
					</Field>
					<Field>
						<FieldLabel htmlFor="story-title-vi">Title (Vietnamese)</FieldLabel>
						<Input
							id="story-title-vi"
							value={form.titleVietnamese}
							onChange={(event) =>
								setForm((current) => ({
									...current,
									titleVietnamese: event.target.value,
								}))
							}
						/>
					</Field>
				</div>
				<div className="grid gap-3 sm:grid-cols-3">
					<Field>
						<FieldLabel>CEFR</FieldLabel>
						<Select
							value={form.cefrLevel || "none"}
							onValueChange={(value) =>
								setForm((current) => ({
									...current,
									cefrLevel: value === "none" ? "" : (value as CEFR),
								}))
							}
						>
							<SelectTrigger className="w-full">
								<SelectValue />
							</SelectTrigger>
							<SelectContent>
								<SelectItem value="none">—</SelectItem>
								{CEFR_OPTIONS.map((option) => (
									<SelectItem key={option} value={option}>
										{option}
									</SelectItem>
								))}
							</SelectContent>
						</Select>
					</Field>
					<Field>
						<FieldLabel htmlFor="story-topic">Topic</FieldLabel>
						<Input
							id="story-topic"
							value={form.topic}
							onChange={(event) =>
								setForm((current) => ({
									...current,
									topic: event.target.value,
								}))
							}
						/>
					</Field>
					<Field>
						<FieldLabel htmlFor="story-duration">Duration (s)</FieldLabel>
						<Input
							id="story-duration"
							type="number"
							value={form.duration}
							onChange={(event) =>
								setForm((current) => ({
									...current,
									duration: event.target.value,
								}))
							}
						/>
					</Field>
				</div>
				<div className="grid gap-3 sm:grid-cols-2">
					<Field>
						<FieldLabel htmlFor="story-thumbnail">Thumbnail URL</FieldLabel>
						{form.thumbnailFile ? (
							<div className="flex items-center gap-2 text-sm text-muted-foreground">
								<span className="truncate">
									{form.thumbnailFile.name} (will upload on save)
								</span>
								<Button
									type="button"
									variant="ghost"
									size="icon-sm"
									aria-label="Clear picked file"
									onClick={() =>
										setForm((current) => ({ ...current, thumbnailFile: null }))
									}
								>
									✕
								</Button>
							</div>
						) : (
							<div className="flex gap-2">
								<Input
									id="story-thumbnail"
									value={form.thumbnailUrl}
									onChange={(event) =>
										setForm((current) => ({
											...current,
											thumbnailUrl: event.target.value,
										}))
									}
								/>
								<FilePicker
									accept="image/*"
									onPicked={(file) =>
										setForm((current) => ({ ...current, thumbnailFile: file }))
									}
								/>
							</div>
						)}
					</Field>
					<Field data-invalid={Boolean(error)}>
						<FieldLabel htmlFor="story-audio">Audio URL</FieldLabel>
						{form.audioFile ? (
							<div className="flex items-center gap-2 text-sm text-muted-foreground">
								<span className="truncate">
									{form.audioFile.name} (will upload on save)
								</span>
								<Button
									type="button"
									variant="ghost"
									size="icon-sm"
									aria-label="Clear picked file"
									onClick={() =>
										setForm((current) => ({ ...current, audioFile: null }))
									}
								>
									✕
								</Button>
							</div>
						) : (
							<div className="flex gap-2">
								<Input
									id="story-audio"
									value={form.audioUrl}
									onChange={(event) =>
										setForm((current) => ({
											...current,
											audioUrl: event.target.value,
										}))
									}
								/>
								<FilePicker
									accept="audio/*"
									onPicked={(file) =>
										setForm((current) => ({ ...current, audioFile: file }))
									}
								/>
							</div>
						)}
					</Field>
				</div>
				<Field>
					<FieldLabel htmlFor="story-sentences">
						Sentences (JSON array)
						{loadingSentences ? " — loading…" : ""}
					</FieldLabel>
					<Textarea
						id="story-sentences"
						rows={10}
						className="font-mono text-xs"
						placeholder={
							'[\n  {\n    "sequence": 1,\n    "englishText": "...",\n    "vietnameseText": "...",\n    "startTimestamp": 0,\n    "endTimestamp": 3\n  }\n]'
						}
						value={form.sentencesJson}
						disabled={loadingSentences}
						onChange={(event) =>
							setForm((current) => ({
								...current,
								sentencesJson: event.target.value,
							}))
						}
					/>
				</Field>
				{editing ? (
					<Field>
						<FieldLabel>{m["admin.table.status"]()}</FieldLabel>
						<Select
							value={form.status}
							onValueChange={(value) =>
								setForm((current) => ({
									...current,
									status: value as "draft" | "published",
								}))
							}
						>
							<SelectTrigger className="w-full">
								<SelectValue />
							</SelectTrigger>
							<SelectContent>
								<SelectItem value="draft">
									{m["admin.status.draft"]()}
								</SelectItem>
								<SelectItem value="published">
									{m["admin.status.published"]()}
								</SelectItem>
							</SelectContent>
						</Select>
					</Field>
				) : null}
				{error ? <FieldError>{error}</FieldError> : null}
			</ResourceFormDialog>
			<ConfirmDeleteDialog
				open={Boolean(deleteTarget)}
				onOpenChange={(open) => !open && closeDeleteTarget()}
				onConfirm={confirmDelete}
				pending={deleteMutation.isPending}
				usage={deleteUsage}
			/>
		</div>
	);
}
