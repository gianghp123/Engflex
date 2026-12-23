import { useAuth } from "@clerk/tanstack-react-start";
import type {
	CreateExamCategory,
	ExamAuthoringTest,
	ExamCategory,
	ExamReviewContent,
	ExamSkill,
	ExamSubType,
	ExamTestMetadata,
	ExamType,
	PublishStatus,
	UpdateExamCategory,
} from "@engflex/contracts";
import {
	DefaultPageSize,
	EXAM_SKILL_VALUES,
	EXAM_SUB_TYPE_VALUES,
	PUBLISH_STATUS_VALUES,
} from "@engflex/contracts";
import { useQuery } from "@tanstack/react-query";
import {
	BookOpen,
	Eye,
	EyeOff,
	FolderUp,
	Loader2,
	Pencil,
	Plus,
	Trash2,
} from "lucide-react";
import { useId, useRef, useState } from "react";
import { toast } from "sonner";
import { CardShell } from "#/components/common/card-shell";
import { Pager } from "#/components/common/pager";
import { SubmitButton } from "#/components/common/submit-button";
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
import {
	adminExamCategoriesQueryOptions,
	adminExamTestsQueryOptions,
	useAuthoringTest,
	useCreateExamCategory,
	useDeleteExamCategory,
	useDeleteExamTest,
	useImportToeicLocal,
	usePublishExamTest,
	useUnpublishExamTest,
	useUpdateExamCategory,
	useUpdateExamTest,
} from "#/features/admin/exams/queries";
import { ApiError } from "#/lib/api";
import { m } from "#/paraglide/messages";
import {
	EXAM_SLUG_PATTERN,
	type ExamDraft,
	type IeltsExamDraft,
} from "../store";
import { AuthorField, ExamEditor } from "./exam-editor";
import {
	IELTS_SKILL_LABEL,
	IELTS_SUBTYPE_LABEL,
	IeltsExamEditor,
	type SavedIeltsExam,
} from "./ielts-exam-editor";

const IELTS_FILTER_SKILLS = EXAM_SKILL_VALUES.filter((s) => s !== "full");

function toeicDraftFromAuthoring(row: ExamAuthoringTest): ExamDraft {
	return {
		id: row.id,
		slug: row.slug,
		content: row.content as ExamReviewContent,
		validationError: row.validationError || undefined,
	};
}

function ieltsDraftFromAuthoring(row: ExamAuthoringTest): IeltsExamDraft {
	return {
		id: row.id,
		slug: row.slug,
		title: row.title,
		skill: row.skill ?? "reading",
		subType: row.subType ?? "academic",
		contentJson: JSON.stringify(row.content ?? {}, null, 2),
		validationError: row.validationError || undefined,
	};
}

interface CategoryFormState {
	mode: "create" | "edit";
	id?: string;
	slug: string;
	title: string;
	subType: ExamSubType | "";
	slugLocked: boolean;
}

export function AdminExams({
	examType,
	categoryId,
	page,
	onNavigate,
}: {
	examType: ExamType;
	categoryId?: string;
	page: number;
	onNavigate: (next: {
		type?: ExamType;
		categoryId?: string;
		page?: number;
	}) => void;
}) {
	const { isLoaded } = useAuth();
	const subTypeFieldId = useId();
	const retry = (count: number, error: unknown) =>
		!(error instanceof ApiError && [401, 403, 404].includes(error.status)) &&
		count < 3;

	const catalog = useQuery({
		...adminExamCategoriesQueryOptions({ type: examType }),
		enabled: isLoaded,
		retry,
	});
	const categories = catalog.data ?? [];
	const selectedCategory =
		categories.find((row) => row.id === categoryId) ?? categories[0];
	const activeCategoryId = selectedCategory?.id;

	const [search, setSearch] = useState("");
	const [publishStatus, setPublishStatus] = useState<PublishStatus | "">("");
	const [skillFilter, setSkillFilter] = useState<ExamSkill | "">("");
	const [subTypeFilter, setSubTypeFilter] = useState<ExamSubType | "">("");

	const tests = useQuery({
		...adminExamTestsQueryOptions(activeCategoryId ?? "", {
			page,
			pageSize: DefaultPageSize,
			search,
			publishStatus: publishStatus || undefined,
			skill: examType === "ielts" && skillFilter ? skillFilter : undefined,
			subType:
				examType === "ielts" && subTypeFilter ? subTypeFilter : undefined,
		}),
		enabled: isLoaded && Boolean(activeCategoryId),
		retry,
	});

	const [categoryForm, setCategoryForm] = useState<CategoryFormState | null>(
		null,
	);
	const [categoryError, setCategoryError] = useState<string | null>(null);
	const [deletingCategory, setDeletingCategory] = useState<ExamCategory | null>(
		null,
	);
	const createCategory = useCreateExamCategory();
	const updateCategory = useUpdateExamCategory();
	const deleteCategory = useDeleteExamCategory();

	const [importOpen, setImportOpen] = useState(false);
	// categoryChoice is either an existing category id (import into it) or
	// the sentinel "__new__" meaning the admin wants to create a new one;
	// the slug/title inputs are only used in that second case.
	const [importForm, setImportForm] = useState({
		categoryChoice: "__new__",
		categorySlug: "",
		categoryTitle: "",
		testSlug: "",
	});
	const [importContent, setImportContent] = useState<File | null>(null);
	const [importFiles, setImportFiles] = useState<File[]>([]);
	const [importError, setImportError] = useState<string | null>(null);
	const importFolderRef = useRef<HTMLInputElement>(null);
	const importTest = useImportToeicLocal();

	const [editingId, setEditingId] = useState<string | null>(null);
	const [toeicDraft, setToeicDraft] = useState<ExamDraft | null>(null);
	const [ieltsDraft, setIeltsDraft] = useState<IeltsExamDraft | null>(null);
	const loadingTest = useAuthoringTest(editingId);

	if (loadingTest.data && editingId) {
		if (examType === "toeic" && (!toeicDraft || toeicDraft.id !== editingId)) {
			setToeicDraft(toeicDraftFromAuthoring(loadingTest.data));
		} else if (
			examType === "ielts" &&
			(!ieltsDraft || ieltsDraft.id !== editingId)
		) {
			setIeltsDraft(ieltsDraftFromAuthoring(loadingTest.data));
		}
	}

	const updateTest = useUpdateExamTest();
	const publishTest = usePublishExamTest();
	const unpublishTest = useUnpublishExamTest();
	const deleteTest = useDeleteExamTest();
	const [deletingTest, setDeletingTest] = useState<ExamTestMetadata | null>(
		null,
	);

	function closeEditor() {
		setEditingId(null);
		setToeicDraft(null);
		setIeltsDraft(null);
	}

	function handleSwitchExamType(nextType: ExamType) {
		if (nextType === examType) return;
		closeEditor();
		setSearch("");
		setPublishStatus("");
		setSkillFilter("");
		setSubTypeFilter("");
		onNavigate({ type: nextType, categoryId: undefined, page: 1 });
	}

	function openEditTest(row: ExamTestMetadata) {
		setToeicDraft(null);
		setIeltsDraft(null);
		setEditingId(row.id);
	}

	function openCreateCategory() {
		setCategoryError(null);
		setCategoryForm({
			mode: "create",
			slug: "",
			title: "",
			subType: "",
			slugLocked: false,
		});
	}

	function openEditCategory(cat: ExamCategory) {
		setCategoryError(null);
		setCategoryForm({
			mode: "edit",
			id: cat.id,
			slug: cat.slug,
			title: cat.title,
			subType: cat.subType ?? "",
			slugLocked: cat.testsCount > 0,
		});
	}

	function handleCategorySubmit() {
		if (!categoryForm) return;
		const title = categoryForm.title.trim();
		const slug = categoryForm.slug.trim();
		if (!title || !EXAM_SLUG_PATTERN.test(slug)) {
			setCategoryError(m["admin.exams.page.invalidCategory"]());
			return;
		}
		setCategoryError(null);
		const subType =
			examType === "ielts" && categoryForm.subType
				? categoryForm.subType
				: undefined;

		if (categoryForm.mode === "edit" && categoryForm.id) {
			const payload: UpdateExamCategory = { slug, title, subType };
			updateCategory.mutate(
				{ id: categoryForm.id, ...payload },
				{
					onSuccess: () => {
						toast.success(m["admin.toast.updated"]());
						setCategoryForm(null);
					},
					onError: (error) => {
						if (error instanceof ApiError) {
							setCategoryError(error.message);
							return;
						}
						toast.error(m["admin.toast.error"]());
					},
				},
			);
			return;
		}

		const payload: CreateExamCategory = {
			slug,
			title,
			type: examType,
			subType,
		};
		createCategory.mutate(payload, {
			onSuccess: (created) => {
				toast.success(m["admin.toast.created"]());
				setCategoryForm(null);
				onNavigate({ type: examType, categoryId: created.id, page: 1 });
			},
			onError: (error) => {
				if (error instanceof ApiError && error.status === 409) {
					setCategoryError(m["admin.exams.page.invalidCategory"]());
					return;
				}
				toast.error(
					error instanceof ApiError ? error.message : m["admin.toast.error"](),
				);
			},
		});
	}

	function handleDeleteCategory() {
		if (!deletingCategory) return;
		const targetId = deletingCategory.id;
		deleteCategory.mutate(targetId, {
			onSuccess: () => {
				toast.success(m["admin.toast.deleted"]());
				setDeletingCategory(null);
				if (activeCategoryId === targetId) {
					onNavigate({ type: examType, categoryId: undefined, page: 1 });
				}
			},
			onError: (error) => {
				toast.error(
					error instanceof ApiError ? error.message : m["admin.toast.error"](),
				);
				setDeletingCategory(null);
			},
		});
	}

	function openImportDialog() {
		setImportError(null);
		// Default to importing into the current category if one is already
		// open in the main list — the common case ("I'm browsing TOEIC
		// Collection 1, add a new test to it"). Falls back to "create new"
		// if there's nothing selected yet.
		setImportForm({
			categoryChoice: activeCategoryId ?? "__new__",
			categorySlug: "",
			categoryTitle: "",
			testSlug: "",
		});
		setImportContent(null);
		setImportFiles([]);
		setImportOpen(true);
	}

	function handleFolderSelected(fileList: FileList | null) {
		const picked = Array.from(fileList ?? []);
		const content = picked.find((file) => file.name === "content.json");
		const rest = picked.filter((file) => file.name !== "content.json");
		setImportContent(content ?? null);
		setImportFiles(rest);
		setImportError(content ? null : m["admin.exams.import.missingContent"]());
	}

	function handleImportSubmit() {
		const testSlug = importForm.testSlug.trim();
		// For an existing category pick, pull slug+title from the loaded
		// category row so the backend gets exactly what's already in the
		// DB — the backend treats a matching slug as "import into this
		// category" rather than "create a new one".
		let categorySlug: string;
		let categoryTitle: string;
		if (importForm.categoryChoice === "__new__") {
			categorySlug = importForm.categorySlug.trim();
			categoryTitle = importForm.categoryTitle.trim();
		} else {
			const existing = categories.find(
				(c) => c.id === importForm.categoryChoice,
			);
			if (!existing) {
				setImportError(m["admin.exams.import.invalidForm"]());
				return;
			}
			categorySlug = existing.slug;
			categoryTitle = existing.title;
		}
		if (
			!EXAM_SLUG_PATTERN.test(categorySlug) ||
			!categoryTitle ||
			!EXAM_SLUG_PATTERN.test(testSlug) ||
			!importContent
		) {
			setImportError(m["admin.exams.import.invalidForm"]());
			return;
		}
		setImportError(null);
		importTest.mutate(
			{
				categorySlug,
				categoryTitle,
				testSlug,
				content: importContent,
				files: importFiles,
			},
			{
				onSuccess: () => {
					toast.success(m["admin.exams.import.success"]());
					setImportOpen(false);
				},
				onError: (error) => {
					if (error instanceof ApiError) {
						setImportError(error.message);
						return;
					}
					toast.error(m["admin.toast.error"]());
				},
			},
		);
	}

	function handleSaveToeic(saved: ExamDraft) {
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
					onSuccess: (res) => {
						toast.success(m["admin.toast.updated"]());
						if (res.validationError) {
							toast.warning(res.validationError);
						}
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
		// Creating a TOEIC test manually is no longer supported — TOEIC
		// imports go through the folder-import flow, which creates the test
		// server-side. The editor is now edit-only for TOEIC.
	}

	function handleSaveIelts(saved: SavedIeltsExam) {
		if (editingId) {
			updateTest.mutate(
				{
					id: editingId,
					slug: saved.slug,
					title: saved.title,
					skill: saved.skill,
					subType: saved.subType,
					content: saved.content as unknown,
				},
				{
					onSuccess: (res) => {
						toast.success(m["admin.toast.updated"]());
						if (res.validationError) {
							toast.warning(res.validationError);
						}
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
		// Creating an IELTS test manually was removed alongside TOEIC's
		// manual create (see handleSaveToeic). IELTS has no import-folder
		// flow yet; the editor is edit-only until one is added.
	}

	function handlePublishToggle(row: ExamTestMetadata) {
		const mutation = row.status === "published" ? unpublishTest : publishTest;
		mutation.mutate(row.id, {
			onSuccess: () => toast.success(m["admin.toast.updated"]()),
			onError: (error) =>
				toast.error(
					error instanceof ApiError ? error.message : m["admin.toast.error"](),
				),
		});
	}

	function handleDeleteTest() {
		if (!deletingTest) return;
		deleteTest.mutate(deletingTest.id, {
			onSuccess: () => {
				toast.success(m["admin.toast.deleted"]());
				setDeletingTest(null);
			},
			onError: (error) => {
				toast.error(
					error instanceof ApiError ? error.message : m["admin.toast.error"](),
				);
				setDeletingTest(null);
			},
		});
	}

	const mutationBusy =
		updateTest.isPending ||
		publishTest.isPending ||
		unpublishTest.isPending ||
		deleteTest.isPending;

	const actionsColumn: DataTableColumn<ExamTestMetadata> = {
		id: "actions",
		header: m["admin.table.actions"](),
		className: "w-36",
		cell: (row) => (
			<div className="flex gap-1">
				<Tooltip>
					<TooltipTrigger asChild>
						<Button
							variant="outline"
							size="icon-sm"
							aria-label={m["admin.actions.edit"]()}
							onClick={() => openEditTest(row)}
							disabled={mutationBusy}
						>
							<Pencil />
						</Button>
					</TooltipTrigger>
					<TooltipContent>{m["admin.actions.edit"]()}</TooltipContent>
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
							onClick={() => setDeletingTest(row)}
							disabled={mutationBusy}
						>
							<Trash2 />
						</Button>
					</TooltipTrigger>
					<TooltipContent>{m["admin.actions.delete"]()}</TooltipContent>
				</Tooltip>
			</div>
		),
	};

	const columns: DataTableColumn<ExamTestMetadata>[] =
		examType === "ielts"
			? [
					{
						id: "title",
						header: m["admin.exams.fields.title"](),
						cell: (row) => (
							<div className="flex flex-col">
								<span className="font-medium">{row.title}</span>
								<span className="font-mono text-xs text-muted-foreground">
									{row.slug}
								</span>
							</div>
						),
					},
					{
						id: "skill",
						header: m["admin.exams.ielts.skillLabel"](),
						className: "w-28",
						cell: (row) => (row.skill ? IELTS_SKILL_LABEL[row.skill]() : "—"),
					},
					{
						id: "subType",
						header: m["admin.exams.ielts.subTypeLabel"](),
						className: "w-36",
						cell: (row) =>
							row.subType ? IELTS_SUBTYPE_LABEL[row.subType]() : "—",
					},
					{
						id: "sections",
						header: m["admin.exams.ielts.sectionsHeader"](),
						className: "w-36",
						cell: (row) => {
							const sections = row.ieltsContent?.sections ?? [];
							const questions = sections.reduce(
								(total, section) => total + section.questionCount,
								0,
							);
							return m["admin.exams.ielts.sectionsAndQuestions"]({
								sections: sections.length,
								questions,
							});
						},
					},
					{
						id: "status",
						header: m["admin.table.status"](),
						className: "w-28",
						cell: (row) => <StatusBadge status={row.status} />,
					},
					{
						id: "attempts",
						header: m["admin.exams.columns.attempts"](),
						className: "w-24",
						cell: (row) => row.attemptsCount,
					},
					actionsColumn,
				]
			: [
					{
						id: "title",
						header: m["admin.exams.fields.title"](),
						cell: (row) => (
							<div className="flex flex-col">
								<span className="font-medium">{row.title}</span>
								<span className="font-mono text-xs text-muted-foreground">
									{row.slug}
								</span>
							</div>
						),
					},
					{
						id: "status",
						header: m["admin.table.status"](),
						className: "w-28",
						cell: (row) => <StatusBadge status={row.status} />,
					},
					{
						id: "parts",
						header: m["admin.exams.editor.parts"](),
						className: "w-24",
						cell: (row) => row.content?.parts.length ?? 0,
					},
					{
						id: "attempts",
						header: m["admin.exams.columns.attempts"](),
						className: "w-24",
						cell: (row) => row.attemptsCount,
					},
					actionsColumn,
				];

	return (
		<div className="container-content flex flex-col gap-5 py-8">
			<div className="flex flex-col items-start gap-3 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
				<div className="flex flex-wrap items-center gap-4">
					<h1 className="text-[28px] leading-[36px] font-bold text-foreground">
						{m["admin.exams.page.title"]()}
					</h1>
					<Select
						value={examType}
						onValueChange={(value) => {
							if (value === "toeic" || value === "ielts") {
								handleSwitchExamType(value);
							}
						}}
					>
						<SelectTrigger
							className="w-32"
							aria-label={m["admin.exams.page.title"]()}
						>
							<SelectValue />
						</SelectTrigger>
						<SelectContent>
							<SelectItem value="toeic">
								{m["admin.exams.tabs.toeic"]()}
							</SelectItem>
							<SelectItem value="ielts">
								{m["admin.exams.tabs.ielts"]()}
							</SelectItem>
						</SelectContent>
					</Select>
				</div>
				<div className="flex w-full flex-col gap-2 sm:w-auto sm:flex-row">
					{examType === "toeic" ? (
						<Button
							className="w-full sm:w-auto"
							variant="outline"
							onClick={openImportDialog}
						>
							<FolderUp data-icon="inline-start" />
							{m["admin.exams.import.trigger"]()}
						</Button>
					) : null}
					<Button className="w-full sm:w-auto" onClick={openCreateCategory}>
						<Plus data-icon="inline-start" />
						{m["admin.actions.create"]()} — {m["admin.exams.page.categories"]()}
					</Button>
				</div>
			</div>

			<CardShell
				pending={catalog.isPending}
				className="flex flex-wrap items-center gap-3 p-4"
			>
				<span className="text-sm font-semibold text-muted-foreground">
					{m["admin.exams.page.categories"]()}
				</span>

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
				) : categories.length === 0 ? (
					<p className="text-sm text-muted-foreground">
						{m["admin.table.empty"]()}
					</p>
				) : (
					<div className="flex min-w-0 flex-1 flex-wrap items-center gap-2">
						<Select
							value={activeCategoryId ?? ""}
							onValueChange={(value) => {
								if (value) {
									onNavigate({ type: examType, categoryId: value, page: 1 });
								}
							}}
						>
							<SelectTrigger
								className="w-full sm:w-80"
								aria-label={m["admin.exams.page.categories"]()}
							>
								<SelectValue />
							</SelectTrigger>
							<SelectContent>
								{categories.map((row) => (
									<SelectItem key={row.id} value={row.id}>
										{row.title}
										{examType === "ielts" && row.subType
											? ` · ${IELTS_SUBTYPE_LABEL[row.subType]()}`
											: ""}{" "}
										({row.testsCount})
									</SelectItem>
								))}
							</SelectContent>
						</Select>
						{selectedCategory ? (
							<div className="ml-auto flex items-center gap-1.5">
								<Button
									type="button"
									variant="outline"
									size="sm"
									onClick={() => openEditCategory(selectedCategory)}
								>
									<Pencil data-icon="inline-start" />
									{m["admin.exams.categories.edit"]()}
								</Button>
								<Button
									type="button"
									variant="ghost"
									size="sm"
									onClick={() => setDeletingCategory(selectedCategory)}
								>
									<Trash2 data-icon="inline-start" />
									{m["admin.exams.categories.delete"]()}
								</Button>
							</div>
						) : null}
					</div>
				)}
			</CardShell>

			{!selectedCategory ? (
				<p className="text-sm text-muted-foreground">
					{m["admin.exams.page.select"]()}
				</p>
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
					<div className="flex flex-wrap items-center justify-between gap-2">
						<div className="flex items-center gap-2">
							<h2 className="text-lg font-bold">
								{m["admin.exams.page.tests"]()}
							</h2>
							<span className="font-mono text-xs text-muted-foreground">
								{selectedCategory.slug}
							</span>
						</div>
					</div>

					<div className="flex flex-wrap items-center gap-3">
						<Input
							placeholder={m["admin.exams.filters.search"]()}
							value={search}
							onChange={(event) => {
								setSearch(event.target.value);
								onNavigate({
									type: examType,
									categoryId: activeCategoryId,
									page: 1,
								});
							}}
							className="max-w-sm"
						/>
						<Select
							value={publishStatus || "all"}
							onValueChange={(value) => {
								setPublishStatus(
									value === "all" ? "" : (value as PublishStatus),
								);
								onNavigate({
									type: examType,
									categoryId: activeCategoryId,
									page: 1,
								});
							}}
						>
							<SelectTrigger className="w-40">
								<SelectValue />
							</SelectTrigger>
							<SelectContent>
								<SelectItem value="all">
									{m["admin.exams.filters.allStatuses"]()}
								</SelectItem>
								{PUBLISH_STATUS_VALUES.map((value) => (
									<SelectItem key={value} value={value}>
										{value === "draft"
											? m["admin.status.draft"]()
											: m["admin.status.published"]()}
									</SelectItem>
								))}
							</SelectContent>
						</Select>

						{examType === "ielts" ? (
							<>
								<Select
									value={skillFilter || "all"}
									onValueChange={(value) => {
										setSkillFilter(value === "all" ? "" : (value as ExamSkill));
										onNavigate({
											type: examType,
											categoryId: activeCategoryId,
											page: 1,
										});
									}}
								>
									<SelectTrigger className="w-40">
										<SelectValue />
									</SelectTrigger>
									<SelectContent>
										<SelectItem value="all">
											{m["admin.exams.filters.allSkills"]()}
										</SelectItem>
										{IELTS_FILTER_SKILLS.map((value) => (
											<SelectItem key={value} value={value}>
												{IELTS_SKILL_LABEL[value]()}
											</SelectItem>
										))}
									</SelectContent>
								</Select>
								<Select
									value={subTypeFilter || "all"}
									onValueChange={(value) => {
										setSubTypeFilter(
											value === "all" ? "" : (value as ExamSubType),
										);
										onNavigate({
											type: examType,
											categoryId: activeCategoryId,
											page: 1,
										});
									}}
								>
									<SelectTrigger className="w-44">
										<SelectValue />
									</SelectTrigger>
									<SelectContent>
										<SelectItem value="all">
											{m["admin.exams.filters.allSubTypes"]()}
										</SelectItem>
										{EXAM_SUB_TYPE_VALUES.map((value) => (
											<SelectItem key={value} value={value}>
												{IELTS_SUBTYPE_LABEL[value]()}
											</SelectItem>
										))}
									</SelectContent>
								</Select>
							</>
						) : null}
					</div>

					<DataTable
						rows={tests.data?.items ?? []}
						rowKey={(row) => row.id}
						isLoading={tests.isPending}
						isError={tests.isError}
						isRetrying={tests.isFetching}
						onRetry={() => void tests.refetch()}
						columns={columns}
					/>
					{!!tests.data?.items.length && (
						<Pager
							page={page}
							totalPages={tests.data.pagination.totalPages}
							onPageChange={(next) =>
								onNavigate({
									type: examType,
									categoryId: activeCategoryId,
									page: next,
								})
							}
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
					title={
						categoryForm.mode === "edit"
							? m["admin.exams.categories.editTitle"]()
							: m["admin.exams.categories.createTitle"]()
					}
					onOpenChange={(open) => {
						if (!open) setCategoryForm(null);
					}}
					pending={createCategory.isPending || updateCategory.isPending}
					onSubmit={handleCategorySubmit}
				>
					<AuthorField
						label={m["admin.exams.fields.title"]()}
						value={categoryForm.title}
						onChange={(title) => setCategoryForm({ ...categoryForm, title })}
					/>
					<AuthorField
						label={m["admin.exams.fields.slug"]()}
						value={categoryForm.slug}
						readOnly={categoryForm.slugLocked}
						onChange={(slug) => setCategoryForm({ ...categoryForm, slug })}
					/>
					{categoryForm.slugLocked ? (
						<p className="text-xs text-muted-foreground">
							{m["admin.exams.categories.slugLockedHint"]()}
						</p>
					) : null}
					{examType === "ielts" ? (
						<Field>
							<FieldLabel htmlFor={subTypeFieldId}>
								{m["admin.exams.ielts.subTypeLabel"]()}
							</FieldLabel>
							<Select
								value={categoryForm.subType || "none"}
								onValueChange={(value) =>
									setCategoryForm({
										...categoryForm,
										subType: value === "none" ? "" : (value as ExamSubType),
									})
								}
							>
								<SelectTrigger id={subTypeFieldId}>
									<SelectValue />
								</SelectTrigger>
								<SelectContent>
									<SelectItem value="none">
										{m["admin.exams.categories.noSubType"]()}
									</SelectItem>
									{EXAM_SUB_TYPE_VALUES.map((value) => (
										<SelectItem key={value} value={value}>
											{IELTS_SUBTYPE_LABEL[value]()}
										</SelectItem>
									))}
								</SelectContent>
							</Select>
						</Field>
					) : null}
					{categoryError && <FieldError>{categoryError}</FieldError>}
				</ResourceFormDialog>
			)}

			{importOpen && (
				<ResourceFormDialog
					open
					title={m["admin.exams.import.title"]()}
					description={m["admin.exams.import.description"]()}
					onOpenChange={(open) => {
						if (!open) setImportOpen(false);
					}}
					pending={importTest.isPending}
					onSubmit={handleImportSubmit}
				>
					<Field>
						<FieldLabel>
							{m["admin.exams.import.categoryChoiceLabel"]()}
						</FieldLabel>
						<Select
							value={importForm.categoryChoice}
							onValueChange={(categoryChoice) =>
								setImportForm({ ...importForm, categoryChoice })
							}
						>
							<SelectTrigger className="w-full">
								<SelectValue />
							</SelectTrigger>
							<SelectContent>
								{categories.map((c) => (
									<SelectItem key={c.id} value={c.id}>
										{c.title}
									</SelectItem>
								))}
								<SelectItem value="__new__">
									{m["admin.exams.import.categoryChoiceNew"]()}
								</SelectItem>
							</SelectContent>
						</Select>
					</Field>
					{importForm.categoryChoice === "__new__" ? (
						<>
							<AuthorField
								label={m["admin.exams.import.categorySlug"]()}
								value={importForm.categorySlug}
								onChange={(categorySlug) =>
									setImportForm({ ...importForm, categorySlug })
								}
							/>
							<AuthorField
								label={m["admin.exams.import.categoryTitle"]()}
								value={importForm.categoryTitle}
								onChange={(categoryTitle) =>
									setImportForm({ ...importForm, categoryTitle })
								}
							/>
						</>
					) : null}
					<AuthorField
						label={m["admin.exams.import.testSlug"]()}
						value={importForm.testSlug}
						onChange={(testSlug) => setImportForm({ ...importForm, testSlug })}
					/>
					<Field>
						<FieldLabel>{m["admin.exams.import.chooseFolder"]()}</FieldLabel>
						<input
							ref={importFolderRef}
							type="file"
							// @ts-expect-error webkitdirectory is a non-standard attribute, not in React's input types
							webkitdirectory=""
							multiple
							className="hidden"
							onChange={(event) => {
								handleFolderSelected(event.target.files);
								event.target.value = "";
							}}
						/>
						<div className="flex items-center gap-3">
							<Button
								type="button"
								variant="outline"
								size="sm"
								onClick={() => importFolderRef.current?.click()}
							>
								<FolderUp data-icon="inline-start" />
								{m["admin.exams.import.chooseFolder"]()}
							</Button>
							<span className="text-sm text-muted-foreground">
								{importContent
									? m["admin.exams.import.filesSelected"]({
											count: importFiles.length + 1,
										})
									: m["admin.exams.import.noFolderChosen"]()}
							</span>
						</div>
					</Field>
					{importError && <FieldError>{importError}</FieldError>}
				</ResourceFormDialog>
			)}

			{editingId && loadingTest.isPending && !toeicDraft && !ieltsDraft && (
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

			{toeicDraft && (
				<ExamEditor
					key={toeicDraft.id}
					initial={toeicDraft}
					categorySlug={selectedCategory?.slug ?? ""}
					pending={updateTest.isPending}
					onSave={handleSaveToeic}
					onClose={closeEditor}
				/>
			)}

			{ieltsDraft && (
				<IeltsExamEditor
					key={ieltsDraft.id}
					initial={ieltsDraft}
					categorySlug={selectedCategory?.slug ?? ""}
					pending={updateTest.isPending}
					onSave={handleSaveIelts}
					onClose={closeEditor}
				/>
			)}

			<ConfirmDeleteDialog
				open={deletingTest !== null}
				onOpenChange={(open) => {
					if (!open) setDeletingTest(null);
				}}
				onConfirm={handleDeleteTest}
			/>

			<ConfirmDeleteDialog
				open={deletingCategory !== null}
				onOpenChange={(open) => {
					if (!open) setDeletingCategory(null);
				}}
				onConfirm={handleDeleteCategory}
			/>
		</div>
	);
}
