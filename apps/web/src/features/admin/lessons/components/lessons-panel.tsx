import type {
	ActivityType,
	CEFR,
	Lesson,
	PublishStatus,
} from "@engflex/contracts";
import { Eye, EyeOff, ListChecks, Pencil, Plus, Trash2 } from "lucide-react";
import { useMemo, useState } from "react";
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
import { ActivitiesDialog } from "#/features/admin/lessons/components/activities-dialog";
import { apiErrorMessage } from "#/lib/api";
import {
	useAdminLessonHub,
	useAdminLessonSections,
	useCreateLesson,
	useDeleteLesson,
	useUpdateLesson,
} from "#/features/admin/lessons/queries";
import { getLesson } from "#/features/admin/lessons/service";
import { m } from "#/paraglide/messages";

const CEFR_OPTIONS: CEFR[] = ["A1", "A2", "B1", "B2", "C1", "C2"];
const SKILL_OPTIONS: ActivityType[] = [
	"reading",
	"listening",
	"writing",
	"speaking",
];

interface LessonRow {
	lesson: Lesson;
	sectionTitle: string;
}

interface LessonFormState {
	slug: string;
	title: string;
	sectionId: string;
	cefrLevel: CEFR;
	description: string;
	estimatedDurationMin: string;
	coverImageUrl: string;
	skill: ActivityType | "";
	status: "draft" | "published";
}

const EMPTY_FORM: LessonFormState = {
	slug: "",
	title: "",
	sectionId: "",
	cefrLevel: "A1",
	description: "",
	estimatedDurationMin: "",
	coverImageUrl: "",
	skill: "",
	status: "draft",
};

export function LessonsPanel() {
	const [search, setSearch] = useState("");
	const [levelFilter, setLevelFilter] = useState<CEFR | "">("");
	const [skillFilter, setSkillFilter] = useState<ActivityType | "">("");
	const [statusFilter, setStatusFilter] = useState<PublishStatus | "">("");
	const hubQuery = useAdminLessonHub({
		search,
		level: levelFilter,
		skill: skillFilter,
		publishStatus: statusFilter || undefined,
	});
	const sectionsQuery = useAdminLessonSections();
	const createMutation = useCreateLesson();
	const updateMutation = useUpdateLesson();
	const deleteMutation = useDeleteLesson();

	const [dialogOpen, setDialogOpen] = useState(false);
	const [editing, setEditing] = useState<Lesson | null>(null);
	const [form, setForm] = useState<LessonFormState>(EMPTY_FORM);
	const [error, setError] = useState<string | null>(null);
	const {
		target: deleteTarget,
		usage: deleteUsage,
		open: openDeleteTarget,
		close: closeDeleteTarget,
	} = useDeleteWithUsage<Lesson>((id) => getLesson(id).then((d) => d.usage));
	const [activitiesLesson, setActivitiesLesson] = useState<Lesson | null>(null);

	const sections = sectionsQuery.data ?? [];

	const rows = useMemo<LessonRow[]>(() => {
		const sectionsHub = hubQuery.data ?? [];
		return sectionsHub.flatMap((section) =>
			section.units.map((lesson) => ({ lesson, sectionTitle: section.title })),
		);
	}, [hubQuery.data]);

	function openCreate() {
		setEditing(null);
		setForm(EMPTY_FORM);
		setError(null);
		setDialogOpen(true);
	}

	function openEdit(lesson: Lesson) {
		setEditing(lesson);
		setForm({
			slug: lesson.slug,
			title: lesson.title,
			sectionId: lesson.section?.id ?? "",
			cefrLevel: lesson.cefrLevel,
			description: lesson.description,
			estimatedDurationMin:
				lesson.details.estimatedDurationMin != null
					? String(lesson.details.estimatedDurationMin)
					: "",
			coverImageUrl: lesson.details.coverImageUrl,
			skill: lesson.details.skill ?? "",
			status: lesson.status === "published" ? "published" : "draft",
		});
		setError(null);
		setDialogOpen(true);
	}

	function submit() {
		if (!form.slug.trim() || !form.title.trim() || !form.sectionId) {
			setError(m["admin.toast.error"]());
			return;
		}
		const details = {
			estimatedDurationMin: form.estimatedDurationMin
				? Number(form.estimatedDurationMin)
				: undefined,
			coverImageUrl: form.coverImageUrl,
			skill: form.skill || undefined,
		};
		const base = {
			slug: form.slug.trim(),
			title: form.title.trim(),
			sectionId: form.sectionId,
			cefrLevel: form.cefrLevel,
			description: form.description,
		};
		if (editing) {
			updateMutation.mutate(
				{ id: editing.id, payload: { ...base, details, status: form.status } },
				{
					onSuccess: () => {
						toast.success(m["admin.toast.updated"]());
						setDialogOpen(false);
					},
					onError: () => toast.error(m["admin.toast.error"]()),
				},
			);
		} else {
			createMutation.mutate(
				{ ...base, details },
				{
					onSuccess: () => {
						toast.success(m["admin.toast.created"]());
						setDialogOpen(false);
					},
					onError: () => toast.error(m["admin.toast.error"]()),
				},
			);
		}
	}

	function togglePublish(lesson: Lesson) {
		const nextStatus = lesson.status === "published" ? "draft" : "published";
		updateMutation.mutate(
			{ id: lesson.id, payload: { status: nextStatus } },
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
			// A 409 here means the lesson still has attempts (B4) — worth
			// showing verbatim rather than a generic "something went wrong".
			onError: (err) =>
				toast.error(apiErrorMessage(err, m["admin.toast.error"]())),
		});
	}

	const columns: DataTableColumn<LessonRow>[] = [
		{ id: "title", header: "Title", cell: (row) => row.lesson.title },
		{
			id: "section",
			header: "Section",
			className: "w-40",
			cell: (row) => row.sectionTitle,
		},
		{
			id: "cefr",
			header: "CEFR",
			className: "w-20",
			cell: (row) => row.lesson.cefrLevel,
		},
		{
			id: "status",
			header: m["admin.table.status"](),
			className: "w-28",
			cell: (row) => (
				<StatusBadge
					status={row.lesson.status === "published" ? "published" : "draft"}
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
								aria-label="Activities"
								onClick={() => setActivitiesLesson(row.lesson)}
							>
								<ListChecks />
							</Button>
						</TooltipTrigger>
						<TooltipContent>Activities</TooltipContent>
					</Tooltip>
					<Tooltip>
						<TooltipTrigger asChild>
							<Button
								type="button"
								variant="outline"
								size="icon-sm"
								aria-label={m["admin.actions.edit"]()}
								onClick={() => openEdit(row.lesson)}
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
									row.lesson.status === "published"
										? m["admin.actions.unpublish"]()
										: m["admin.actions.publish"]()
								}
								onClick={() => togglePublish(row.lesson)}
							>
								{row.lesson.status === "published" ? <EyeOff /> : <Eye />}
							</Button>
						</TooltipTrigger>
						<TooltipContent>
							{row.lesson.status === "published"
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
								onClick={() => openDeleteTarget(row.lesson)}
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
					placeholder="Search by title or description"
					value={search}
					onChange={(event) => setSearch(event.target.value)}
					className="max-w-sm"
				/>
				<Select
					value={levelFilter || "all"}
					onValueChange={(value) =>
						setLevelFilter(value === "all" ? "" : (value as CEFR))
					}
				>
					<SelectTrigger className="w-32">
						<SelectValue />
					</SelectTrigger>
					<SelectContent>
						<SelectItem value="all">All levels</SelectItem>
						{CEFR_OPTIONS.map((option) => (
							<SelectItem key={option} value={option}>
								{option}
							</SelectItem>
						))}
					</SelectContent>
				</Select>
				<Select
					value={skillFilter || "all"}
					onValueChange={(value) =>
						setSkillFilter(value === "all" ? "" : (value as ActivityType))
					}
				>
					<SelectTrigger className="w-36">
						<SelectValue />
					</SelectTrigger>
					<SelectContent>
						<SelectItem value="all">All skills</SelectItem>
						{SKILL_OPTIONS.map((option) => (
							<SelectItem key={option} value={option}>
								{option}
							</SelectItem>
						))}
					</SelectContent>
				</Select>
				<Select
					value={statusFilter || "all"}
					onValueChange={(value) =>
						setStatusFilter(value === "all" ? "" : (value as PublishStatus))
					}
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
				rows={rows}
				rowKey={(row) => row.lesson.id}
				isLoading={hubQuery.isPending}
				isError={hubQuery.isError}
				isRetrying={hubQuery.isFetching}
				onRetry={() => void hubQuery.refetch()}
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
					<FieldLabel htmlFor="lesson-title">Title</FieldLabel>
					<Input
						id="lesson-title"
						value={form.title}
						onChange={(event) =>
							setForm((current) => ({ ...current, title: event.target.value }))
						}
					/>
				</Field>
				<div className="grid gap-3 sm:grid-cols-3">
					<Field data-invalid={Boolean(error)}>
						<FieldLabel htmlFor="lesson-slug">Slug</FieldLabel>
						<Input
							id="lesson-slug"
							value={form.slug}
							onChange={(event) =>
								setForm((current) => ({ ...current, slug: event.target.value }))
							}
						/>
					</Field>
					<Field data-invalid={Boolean(error)}>
						<FieldLabel>Section</FieldLabel>
						<Select
							value={form.sectionId || "none"}
							onValueChange={(value) =>
								setForm((current) => ({
									...current,
									sectionId: value === "none" ? "" : value,
								}))
							}
						>
							<SelectTrigger className="w-full">
								<SelectValue />
							</SelectTrigger>
							<SelectContent>
								<SelectItem value="none">—</SelectItem>
								{sections.map((section) => (
									<SelectItem key={section.id} value={section.id}>
										{section.title}
									</SelectItem>
								))}
							</SelectContent>
						</Select>
					</Field>
					<Field>
						<FieldLabel>CEFR</FieldLabel>
						<Select
							value={form.cefrLevel}
							onValueChange={(value) =>
								setForm((current) => ({ ...current, cefrLevel: value as CEFR }))
							}
						>
							<SelectTrigger className="w-full">
								<SelectValue />
							</SelectTrigger>
							<SelectContent>
								{CEFR_OPTIONS.map((option) => (
									<SelectItem key={option} value={option}>
										{option}
									</SelectItem>
								))}
							</SelectContent>
						</Select>
					</Field>
				</div>
				<div className="grid gap-3 sm:grid-cols-3">
					<Field>
						<FieldLabel>Primary skill</FieldLabel>
						<Select
							value={form.skill || "none"}
							onValueChange={(value) =>
								setForm((current) => ({
									...current,
									skill: value === "none" ? "" : (value as ActivityType),
								}))
							}
						>
							<SelectTrigger className="w-full">
								<SelectValue />
							</SelectTrigger>
							<SelectContent>
								<SelectItem value="none">—</SelectItem>
								{SKILL_OPTIONS.map((option) => (
									<SelectItem key={option} value={option}>
										{option}
									</SelectItem>
								))}
							</SelectContent>
						</Select>
					</Field>
					<Field>
						<FieldLabel htmlFor="lesson-duration">
							Est. duration (min)
						</FieldLabel>
						<Input
							id="lesson-duration"
							type="number"
							value={form.estimatedDurationMin}
							onChange={(event) =>
								setForm((current) => ({
									...current,
									estimatedDurationMin: event.target.value,
								}))
							}
						/>
					</Field>
					<Field>
						<FieldLabel htmlFor="lesson-cover">Cover image URL</FieldLabel>
						<Input
							id="lesson-cover"
							value={form.coverImageUrl}
							onChange={(event) =>
								setForm((current) => ({
									...current,
									coverImageUrl: event.target.value,
								}))
							}
						/>
					</Field>
				</div>
				<Field>
					<FieldLabel htmlFor="lesson-description">Description</FieldLabel>
					<Textarea
						id="lesson-description"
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
			<ActivitiesDialog
				lesson={activitiesLesson}
				onOpenChange={(open) => !open && setActivitiesLesson(null)}
			/>
		</div>
	);
}
