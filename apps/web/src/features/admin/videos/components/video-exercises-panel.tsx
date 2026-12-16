import type {
	CEFR,
	PublishStatus,
	VideoExerciseResponse,
} from "@engflex/contracts";
import { DefaultPageSize } from "@engflex/contracts";
import { Eye, EyeOff, FileText, Pencil, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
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
	useAdminVideoExercises,
	useAllVideoCategoryOptions,
	useCreateVideoExercise,
	useDeleteVideoExercise,
	useUpdateVideoExercise,
} from "#/features/admin/videos/queries";
import { getVideo } from "#/features/videos/service";
import { apiErrorMessage } from "#/lib/api";
import { m } from "#/paraglide/messages";
import { VideoTranscriptsDialog } from "./video-transcripts-dialog";

const CEFR_OPTIONS: CEFR[] = ["A1", "A2", "B1", "B2", "C1", "C2"];

interface ExerciseFormState {
	slug: string;
	categoryId: string;
	title: string;
	description: string;
	videoUrl: string;
	thumbnailUrl: string;
	cefrLevel: CEFR | "";
	duration: string;
	status: "draft" | "published";
}

const EMPTY_FORM: ExerciseFormState = {
	slug: "",
	categoryId: "",
	title: "",
	description: "",
	videoUrl: "",
	thumbnailUrl: "",
	cefrLevel: "",
	duration: "",
	status: "draft",
};

export function VideoExercisesPanel() {
	const [transcriptVideoId, setTranscriptVideoId] = useState<string | null>(
		null,
	);
	const [page, setPage] = useState(1);
	const [search, setSearch] = useState("");
	const [categoryFilter, setCategoryFilter] = useState("");
	const [cefrFilter, setCefrFilter] = useState<CEFR | "">("");
	const [statusFilter, setStatusFilter] = useState<PublishStatus | "">("");
	const pageSize = DefaultPageSize;
	const query = useAdminVideoExercises(page, pageSize, {
		search,
		categoryId: categoryFilter,
		cefrLevel: cefrFilter,
		publishStatus: statusFilter || undefined,
	});
	const categoriesQuery = useAllVideoCategoryOptions();
	const createMutation = useCreateVideoExercise();
	const updateMutation = useUpdateVideoExercise();
	const deleteMutation = useDeleteVideoExercise();

	const [dialogOpen, setDialogOpen] = useState(false);
	const [editing, setEditing] = useState<VideoExerciseResponse | null>(null);
	const [form, setForm] = useState<ExerciseFormState>(EMPTY_FORM);
	const [error, setError] = useState<string | null>(null);
	const {
		target: deleteTarget,
		usage: deleteUsage,
		open: openDeleteTarget,
		close: closeDeleteTarget,
	} = useDeleteWithUsage<VideoExerciseResponse>((id) =>
		getVideo(id).then((d) => d.usage),
	);

	const categories = categoriesQuery.data ?? [];

	function openCreate() {
		setEditing(null);
		setForm(EMPTY_FORM);
		setError(null);
		setDialogOpen(true);
	}

	function openEdit(exercise: VideoExerciseResponse) {
		setEditing(exercise);
		setForm({
			slug: exercise.slug,
			categoryId: exercise.categoryId ?? "",
			title: exercise.title,
			description: exercise.description,
			videoUrl: exercise.videoUrl,
			thumbnailUrl: exercise.thumbnailUrl,
			cefrLevel: exercise.cefrLevel ?? "",
			duration: String(exercise.duration),
			status: exercise.status === "published" ? "published" : "draft",
		});
		setError(null);
		setDialogOpen(true);
	}

	function submit() {
		if (!form.title.trim() || !form.videoUrl.trim()) {
			setError(m["admin.toast.error"]());
			return;
		}
		const base = {
			slug: form.slug.trim(),
			categoryId: form.categoryId || undefined,
			title: form.title.trim(),
			description: form.description,
			videoUrl: form.videoUrl.trim(),
			thumbnailUrl: form.thumbnailUrl,
			cefrLevel: form.cefrLevel || undefined,
			duration: Number(form.duration) || 0,
		};
		if (editing) {
			updateMutation.mutate(
				{ id: editing.id, payload: { ...base, status: form.status } },
				{
					onSuccess: () => {
						toast.success(m["admin.toast.updated"]());
						setDialogOpen(false);
					},
					onError: () => toast.error(m["admin.toast.error"]()),
				},
			);
		} else {
			createMutation.mutate(base, {
				onSuccess: () => {
					toast.success(m["admin.toast.created"]());
					setDialogOpen(false);
				},
				onError: () => toast.error(m["admin.toast.error"]()),
			});
		}
	}

	function togglePublish(exercise: VideoExerciseResponse) {
		const nextStatus = exercise.status === "published" ? "draft" : "published";
		updateMutation.mutate(
			{
				id: exercise.id,
				payload: {
					slug: exercise.slug,
					categoryId: exercise.categoryId,
					title: exercise.title,
					description: exercise.description,
					videoUrl: exercise.videoUrl,
					thumbnailUrl: exercise.thumbnailUrl,
					cefrLevel: exercise.cefrLevel,
					duration: exercise.duration,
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
				onError: () => toast.error(m["admin.toast.error"]()),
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
			// A 409 here means the video still has attempts (B6) — worth
			// showing verbatim rather than a generic "something went wrong".
			onError: (err) =>
				toast.error(apiErrorMessage(err, m["admin.toast.error"]())),
		});
	}

	const columns: DataTableColumn<VideoExerciseResponse>[] = [
		{ id: "title", header: "Title", cell: (row) => row.title },
		{
			id: "category",
			header: "Category",
			className: "w-40",
			cell: (row) => row.category?.name ?? "—",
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
			className: "w-44",
			cell: (row) => (
				<div className="flex items-center gap-1">
					<Tooltip>
						<TooltipTrigger asChild>
							<Button
								type="button"
								variant="outline"
								size="icon-sm"
								aria-label={m["admin.videos.transcripts.title"]()}
								onClick={() => setTranscriptVideoId(row.id)}
							>
								<FileText />
							</Button>
						</TooltipTrigger>
						<TooltipContent>
							{m["admin.videos.transcripts.title"]()}
						</TooltipContent>
					</Tooltip>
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

	const transcriptVideo = query.data?.items.find(
		(row) => row.id === transcriptVideoId,
	);
	return (
		<div className="flex flex-col gap-4">
			{transcriptVideo && (
				<VideoTranscriptsDialog
					key={transcriptVideoId}
					video={transcriptVideo}
					onOpenChange={(open) => {
						if (!open) setTranscriptVideoId(null);
					}}
				/>
			)}
			{categoriesQuery.isError ? (
				<div
					role="alert"
					className="flex items-center gap-2 text-xs text-destructive"
				>
					<span>{m["admin.table.error"]()}</span>
					<Button
						type="button"
						size="sm"
						variant="ghost"
						onClick={() => void categoriesQuery.refetch()}
					>
						{m["admin.table.retry"]()}
					</Button>
				</div>
			) : null}
			<div className="flex flex-wrap items-center gap-3">
				<Input
					placeholder="Search by title or description"
					value={search}
					onChange={(event) => {
						setSearch(event.target.value);
						setPage(1);
					}}
					className="max-w-sm"
				/>
				<Select
					value={categoryFilter || "all"}
					onValueChange={(value) => {
						setCategoryFilter(value === "all" ? "" : value);
						setPage(1);
					}}
				>
					<SelectTrigger className="w-44">
						<SelectValue />
					</SelectTrigger>
					<SelectContent>
						<SelectItem value="all">All categories</SelectItem>
						{categories.map((category) => (
							<SelectItem key={category.id} value={category.id}>
								{category.name}
							</SelectItem>
						))}
					</SelectContent>
				</Select>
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
				pending={createMutation.isPending || updateMutation.isPending}
			>
				<Field data-invalid={Boolean(error)}>
					<FieldLabel htmlFor="exercise-title">Title</FieldLabel>
					<Input
						id="exercise-title"
						value={form.title}
						onChange={(event) =>
							setForm((current) => ({ ...current, title: event.target.value }))
						}
					/>
				</Field>
				<Field>
					<FieldLabel htmlFor="exercise-slug">Slug</FieldLabel>
					<Input
						id="exercise-slug"
						value={form.slug}
						placeholder="kebab-case; derived from the title when empty"
						onChange={(event) =>
							setForm((current) => ({ ...current, slug: event.target.value }))
						}
					/>
				</Field>
				<div className="grid gap-3 sm:grid-cols-2">
					<Field>
						<FieldLabel>Category</FieldLabel>
						{categoriesQuery.isError ? (
							<div
								role="alert"
								className="flex items-center gap-2 text-xs text-destructive"
							>
								<span>{m["admin.table.error"]()}</span>
								<Button
									type="button"
									size="sm"
									variant="ghost"
									onClick={() => void categoriesQuery.refetch()}
								>
									{m["admin.table.retry"]()}
								</Button>
							</div>
						) : null}
						<Select
							value={form.categoryId || "none"}
							onValueChange={(value) =>
								setForm((current) => ({
									...current,
									categoryId: value === "none" ? "" : value,
								}))
							}
						>
							<SelectTrigger className="w-full">
								<SelectValue />
							</SelectTrigger>
							<SelectContent>
								<SelectItem value="none">—</SelectItem>
								{categories.map((category) => (
									<SelectItem key={category.id} value={category.id}>
										{category.name}
									</SelectItem>
								))}
							</SelectContent>
						</Select>
					</Field>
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
				</div>
				<Field data-invalid={Boolean(error)}>
					<FieldLabel htmlFor="exercise-video-url">Video URL</FieldLabel>
					<Input
						id="exercise-video-url"
						value={form.videoUrl}
						onChange={(event) =>
							setForm((current) => ({
								...current,
								videoUrl: event.target.value,
							}))
						}
					/>
				</Field>
				<div className="grid gap-3 sm:grid-cols-2">
					<Field>
						<FieldLabel htmlFor="exercise-thumbnail">Thumbnail URL</FieldLabel>
						<Input
							id="exercise-thumbnail"
							value={form.thumbnailUrl}
							onChange={(event) =>
								setForm((current) => ({
									...current,
									thumbnailUrl: event.target.value,
								}))
							}
						/>
					</Field>
					<Field>
						<FieldLabel htmlFor="exercise-duration">Duration (s)</FieldLabel>
						<Input
							id="exercise-duration"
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
				<Field>
					<FieldLabel htmlFor="exercise-description">Description</FieldLabel>
					<Textarea
						id="exercise-description"
						rows={2}
						value={form.description}
						onChange={(event) =>
							setForm((current) => ({
								...current,
								description: event.target.value,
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
