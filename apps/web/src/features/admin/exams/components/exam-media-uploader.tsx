import type { ExamType, UploadedExamMedia } from "@engflex/contracts";
import { ImagePlus, Music } from "lucide-react";
import { useRef } from "react";
import { toast } from "sonner";
import { SubmitButton } from "#/components/common/submit-button";
import { useUploadExamMedia } from "#/features/admin/exams/queries";
import { EXAM_SLUG_PATTERN } from "#/features/admin/exams/store";
import { ApiError } from "#/lib/api";
import { m } from "#/paraglide/messages";

export function ExamMediaUploader({
	examType,
	categorySlug,
	testSlug,
	onUploaded,
}: {
	examType: ExamType;
	categorySlug: string;
	testSlug: string;
	onUploaded: (media: UploadedExamMedia) => void;
}) {
	const audioRef = useRef<HTMLInputElement>(null);
	const imageRef = useRef<HTMLInputElement>(null);
	const upload = useUploadExamMedia();
	const trimmedTest = testSlug.trim();
	const slugValid =
		EXAM_SLUG_PATTERN.test(categorySlug.trim()) &&
		EXAM_SLUG_PATTERN.test(trimmedTest);

	function handleFile(kind: "audio" | "image", file: File | undefined) {
		if (!file || !slugValid) return;
		upload.mutate(
			{
				examType,
				categorySlug: categorySlug.trim(),
				testSlug: trimmedTest,
				kind,
				file,
			},
			{
				onSuccess: (media) => {
					toast.success(m["admin.exams.media.uploaded"]());
					onUploaded(media);
				},
				onError: (error) => {
					toast.error(
						error instanceof ApiError
							? error.message
							: m["admin.toast.error"](),
					);
				},
			},
		);
	}

	return (
		<div className="flex flex-col gap-2 rounded-lg border border-dashed border-border bg-muted/30 p-3">
			<div className="flex flex-wrap items-center gap-2">
				<input
					ref={audioRef}
					type="file"
					accept=".mp3,audio/mpeg"
					className="hidden"
					onChange={(event) => {
						const file = event.target.files?.[0];
						event.target.value = "";
						handleFile("audio", file);
					}}
				/>
				<input
					ref={imageRef}
					type="file"
					accept=".jpg,.jpeg,.png,.webp,.gif,image/*"
					className="hidden"
					onChange={(event) => {
						const file = event.target.files?.[0];
						event.target.value = "";
						handleFile("image", file);
					}}
				/>
				<SubmitButton
					type="button"
					variant="outline"
					size="sm"
					pending={upload.isPending}
					disabled={!slugValid}
					onClick={() => audioRef.current?.click()}
				>
					<Music data-icon="inline-start" />
					{m["admin.exams.media.uploadAudio"]()}
				</SubmitButton>
				<SubmitButton
					type="button"
					variant="outline"
					size="sm"
					pending={upload.isPending}
					disabled={!slugValid}
					onClick={() => imageRef.current?.click()}
				>
					<ImagePlus data-icon="inline-start" />
					{m["admin.exams.media.uploadImage"]()}
				</SubmitButton>
			</div>
			{!slugValid ? (
				<p className="text-xs text-muted-foreground">
					{m["admin.exams.media.needSlug"]()}
				</p>
			) : null}
		</div>
	);
}
