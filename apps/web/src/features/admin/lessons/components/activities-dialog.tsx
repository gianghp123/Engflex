import type { ActivityType, Lesson } from "@engflex/contracts";
import { Loader2, Upload } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { toast } from "sonner";
import { APP_ROUTES } from "#/app/app-route";
import { SubmitButton } from "#/components/common/submit-button";
import { Button } from "#/components/ui/button";
import {
	Dialog,
	DialogContent,
	DialogHeader,
	DialogTitle,
} from "#/components/ui/dialog";
import {
	Field,
	FieldError,
	FieldGroup,
	FieldLabel,
} from "#/components/ui/field";
import { Input } from "#/components/ui/input";
import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "#/components/ui/select";
import {
	Table,
	TableBody,
	TableCell,
	TableHead,
	TableHeader,
	TableRow,
} from "#/components/ui/table";
import { Textarea } from "#/components/ui/textarea";
import { ConfirmDeleteDialog } from "#/features/admin/components/confirm-delete-dialog";
import {
	useAdminLessonActivities,
	useAdminLessonActivity,
	useCreateLessonActivity,
	useDeleteLessonActivity,
	useUpdateLessonActivity,
	useUploadLessonActivityAudio,
} from "#/features/admin/lessons/queries";
import { apiErrorMessage } from "#/lib/api";
import { m } from "#/paraglide/messages";

const ACTIVITY_TYPES: ActivityType[] = [
	"reading",
	"listening",
	"writing",
	"speaking",
];

/** Admin-authoring shapes — mirror apps/api/internal/modules/lessons/
 *  activityconfig/activity_config.go field for field (answer keys and
 *  voice ids included; the learner-facing payload strips those). */
const CONFIG_TEMPLATES: Record<ActivityType, unknown> = {
	reading: {
		text: "",
		questions: [
			{
				stem: "",
				instruction: "",
				options: [{ key: "a", text: "" }],
				answerKey: "a",
				explanation: "",
			},
		],
	},
	listening: {
		audioKey: "",
		script: [{ speaker: "", voice: "", text: "" }],
		questions: [
			{
				stem: "",
				instruction: "",
				options: [{ key: "a", text: "" }],
				answerKey: "a",
				explanation: "",
			},
		],
	},
	writing: {
		task: "email",
		instructions: "",
		stimulus: "",
		minWords: 50,
		maxWords: 150,
		modelAnswer: "",
		checklist: [""],
	},
	speaking: {
		items: [{ text: "", modelAudioKey: "", modelVoice: "" }],
	},
};

function templateFor(type: ActivityType): string {
	return JSON.stringify(CONFIG_TEMPLATES[type], null, 2);
}

/** Uploads an audio file and hands the resulting lesson-audio bucket key
 *  back — the caller pastes it straight into the config JSON's audioKey,
 *  same hidden-input/spinner pattern as the Stories panel's UploadButton.
 *  The server only ever returns a UUID-shaped key, not the original
 *  filename, so that name is passed back here too — purely for display,
 *  the caller doesn't persist it anywhere. */
function AudioUploadButton({
	onUploaded,
}: {
	onUploaded: (key: string, fileName: string) => void;
}) {
	const inputRef = useRef<HTMLInputElement>(null);
	const uploadMutation = useUploadLessonActivityAudio();

	return (
		<>
			<input
				ref={inputRef}
				type="file"
				accept="audio/*"
				className="hidden"
				onChange={(event) => {
					const file = event.target.files?.[0];
					event.target.value = "";
					if (!file) return;
					uploadMutation.mutate(file, {
						onSuccess: ({ key }) => onUploaded(key, file.name),
						onError: () => toast.error(m["admin.toast.error"]()),
					});
				}}
			/>
			<Button
				type="button"
				variant="ghost"
				size="xs"
				disabled={uploadMutation.isPending}
				onClick={() => inputRef.current?.click()}
			>
				{uploadMutation.isPending ? (
					<Loader2 className="animate-spin" />
				) : (
					<Upload />
				)}
				Upload audio
			</Button>
		</>
	);
}

/** Pulls audioKey out of the config JSON for the inline name + preview
 *  player, tolerant of invalid/mid-edit JSON (returns null instead of
 *  throwing). The key itself is a UUID, not readable — the basename is
 *  shown as a fallback only until a fresh upload supplies the real name. */
function currentAudioKey(configText: string): string | null {
	try {
		const parsed = JSON.parse(configText);
		const key = (parsed as { audioKey?: unknown }).audioKey;
		return typeof key === "string" && key ? key : null;
	} catch {
		return null;
	}
}

interface ActivityFormState {
	partNumber: string;
	type: ActivityType;
	title: string;
	description: string;
	skillFocus: string;
	durationMin: string;
	configText: string;
}

const EMPTY_FORM: ActivityFormState = {
	partNumber: "1",
	type: "reading",
	title: "",
	description: "",
	skillFocus: "",
	durationMin: "5",
	configText: templateFor("reading"),
};

/** Manages one lesson's ordered activities — opened from the Lessons
 *  table's "Activities" action. `lesson` null means closed. Config is
 *  authored as raw JSON (with a per-type template to start from) rather
 *  than a fully dynamic field-by-field builder for every nested
 *  question/script-line/checklist array — the admin surface area here
 *  is small enough that a template + textarea is the pragmatic shape. */
export function ActivitiesDialog({
	lesson,
	onOpenChange,
}: {
	lesson: Lesson | null;
	onOpenChange: (open: boolean) => void;
}) {
	const lessonId = lesson?.id ?? "";
	const query = useAdminLessonActivities(lessonId);
	const createMutation = useCreateLessonActivity(lessonId);
	const updateMutation = useUpdateLessonActivity(lessonId);
	const deleteMutation = useDeleteLessonActivity(lessonId);

	const [editingId, setEditingId] = useState<string | null>(null);
	const editingQuery = useAdminLessonActivity(editingId);
	const [form, setForm] = useState<ActivityFormState>(EMPTY_FORM);
	const [error, setError] = useState<string | null>(null);
	const [deleteTarget, setDeleteTarget] = useState<{
		id: string;
		title: string;
	} | null>(null);
	// The server only hands back a UUID-shaped key, never the original
	// filename — kept here purely for display, right after a fresh upload.
	const [uploadedFileName, setUploadedFileName] = useState<string | null>(null);
	// Hand-editing the config JSON can leave audioKey pointing at nothing
	// (e.g. retyped to the original filename instead of the server key) —
	// the native player fails silently otherwise, so flag it on screen.
	// Keyed by the failing audioKey itself so a later edit/upload that
	// changes the key clears the warning without a separate reset effect.
	const [missingAudioKey, setMissingAudioKey] = useState<string | null>(null);

	useEffect(() => {
		if (editingId && editingQuery.data) {
			const activity = editingQuery.data;
			setForm({
				partNumber: String(activity.partNumber),
				type: activity.type,
				title: activity.title,
				description: activity.description,
				skillFocus: activity.skillFocus,
				durationMin: String(activity.durationMin),
				configText: JSON.stringify(activity.config, null, 2),
			});
			setUploadedFileName(null);
		}
	}, [editingId, editingQuery.data]);

	function resetForm() {
		setEditingId(null);
		setForm(EMPTY_FORM);
		setError(null);
		setUploadedFileName(null);
	}

	function submit() {
		let config: unknown;
		try {
			config = JSON.parse(form.configText);
		} catch {
			setError("Config must be valid JSON");
			return;
		}
		const base = {
			partNumber: Number(form.partNumber) || 1,
			type: form.type,
			title: form.title.trim(),
			description: form.description,
			skillFocus: form.skillFocus,
			durationMin: Number(form.durationMin) || 0,
			config,
		};
		if (!base.title) {
			setError(m["admin.toast.error"]());
			return;
		}
		if (editingId) {
			updateMutation.mutate(
				{ id: editingId, payload: base },
				{
					onSuccess: () => {
						toast.success(m["admin.toast.updated"]());
						resetForm();
					},
					onError: () => toast.error(m["admin.toast.error"]()),
				},
			);
		} else {
			createMutation.mutate(
				{ ...base, lessonId },
				{
					onSuccess: () => {
						toast.success(m["admin.toast.created"]());
						resetForm();
					},
					onError: () => toast.error(m["admin.toast.error"]()),
				},
			);
		}
	}

	// Splices the uploaded key into whatever audioKey already sits in the
	// JSON text — tolerant of the admin having hand-edited other fields
	// first, same as "Reset to template" being tolerant of a dirty draft.
	function applyAudioKey(key: string, fileName: string) {
		setForm((current) => {
			let config: Record<string, unknown>;
			try {
				config = JSON.parse(current.configText);
			} catch {
				config = {};
			}
			config.audioKey = key;
			return { ...current, configText: JSON.stringify(config, null, 2) };
		});
		setUploadedFileName(fileName);
		toast.success(m["admin.toast.updated"]());
	}

	function confirmDelete() {
		if (!deleteTarget) return;
		deleteMutation.mutate(deleteTarget.id, {
			onSuccess: () => {
				toast.success(m["admin.toast.deleted"]());
				setDeleteTarget(null);
			},
			// A 409 here means a learner's in-progress attempt still counts
			// this activity in its frozen part set (B8) — worth showing
			// verbatim rather than a generic "something went wrong".
			onError: (err) =>
				toast.error(apiErrorMessage(err, m["admin.toast.error"]())),
		});
	}

	const audioKey = currentAudioKey(form.configText);

	return (
		<Dialog
			open={Boolean(lesson)}
			onOpenChange={(open) => {
				if (!open) resetForm();
				onOpenChange(open);
			}}
		>
			<DialogContent className="max-h-[85vh] max-w-3xl overflow-y-auto">
				<DialogHeader>
					<DialogTitle>Activities — {lesson?.title}</DialogTitle>
				</DialogHeader>
				<form
					onSubmit={(event) => {
						event.preventDefault();
						submit();
					}}
				>
					<FieldGroup>
						<div className="grid gap-3 sm:grid-cols-4">
							<Field data-invalid={Boolean(error)}>
								<FieldLabel htmlFor="activity-title">Title</FieldLabel>
								<Input
									id="activity-title"
									value={form.title}
									onChange={(event) =>
										setForm((current) => ({
											...current,
											title: event.target.value,
										}))
									}
								/>
							</Field>
							<Field>
								<FieldLabel>Type</FieldLabel>
								<Select
									value={form.type}
									onValueChange={(value) =>
										setForm((current) => ({
											...current,
											type: value as ActivityType,
											configText: templateFor(value as ActivityType),
										}))
									}
								>
									<SelectTrigger className="w-full">
										<SelectValue />
									</SelectTrigger>
									<SelectContent>
										{ACTIVITY_TYPES.map((type) => (
											<SelectItem key={type} value={type}>
												{type}
											</SelectItem>
										))}
									</SelectContent>
								</Select>
							</Field>
							<Field>
								<FieldLabel htmlFor="activity-part">Part #</FieldLabel>
								<Input
									id="activity-part"
									type="number"
									value={form.partNumber}
									onChange={(event) =>
										setForm((current) => ({
											...current,
											partNumber: event.target.value,
										}))
									}
								/>
							</Field>
							<Field>
								<FieldLabel htmlFor="activity-duration">
									Duration (min)
								</FieldLabel>
								<Input
									id="activity-duration"
									type="number"
									value={form.durationMin}
									onChange={(event) =>
										setForm((current) => ({
											...current,
											durationMin: event.target.value,
										}))
									}
								/>
							</Field>
						</div>
						<div className="grid gap-3 sm:grid-cols-2">
							<Field>
								<FieldLabel htmlFor="activity-description">
									Description
								</FieldLabel>
								<Input
									id="activity-description"
									value={form.description}
									onChange={(event) =>
										setForm((current) => ({
											...current,
											description: event.target.value,
										}))
									}
								/>
							</Field>
							<Field>
								<FieldLabel htmlFor="activity-skill">Skill focus</FieldLabel>
								<Input
									id="activity-skill"
									value={form.skillFocus}
									onChange={(event) =>
										setForm((current) => ({
											...current,
											skillFocus: event.target.value,
										}))
									}
								/>
							</Field>
						</div>
						<Field data-invalid={Boolean(error)}>
							<div className="flex items-center justify-between">
								<FieldLabel htmlFor="activity-config">Config (JSON)</FieldLabel>
								<div className="flex items-center gap-1">
									{form.type === "listening" ? (
										<AudioUploadButton onUploaded={applyAudioKey} />
									) : null}
									<Button
										type="button"
										variant="ghost"
										size="xs"
										onClick={() =>
											setForm((current) => ({
												...current,
												configText: templateFor(current.type),
											}))
										}
									>
										Reset to template
									</Button>
								</div>
							</div>
							{form.type === "listening" && audioKey ? (
								<div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
									<span className="truncate">
										{uploadedFileName ?? audioKey}
									</span>
									{missingAudioKey === audioKey ? (
										<span className="text-destructive">
											Audio file not found — re-upload it (don't hand-edit
											audioKey).
										</span>
									) : (
										<audio
											key={audioKey}
											controls
											preload="none"
											className="h-8"
											src={APP_ROUTES.MEDIA.DETAIL.replace("$", audioKey)}
											onError={() => setMissingAudioKey(audioKey)}
										>
											<track kind="captions" />
										</audio>
									)}
								</div>
							) : null}
							<Textarea
								id="activity-config"
								rows={10}
								className="font-mono text-xs"
								value={form.configText}
								onChange={(event) =>
									setForm((current) => ({
										...current,
										configText: event.target.value,
									}))
								}
							/>
						</Field>
						{error ? <FieldError>{error}</FieldError> : null}
					</FieldGroup>
					<div className="mt-3 flex justify-end gap-2">
						{editingId ? (
							<Button type="button" variant="ghost" onClick={resetForm}>
								{m["admin.actions.cancel"]()}
							</Button>
						) : null}
						<SubmitButton
							type="submit"
							size="sm"
							pending={createMutation.isPending || updateMutation.isPending}
						>
							{editingId
								? m["admin.actions.save"]()
								: m["admin.actions.create"]()}
						</SubmitButton>
					</div>
				</form>
				<Table>
					<TableHeader>
						<TableRow>
							<TableHead>#</TableHead>
							<TableHead>Title</TableHead>
							<TableHead>Type</TableHead>
							<TableHead>{m["admin.table.actions"]()}</TableHead>
						</TableRow>
					</TableHeader>
					<TableBody>
						{(query.data ?? []).map((activity) => (
							<TableRow key={activity.id}>
								<TableCell>{activity.partNumber}</TableCell>
								<TableCell>{activity.title}</TableCell>
								<TableCell>{activity.type}</TableCell>
								<TableCell>
									<div className="flex items-center gap-2">
										<Button
											type="button"
											variant="outline"
											size="sm"
											onClick={() => setEditingId(activity.id)}
										>
											{m["admin.actions.edit"]()}
										</Button>
										<Button
											type="button"
											variant="ghost"
											size="sm"
											onClick={() =>
												setDeleteTarget({
													id: activity.id,
													title: activity.title,
												})
											}
										>
											{m["admin.actions.delete"]()}
										</Button>
									</div>
								</TableCell>
							</TableRow>
						))}
					</TableBody>
				</Table>
				<ConfirmDeleteDialog
					open={Boolean(deleteTarget)}
					onOpenChange={(open) => !open && setDeleteTarget(null)}
					onConfirm={confirmDelete}
					pending={deleteMutation.isPending}
				/>
			</DialogContent>
		</Dialog>
	);
}
