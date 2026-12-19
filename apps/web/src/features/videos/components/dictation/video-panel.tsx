import { Clock3, Pause, Play, RotateCcw } from "lucide-react";
import { type RefObject, useState } from "react";
import { MoMascot } from "#/components/common/mo-mascot";
import { Button } from "#/components/ui/button";
import { Label } from "#/components/ui/label";
import { Separator } from "#/components/ui/separator";
import { Switch } from "#/components/ui/switch";
import { VideoStage } from "#/features/videos/components/video-stage";
import {
	YouTubePlayer,
	type YouTubePlayerRef,
} from "#/features/videos/components/youtube-player";
import { formatDuration } from "#/features/videos/format";
import type { Video } from "#/features/videos/types";
import { m } from "#/paraglide/messages";

export function VideoPanel({
	video,
	youtubeId,
	playerRef,
	activeSegment,
	autoPause = true,
	onAutoPauseChange,
	onStart,
	onReplay,
	onPlayerReady,
	onTimeUpdate,
	onSegmentEnd,
	onPlayPastEnd,
	onPlayingChange,
	onRateChange,
	isPlaying = false,
	children,
}: {
	video: Video;
	youtubeId?: string | null;
	playerRef?: RefObject<YouTubePlayerRef | null>;
	activeSegment?: { start: number; end: number } | null;
	autoPause?: boolean;
	onAutoPauseChange?: (value: boolean) => void;
	onStart?: () => void;
	onReplay?: () => void;
	onPlayerReady?: () => void;
	onTimeUpdate?: (time: number) => void;
	onSegmentEnd?: () => void;
	onPlayPastEnd?: () => void;
	onPlayingChange?: (playing: boolean) => void;
	onRateChange?: (rate: number) => void;
	isPlaying?: boolean;
	children?: React.ReactNode;
}) {
	const [currentTime, setCurrentTime] = useState(0);
	const time = formatDuration(currentTime);

	return (
		<section className="surface-card flex flex-col gap-3 p-3">
			<div className="flex items-center justify-between gap-2 px-1">
				<h2 className="text-base font-extrabold tracking-wide text-foreground uppercase">
					{m["videos.dictation.video.title"]()}
				</h2>
				<span
					className="chip px-3 py-1"
					title={m["videos.dictation.video.time"]({ time })}
				>
					<Clock3 aria-hidden="true" className="size-4" />
					<span aria-hidden="true">{time}</span>
					<span className="sr-only">
						{m["videos.dictation.video.time"]({ time })}
					</span>
				</span>
			</div>

			<VideoStage video={video} onPlay={onStart}>
				{children ??
					(youtubeId ? (
						<YouTubePlayer
							ref={playerRef}
							videoId={youtubeId}
							activeSegment={activeSegment}
							onTimeUpdate={(t) => {
								setCurrentTime(t);
								onTimeUpdate?.(t);
							}}
							onReady={onPlayerReady}
							onSegmentEnd={onSegmentEnd}
							onPlayPastEnd={onPlayPastEnd}
							onPlayingChange={onPlayingChange}
							onRateChange={onRateChange}
							onTogglePlay={onStart}
						/>
					) : null)}
			</VideoStage>

			<div className="flex flex-wrap items-center justify-between gap-3 px-1">
				<p className="text-sm font-extrabold tracking-wide text-muted-foreground uppercase">
					{m["videos.dictation.video.controls"]()}
				</p>
				{onAutoPauseChange ? (
					<div className="flex items-center gap-2">
						<Switch
							id="dictation-auto-pause"
							checked={autoPause}
							onCheckedChange={onAutoPauseChange}
						/>
						<Label htmlFor="dictation-auto-pause" className="font-semibold">
							{m["videos.shadowing.controls.autoPause"]()}
						</Label>
					</div>
				) : null}
			</div>
			<div className="grid grid-cols-1 gap-3 min-[360px]:grid-cols-2">
				<Button type="button" onClick={onStart} className="btn btn-primary">
					{isPlaying ? (
						<Pause data-icon="inline-start" />
					) : (
						<Play data-icon="inline-start" />
					)}
					{isPlaying
						? m["videos.dictation.playback.pause"]()
						: m["videos.dictation.video.start"]()}
				</Button>
				<Button
					type="button"
					variant="outline"
					onClick={onReplay}
					className="btn btn-outline"
				>
					<RotateCcw data-icon="inline-start" />
					{m["videos.dictation.video.replay"]()}
				</Button>
			</div>

			<Separator />
			<div className="flex justify-center">
				<MoMascot variant="headphones" size={104} />
			</div>
		</section>
	);
}
