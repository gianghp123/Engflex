import type {
	PublishStatus,
	Scenario,
	ScenarioDifficulty,
} from "@engflex/contracts";
import {
	DefaultPageSize,
	SCENARIO_DIFFICULTY_VALUES,
} from "@engflex/contracts";
import { Eye, EyeOff, Pencil, Plus, Trash2 } from "lucide-react";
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
import {
	useAdminScenarios,
	useAdminScenarioTopics,
	useAllPersonaOptions,
	useCreateScenario,
	useDeleteScenario,
	useUpdateScenario,
} from "#/features/admin/scenarios/queries";
import { enumOptions } from "#/lib/enum-options";
import { m } from "#/paraglide/messages";

const CEFR_OPTIONS = enumOptions(SCENARIO_DIFFICULTY_VALUES);

interface ObjectiveFormRow {
	key: string;
	label: string;
	hint: string;
}

let nextObjectiveKey = 0;

function objectiveRow(label = "", hint = ""): ObjectiveFormRow {
	nextObjectiveKey += 1;
	return { key: `objective-${nextObjectiveKey}`, label, hint };
}

interface ScenarioFormState {
	topicId: string;
	personaId: string;
	title: string;
	slug: string;
	objective: string;
	objectives: ObjectiveFormRow[];
	cefrLevel: ScenarioDifficulty;
	maxDuration: string;
	role: string;
	interlocutorRole: string;
	goalFormat: string;
	context: string;
	openingLabel: string;
	openingText: string;
	vocab: string;
	status: "draft" | "published";
}

const EMPTY_FORM: ScenarioFormState = {
	topicId: "",
	personaId: "",
	title: "",
	slug: "",
	objective: "",
	objectives: [],
	cefrLevel: "B1+",
	maxDuration: "8",
	role: "",
	interlocutorRole: "",
	goalFormat: "",
	context: "",
	openingLabel: "",
	openingText: "",
	vocab: "",
	status: "draft",
};

const linesOf = (text: string) =>
	text
		.split("\n")
		.map((line) => line.trim())
		.filter(Boolean);

export function ScenariosPanel() {
	const [page, setPage] = useState(1);
	const [search, setSearch] = useState("");
	const [topicFilter, setTopicFilter] = useState("all");
	const [statusFilter, setStatusFilter] = useState<PublishStatus | "">("");
	const [levelFilter, setLevelFilter] = useState<ScenarioDifficulty | "">("");
	const pageSize = DefaultPageSize;
	const query = useAdminScenarios(page, pageSize, {
		search,
		topicId: topicFilter === "all" ? undefined : topicFilter,
		publishStatus: statusFilter || undefined,
		cefrLevel: levelFilter || undefined,
	});
	const topicsQuery = useAdminScenarioTopics();
	const personasQuery = useAllPersonaOptions();
	const createMutation = useCreateScenario();
	const updateMutation = useUpdateScenario();
	const deleteMutation = useDeleteScenario();

	const [dialogOpen, setDialogOpen] = useState(false);
	const [editing, setEditing] = useState<Scenario | null>(null);
	const [form, setForm] = useState<ScenarioFormState>(EMPTY_FORM);
	const [error, setError] = useState<string | null>(null);
	const [deleteTarget, setDeleteTarget] = useState<Scenario | null>(null);

	const topics = topicsQuery.data ?? [];
	const personas = personasQuery.data ?? [];

	function openCreate() {
		setEditing(null);
		setForm(EMPTY_FORM);
		setError(null);
		setDialogOpen(true);
	}

	function openEdit(scenario: Scenario) {
		setEditing(scenario);
		setForm({
			topicId: scenario.topic?.id ?? "",
			personaId: scenario.persona?.id ?? "",
			title: scenario.title,
			slug: scenario.slug,
			objective: scenario.objective,
			objectives: (scenario.objectives ?? []).map(({ label, hint }) =>
				objectiveRow(label, hint),
			),
			cefrLevel: scenario.cefrLevel,
			maxDuration: String(scenario.maxDuration),
			role: scenario.details.role ?? "",
			interlocutorRole: scenario.details.interlocutorRole ?? "",
			goalFormat: scenario.details.goalFormat ?? "",
			context: (scenario.details.context ?? []).join("\n"),
			openingLabel: scenario.details.opening?.label ?? "",
			openingText: scenario.details.opening?.text ?? "",
			vocab: (scenario.details.vocab ?? []).join("\n"),
			status: scenario.status === "published" ? "published" : "draft",
		});
		setError(null);
		setDialogOpen(true);
	}

	function addObjective() {
		setForm((current) =>
			current.objectives.length >= 3
				? current
				: {
						...current,
						objectives: [...current.objectives, objectiveRow()],
					},
		);
	}

	function updateObjective(index: number, patch: Partial<ObjectiveFormRow>) {
		setForm((current) => ({
			...current,
			objectives: current.objectives.map((objective, position) =>
				position === index ? { ...objective, ...patch } : objective,
			),
		}));
	}

	function removeObjective(index: number) {
		setForm((current) => ({
			...current,
			objectives: current.objectives.filter(
				(_, position) => position !== index,
			),
		}));
	}

	function submit() {
		if (!form.topicId || !form.title.trim()) {
			setError(m["admin.toast.error"]());
			return;
		}
		const details = {
			role: form.role,
			interlocutorRole: form.interlocutorRole,
			goalFormat: form.goalFormat,
			context: linesOf(form.context),
			opening: { label: form.openingLabel, text: form.openingText },
			vocab: linesOf(form.vocab),
		};
		const base = {
			topicId: form.topicId,
			personaId: form.personaId || undefined,
			title: form.title.trim(),
			slug: form.slug.trim(),
			objective: form.objective,
			objectives: form.objectives
				.map((objective) => ({
					label: objective.label.trim(),
					hint: objective.hint.trim(),
				}))
				.filter((objective) => objective.label.length > 0),
			cefrLevel: form.cefrLevel,
			maxDuration: Number(form.maxDuration) || 1,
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

	function togglePublish(scenario: Scenario) {
		const nextStatus = scenario.status === "published" ? "draft" : "published";
		updateMutation.mutate(
			{
				id: scenario.id,
				payload: {
					status: nextStatus,
					slug: scenario.slug,
					objectives: (scenario.objectives ?? []).map(({ label, hint }) => ({
						label,
						hint,
					})),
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
				setDeleteTarget(null);
			},
			onError: () => toast.error(m["admin.toast.error"]()),
		});
	}

	const columns: DataTableColumn<Scenario>[] = [
		{ id: "title", header: "Title", cell: (row) => row.title },
		{
			id: "topic",
			header: "Topic",
			className: "w-36",
			cell: (row) => row.topic?.name ?? "—",
		},
		{
			id: "cefr",
			header: "CEFR",
			className: "w-20",
			cell: (row) => row.cefrLevel,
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
			className: "w-36",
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
								onClick={() => setDeleteTarget(row)}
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
					placeholder="Search title or objective"
					value={search}
					onChange={(event) => {
						setSearch(event.target.value);
						setPage(1);
					}}
					className="max-w-sm"
				/>
				<Select
					value={topicFilter}
					onValueChange={(value) => {
						setTopicFilter(value);
						setPage(1);
					}}
				>
					<SelectTrigger className="w-48">
						<SelectValue />
					</SelectTrigger>
					<SelectContent>
						<SelectItem value="all">All topics</SelectItem>
						{(topicsQuery.data ?? []).map((topic) => (
							<SelectItem key={topic.id} value={topic.id}>
								{topic.name}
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
				<Select
					value={levelFilter || "all"}
					onValueChange={(value) => {
						setLevelFilter(
							value === "all" ? "" : (value as ScenarioDifficulty),
						);
						setPage(1);
					}}
				>
					<SelectTrigger className="w-32">
						<SelectValue />
					</SelectTrigger>
					<SelectContent>
						<SelectItem value="all">All levels</SelectItem>
						{CEFR_OPTIONS.map((option) => (
							<SelectItem key={option.value} value={option.value}>
								{option.label()}
							</SelectItem>
						))}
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
					<FieldLabel htmlFor="scenario-title">Title</FieldLabel>
					<Input
						id="scenario-title"
						value={form.title}
						onChange={(event) =>
							setForm((current) => ({ ...current, title: event.target.value }))
						}
					/>
				</Field>
				<Field>
					<FieldLabel htmlFor="scenario-slug">Slug</FieldLabel>
					<Input
						id="scenario-slug"
						value={form.slug}
						placeholder="kebab-case; derived from the title when empty"
						onChange={(event) =>
							setForm((current) => ({ ...current, slug: event.target.value }))
						}
					/>
				</Field>
				<div className="grid gap-3 sm:grid-cols-3">
					<Field data-invalid={Boolean(error)}>
						<FieldLabel>Topic</FieldLabel>
						<Select
							value={form.topicId || "none"}
							onValueChange={(value) =>
								setForm((current) => ({
									...current,
									topicId: value === "none" ? "" : value,
								}))
							}
						>
							<SelectTrigger className="w-full">
								<SelectValue />
							</SelectTrigger>
							<SelectContent>
								<SelectItem value="none">—</SelectItem>
								{topics.map((topic) => (
									<SelectItem key={topic.id} value={topic.id}>
										{topic.name}
									</SelectItem>
								))}
							</SelectContent>
						</Select>
					</Field>
					<Field>
						<FieldLabel>Persona</FieldLabel>
						{personasQuery.isError ? (
							<div
								role="alert"
								className="flex items-center gap-2 text-xs text-destructive"
							>
								<span>{m["admin.table.error"]()}</span>
								<Button
									type="button"
									size="sm"
									variant="ghost"
									onClick={() => void personasQuery.refetch()}
								>
									{m["admin.table.retry"]()}
								</Button>
							</div>
						) : null}
						<Select
							value={form.personaId || "none"}
							onValueChange={(value) =>
								setForm((current) => ({
									...current,
									personaId: value === "none" ? "" : value,
								}))
							}
						>
							<SelectTrigger className="w-full">
								<SelectValue />
							</SelectTrigger>
							<SelectContent>
								<SelectItem value="none">—</SelectItem>
								{personas.map((persona) => (
									<SelectItem key={persona.id} value={persona.id}>
										{persona.name}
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
								setForm((current) => ({
									...current,
									cefrLevel: value as ScenarioDifficulty,
								}))
							}
						>
							<SelectTrigger className="w-full">
								<SelectValue />
							</SelectTrigger>
							<SelectContent>
								{CEFR_OPTIONS.map((option) => (
									<SelectItem key={option.value} value={option.value}>
										{option.label()}
									</SelectItem>
								))}
							</SelectContent>
						</Select>
					</Field>
				</div>
				<div className="grid gap-3 sm:grid-cols-2">
					<Field>
						<FieldLabel htmlFor="scenario-objective">Objective</FieldLabel>
						<Input
							id="scenario-objective"
							value={form.objective}
							onChange={(event) =>
								setForm((current) => ({
									...current,
									objective: event.target.value,
								}))
							}
						/>
					</Field>
					<Field>
						<FieldLabel htmlFor="scenario-duration">
							Max duration (min)
						</FieldLabel>
						<Input
							id="scenario-duration"
							type="number"
							min={1}
							max={10}
							value={form.maxDuration}
							onChange={(event) =>
								setForm((current) => ({
									...current,
									maxDuration: event.target.value,
								}))
							}
						/>
						<p className="text-xs text-muted-foreground">
							{m["admin.scenarios.form.maxDurationHelp"]()}
						</p>
					</Field>
				</div>
				<div className="flex flex-col gap-2">
					<div className="flex items-center justify-between gap-2">
						<div>
							<FieldLabel>{m["admin.scenarios.objectives.title"]()}</FieldLabel>
							<p className="text-xs text-muted-foreground">
								{m["admin.scenarios.objectives.help"]()}
							</p>
						</div>
						<Button
							type="button"
							variant="outline"
							size="sm"
							disabled={form.objectives.length >= 3}
							onClick={addObjective}
						>
							<Plus data-icon="inline-start" />
							{m["admin.scenarios.objectives.add"]()}
						</Button>
					</div>
					{form.objectives.map((objective, index) => (
						<div
							key={objective.key}
							className="grid gap-2 sm:grid-cols-[1fr_1fr_auto]"
						>
							<Input
								aria-label={m["admin.scenarios.objectives.labelPlaceholder"]()}
								placeholder={m["admin.scenarios.objectives.labelPlaceholder"]()}
								value={objective.label}
								onChange={(event) =>
									updateObjective(index, {
										...objective,
										label: event.target.value,
									})
								}
							/>
							<Input
								aria-label={m["admin.scenarios.objectives.hintPlaceholder"]()}
								placeholder={m["admin.scenarios.objectives.hintPlaceholder"]()}
								value={objective.hint}
								onChange={(event) =>
									updateObjective(index, {
										...objective,
										hint: event.target.value,
									})
								}
							/>
							<Button
								type="button"
								variant="ghost"
								size="sm"
								aria-label={m["admin.scenarios.objectives.remove"]()}
								onClick={() => removeObjective(index)}
							>
								<Trash2 />
							</Button>
						</div>
					))}
				</div>
				<div className="grid gap-3 sm:grid-cols-2">
					<p className="text-xs text-muted-foreground">
						{m["admin.scenarios.form.detailsHelp"]()}
					</p>
					<Field>
						<FieldLabel htmlFor="scenario-role">Role</FieldLabel>
						<Input
							id="scenario-role"
							value={form.role}
							onChange={(event) =>
								setForm((current) => ({ ...current, role: event.target.value }))
							}
						/>
					</Field>
					<Field>
						<FieldLabel htmlFor="scenario-interlocutor">
							Interlocutor role
						</FieldLabel>
						<Input
							id="scenario-interlocutor"
							value={form.interlocutorRole}
							onChange={(event) =>
								setForm((current) => ({
									...current,
									interlocutorRole: event.target.value,
								}))
							}
						/>
					</Field>
				</div>
				<Field>
					<FieldLabel htmlFor="scenario-goal-format">Goal format</FieldLabel>
					<Input
						id="scenario-goal-format"
						value={form.goalFormat}
						onChange={(event) =>
							setForm((current) => ({
								...current,
								goalFormat: event.target.value,
							}))
						}
					/>
				</Field>
				<Field>
					<FieldLabel htmlFor="scenario-context">
						Context (one per line)
					</FieldLabel>
					<Textarea
						id="scenario-context"
						rows={3}
						value={form.context}
						onChange={(event) =>
							setForm((current) => ({
								...current,
								context: event.target.value,
							}))
						}
					/>
				</Field>
				<div className="grid gap-3 sm:grid-cols-2">
					<Field>
						<FieldLabel htmlFor="scenario-opening-label">
							Opening label
						</FieldLabel>
						<Input
							id="scenario-opening-label"
							value={form.openingLabel}
							onChange={(event) =>
								setForm((current) => ({
									...current,
									openingLabel: event.target.value,
								}))
							}
						/>
					</Field>
					<Field>
						<FieldLabel htmlFor="scenario-opening-text">
							Opening text
						</FieldLabel>
						<Input
							id="scenario-opening-text"
							value={form.openingText}
							onChange={(event) =>
								setForm((current) => ({
									...current,
									openingText: event.target.value,
								}))
							}
						/>
					</Field>
				</div>
				<Field>
					<FieldLabel htmlFor="scenario-vocab">Vocab (one per line)</FieldLabel>
					<Textarea
						id="scenario-vocab"
						rows={3}
						value={form.vocab}
						onChange={(event) =>
							setForm((current) => ({ ...current, vocab: event.target.value }))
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
				onOpenChange={(open) => !open && setDeleteTarget(null)}
				onConfirm={confirmDelete}
				pending={deleteMutation.isPending}
			/>
		</div>
	);
}
