import type { VideoTranscriptResponse } from "@engflex/contracts";
import { m } from "#/paraglide/messages";

export function DictationNotes({
	line,
	translation,
	phonetic,
}: {
	line: VideoTranscriptResponse;
	translation: boolean;
	phonetic: boolean;
}) {
	if ((!translation || !line.vietnamese) && (!phonetic || !line.phonetic))
		return null;
	return (
		<div className="flex flex-col gap-1 text-sm">
			{translation && line.vietnamese ? (
				<p lang="vi">{line.vietnamese}</p>
			) : null}
			{phonetic && line.phonetic ? (
				<p>
					<strong>{m["videos.dictation.preferences.phonetic"]()}</strong>{" "}
					<span className="font-mono">{line.phonetic}</span>
				</p>
			) : null}
		</div>
	);
}
