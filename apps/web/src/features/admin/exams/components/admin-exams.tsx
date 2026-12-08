import { useAuth } from "@clerk/tanstack-react-start";
import type {
	CreateExamCategory,
	ExamAuthoringTest,
	ExamReviewContent,
	ExamTestMetadata,
	PublishStatus,
} from "@engflex/contracts";
import { DefaultPageSize, PUBLISH_STATUS_VALUES } from "@engflex/contracts";
import { useQuery } from "@tanstack/react-query";
import { BookOpen, Eye, EyeOff, Loader2, Pencil, Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { CardShell } from "#/components/common/card-shell";
import { Pager } from "#/components/common/pager";
import { SubmitButton } from "#/components/common/submit-button";
import { Button } from "#/components/ui/button";
import { FieldError } from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "#/components/ui/select";
import {
	Tooltip,
	TooltipContent,
	TooltipTrigger,
} from "#/components/ui/tooltip";
import { ConfirmDeleteDialog } from "#/features/admin/components/confirm-delete-dialog";
import { DataTable } from "#/features/admin/components/data-table";
import { ResourceFormDialog } from "#/features/admin/components/resource-form-dialog";
import { StatusBadge } from "#/features/admin/components/status-badge";
import {
	useAuthoringTest,
	useCreateExamCategory,
	useCreateExamTest,
	useDeleteExamTest,
	usePublishExamTest,
	useUnpublishExamTest,
	useUpdateExamTest,
} from "#/features/admin/exams/queries";
import {
	examCategoriesQueryOptions,
	examTestsQueryOptions,
} from "#/features/exams/queries";
import { ApiError } from "#/lib/api";
import { m } from "#/paraglide/messages";
import { type ExamDraft, newExamDraft } from "../store";
import { AuthorField, ExamEditor } from "./exam-editor";

// A learner's review payload is the same shape the authoring editor
// mutates, so an `unknown` content hop from the server need not infect
// every signature below.
function draftFromAuthoring(row: ExamAuthoringTest): ExamDraft {
	return {
		id: row.id,
		slug: row.slug,
		content: row.content as ExamReviewContent,
	};
}

interface CategoryForm {
	slug: string;
	title: string;
}

export function AdminExams({
	categoryId,
	page,
	onNavigate,
}: {
	categoryId?: string;
	page: number;
	onNavigate: (categoryId: string, page: number) => void;
}) {
	const { isLoaded } = useAuth();
	const retry = (count: number, error: unknown) =>
		!(error instanceof ApiError && [401, 403, 404].includes(error.status)) &&
		count < 3;
	const catalog = useQuery({
		...examCategoriesQueryOptions({ type: "toeic" }),
		enabled: isLoaded,
		retry,
	});
	const [search, setSearch] = useState("");
	const [publishStatus, setPublishStatus] = useState<PublishStatus | "">("");
	const tests = useQuery({
		...examTestsQueryOptions(categoryId ?? "", {
			page,
			pageSize: DefaultPageSize,
			search,
			publishStatus: publishStatus || undefined,
		}),
		enabled: isLoaded && !!categoryId,
		retry,
	});

	const [categoryForm, setCategoryForm] = useState<CategoryForm | null>(null);
	const [categoryError, setCategoryError] = useState(false);
	const createCategory = useCreateExamCategory();

	// Three states around the editor: closed (null), opening (loading the
	// full document from the server), and open (editing a draft). Keeping
	// them separate means a save-in-flight does not force a reopen into a
	// stale snapshot.
	const [editingId, setEditingId] = useState<string | null>(null);
	const [draft, setDraft] = useState<ExamDraft | null>(null);
	const loadingTest = useAuthoringTest(editingId);
	// When the fetch settles, promote it into a buffer the editor owns —
	// but only once per edit, so a refetch mid-type does not blow the
	// buffer away.
	if (loadingTest.data && editingId && (!draft || draft.id !== editingId)) {
		setDraft(draftFromAuthoring(loadingTest.data));
	}

	const createTest = useCreateExamTest();
	const updateTest = useUpdateExamTest();
	const publishTest = usePublishExamTest();
	const unpublishTest = useUnpublishExamTest();
	const deleteTest = useDeleteExamTest();
	const [deleting, setDeleting] = useState<ExamTestMetadata | null>(null);

	function openCreate() {
		if (!categoryId) return;
		setEditingId(null);
		setDraft(newExamDraft());
	}
	function openEdit(row: ExamTestMetadata) {
		setDraft(null);
		setEditingId(row.id);
	}
	function closeEditor() {
		setEditingId(null);
		setDraft(null);
	}

	function handleSave(saved: ExamDraft) {
		if (editingId) {
			updateTest.mutate(
				{
					id: editingId,
					slug: saved.slug,
					title: saved.content.title,
					content: saved.content as unknown,
					skill: undefined,
					subType: undefined,
				},
				{
					onSuccess: () => {
						toast.success(m["admin.toast.updated"]());
						closeEditor();
					},
					onError: (error) =>
						toast.error(
							error instanceof ApiError
								? error.message
								: m["admin.toast.error"](),
						),
				},
			);
			return;
		}
		if (!categoryId) return;
		createTest.mutate(
			{
				categoryId,
				slug: saved.slug,
				title: saved.content.title,
				content: saved.content as unknown,
				skill: undefined,
				subType: undefined,
			},
			{
				onSuccess: () => {
					toast.success(m["admin.toast.created"]());
					closeEditor();
				},
				onError: (error) =>
					toast.error(
						error instanceof ApiError
							? error.message
							: m["admin.toast.error"](),
					),
			},
		);
	}

	function handlePublishToggle(row: ExamTestMetadata) {
		const mutation = row.status === "published" ? unpublishTest : publishTest;
		mutation.mutate(row.id, {
			onSuccess: () => toast.success(m["admin.toast.updated"]()),
			// 422 from publish carries the validator's message verbatim, which
			// is the one thing an admin needs to see when a draft refuses to
			// go live.
			onError: (error) =>
				toast.error(
					error instanceof ApiError ? error.message : m["admin.toast.error"](),
				),
		});
	}

	function handleDelete() {
		if (!deleting) return;
		const id = deleting.id;
		deleteTest.mutate(id, {
			onSuccess: () => {
				toast.success(m["admin.toast.deleted"]());
				setDeleting(null);
			},
			onError: (error) => {
				toast.error(
					error instanceof ApiError ? error.message : m["admin.toast.error"](),
				);
				setDeleting(null);
			},
		});
	}

	const mutationBusy =
		createTest.isPending ||
		updateTest.isPending ||
		publishTest.isPending ||
		unpublishTest.isPending ||
		deleteTest.isPending;

	return (
		<div className="container-content flex flex-col gap-5 py-8">
			<div className="flex flex-col items-start gap-3 sm:flex-row sm:items-start sm:justify-between sm:gap-4">
				<h1 className="text-2xl font-bold">{m["admin.exams.page.title"]()}</h1>
				<Button
					className="w-full sm:w-auto"
					onClick={() => {
						setCategoryForm({ slug: "", title: "" });
						setCategoryError(false);
					}}
				>
					{m["admin.actions.create"]()} — {m["admin.exams.page.categories"]()}
				</Button>
			</div>

			<CardShell
				pending={catalog.isPending}
				className="flex flex-wrap gap-2 p-4"
			>
				{catalog.isError ? (
					<div role="alert" className="flex items-center gap-2">
						{m["admin.toast.error"]()}
						<SubmitButton
							pending={catalog.isFetching}
							onClick={() => void catalog.refetch()}
						>
							{m["admin.overview.metrics.retry"]()}
						</SubmitButton>
					</div>
				) : catalog.data?.length === 0 ? (
					<p>{m["admin.table.empty"]()}</p>
				) : (
					catalog.data?.map((row) => (
						<Button
							key={row.id}
							variant={categoryId === row.id ? "default" : "outline"}
							onClick={() => onNavigate(row.id, 1)}
						>
							{row.title} ({row.testsCount})
						</Button>
					))
				)}
			</CardShell>

			{!categoryId ? (
				<p>{m["admin.exams.page.select"]()}</p>
			) : tests.isError ? (
				<CardShell className="p-4">
					<p role="alert">{m["admin.toast.error"]()}</p>
					<SubmitButton
						pending={tests.isFetching}
						onClick={() => void tests.refetch()}
					>
						{m["admin.overview.metrics.retry"]()}
					</SubmitButton>
				</CardShell>
			) : (
				<>
					<div className="flex items-center justify-between">
						<h2 className="text-lg font-bold">
							{m["admin.exams.page.tests"]()}
						</h2>
						<Button onClick={openCreate} disabled={mutationBusy}>
							{m["admin.actions.create"]()}
						</Button>
					</div>
					<div className="flex flex-wrap items-center gap-3">
						<Input
							placeholder="Search by title"
							value={search}
							onChange={(event) => {
								setSearch(event.target.value);
								if (categoryId) onNavigate(categoryId, 1);
							}}
							className="max-w-sm"
						/>
						<Select
							value={publishStatus || "all"}
							onValueChange={(value) => {
								setPublishStatus(
									value === "all" ? "" : (value as PublishStatus),
								);
								if (categoryId) onNavigate(categoryId, 1);
							}}
						>
							<SelectTrigger className="w-40">
								<SelectValue />
							</SelectTrigger>
							<SelectContent>
								<SelectItem value="all">All statuses</SelectItem>
								{PUBLISH_STATUS_VALUES.map((value) => (
									<SelectItem key={value} value={value}>
										{value === "draft"
											? m["admin.status.draft"]()
											: m["admin.status.published"]()}
									</SelectItem>
								))}
							</SelectContent>
						</Select>
					</div>
					<DataTable
						rows={tests.data?.items ?? []}
						rowKey={(row) => row.id}
						isLoading={tests.isPending}
						isError={tests.isError}
						isRetrying={tests.isFetching}
						onRetry={() => void tests.refetch()}
						columns={[
							{
								id: "title",
								header: m["admin.exams.fields.title"](),
								cell: (row) => row.title,
							},
							{
								id: "status",
								header: m["admin.table.status"](),
								className: "w-24",
								cell: (row) => <StatusBadge status={row.status} />,
							},
							{
								id: "parts",
								header: m["admin.exams.editor.parts"](),
								className: "w-24",
								cell: (row) => row.content?.parts.length ?? 0,
							},
							{
								id: "actions",
								header: m["admin.table.actions"](),
								className: "w-40",
								cell: (row) => (
									<div className="flex gap-1">
										<Tooltip>
											<TooltipTrigger asChild>
												<Button
													variant="outline"
													size="icon-sm"
													aria-label={m["admin.actions.edit"]()}
													onClick={() => openEdit(row)}
													disabled={mutationBusy}
												>
													<Pencil />
												</Button>
											</TooltipTrigger>
											<TooltipContent>
												{m["admin.actions.edit"]()}
											</TooltipContent>
										</Tooltip>
										<Tooltip>
											<TooltipTrigger asChild>
												<Button
													variant="outline"
													size="icon-sm"
													aria-label={
														row.status === "published"
															? m["admin.actions.unpublish"]()
															: m["admin.actions.publish"]()
													}
													onClick={() => handlePublishToggle(row)}
													disabled={mutationBusy}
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
													variant="ghost"
													size="icon-sm"
													aria-label={m["admin.actions.delete"]()}
													onClick={() => setDeleting(row)}
													disabled={mutationBusy}
												>
													<Trash2 />
												</Button>
											</TooltipTrigger>
											<TooltipContent>
												{m["admin.actions.delete"]()}
											</TooltipContent>
										</Tooltip>
									</div>
								),
							},
						]}
					/>
					{!!tests.data?.items.length && (
						<Pager
							page={page}
							totalPages={tests.data.pagination.totalPages}
							onPageChange={(next) => onNavigate(categoryId, next)}
						/>
					)}
					{tests.data?.items.length === 0 && (
						<p className="flex items-center gap-2 text-sm text-muted-foreground">
							<BookOpen className="size-4" />
							{m["admin.exams.page.noTests"]()}
						</p>
					)}
				</>
			)}

			{categoryForm && (
				<ResourceFormDialog
					open
					title={m["admin.exams.page.categories"]()}
					onOpenChange={(open) => {
						if (!open) setCategoryForm(null);
					}}
					pending={createCategory.isPending}
					onSubmit={() => {
						if (!categoryForm.title.trim() || !categoryForm.slug.trim()) {
							setCategoryError(true);
							return;
						}
						const payload: CreateExamCategory = {
							slug: categoryForm.slug.trim(),
							title: categoryForm.title.trim(),
							type: "toeic",
						};
						// useCreateExamCategory already invalidates both the admin
						// and learner-facing exam caches, so there is nothing to
						// chase down by hand.
						createCategory.mutate(payload, {
							onSuccess: () => {
								toast.success(m["admin.toast.created"]());
								setCategoryForm(null);
							},
							onError: (error) => {
								// Shown inline rather than as a toast: the obvious cause
								// is a duplicate slug, and the form field is the right
								// place to point at.
								if (error instanceof ApiError && error.status === 409) {
									setCategoryError(true);
									return;
								}
								toast.error(
									error instanceof ApiError
										? error.message
										: m["admin.toast.error"](),
								);
							},
						});
					}}
				>
					<AuthorField
						label={m["admin.exams.fields.title"]()}
						value={categoryForm.title}
						onChange={(title) => setCategoryForm({ ...categoryForm, title })}
					/>
					<AuthorField
						label={m["admin.exams.fields.slug"]()}
						value={categoryForm.slug}
						onChange={(slug) => setCategoryForm({ ...categoryForm, slug })}
					/>
					{categoryError && (
						<FieldError>{m["admin.exams.page.invalidCategory"]()}</FieldError>
					)}
				</ResourceFormDialog>
			)}

			{/* Editing an existing test needs the full document; a listing row
			    only carries metadata. Show a placeholder while that fetch is
			    in flight so the editor dialog never flashes a blank buffer. */}
			{editingId && loadingTest.isPending && !draft && (
				<ResourceFormDialog
					open
					title={m["admin.exams.editor.title"]()}
					onOpenChange={(open) => {
						if (!open) closeEditor();
					}}
					onSubmit={() => undefined}
				>
					<div className="flex items-center gap-2 py-6 text-sm text-muted-foreground">
						<Loader2 className="size-4 animate-spin" />
						{m["admin.exams.editor.loading"]()}
					</div>
				</ResourceFormDialog>
			)}

			{draft && (
				<ExamEditor
					key={draft.id}
					initial={draft}
					onSave={handleSave}
					onClose={closeEditor}
				/>
			)}

			<ConfirmDeleteDialog
				open={deleting !== null}
				onOpenChange={(open) => {
					if (!open) setDeleting(null);
				}}
				onConfirm={handleDelete}
			/>
		</div>
	);
}
