import { cn } from "cn";
import { Pause, Play } from "lucide-react";
import {
	forwardRef,
	useEffect,
	useImperativeHandle,
	useRef,
	useState,
} from "react";
import { m } from "#/paraglide/messages";

/**
 * The embed's methods (setPlaybackRate, seekTo, ...) attach asynchronously
 * after `new YT.Player(...)` returns, once the iframe's postMessage bridge
 * finishes — calling one before then throws "is not a function". Every
 * imperative-handle call routes through here so that race never escapes as
 * an uncaught error.
 */
function safePlayerCall<R>(run: () => R | undefined): R | undefined {
	try {
		return run();
	} catch {
		return undefined;
	}
}

export interface YTPlayerInstance {
	playVideo: () => void;
	pauseVideo: () => void;
	seekTo: (seconds: number, allowSeekAhead?: boolean) => void;
	getCurrentTime: () => number;
	getDuration: () => number;
	setPlaybackRate: (suggestedRate: number) => void;
	getPlaybackRate: () => number;
	getAvailablePlaybackRates: () => number[];
	getPlayerState: () => number;
	destroy: () => void;
}

export interface YouTubePlayerRef {
	playSegment: (start: number, end?: number) => void;
	play: () => void;
	pause: () => void;
	seekTo: (seconds: number) => void;
	setSpeed: (speed: number) => void;
	getCurrentTime: () => number;
	getAvailableRates: () => number[];
}

export interface YouTubePlayerProps {
	videoId: string;
	activeSegment?: { start: number; end: number } | null;
	onReady?: () => void;
	onTimeUpdate?: (currentTime: number) => void;
	onSegmentEnd?: () => void;
	onPlayPastEnd?: () => void;
	onPlayingChange?: (playing: boolean) => void;
	onRateChange?: (rate: number) => void;
	onTogglePlay?: () => void;
	className?: string;
}

declare global {
	interface Window {
		YT?: {
			Player: new (
				elementId: HTMLElement,
				config: {
					videoId?: string;
					playerVars?: {
						autoplay?: number;
						cc_load_policy?: number;
						controls?: number;
						disablekb?: number;
						enablejsapi?: number;
						fs?: number;
						iv_load_policy?: number;
						modestbranding?: number;
						playsinline?: number;
						rel?: number;
						origin?: string;
					};
					events?: {
						onReady?: (event: { target: YTPlayerInstance }) => void;
						onStateChange?: (event: { data: number }) => void;
						onPlaybackRateChange?: (event: { data: number }) => void;
						onError?: (event: { data: number }) => void;
					};
				},
			) => YTPlayerInstance;
			PlayerState?: {
				UNSTARTED: number;
				ENDED: number;
				PLAYING: number;
				PAUSED: number;
				BUFFERING: number;
				CUED: number;
			};
		};
		onYouTubeIframeAPIReady?: () => void;
	}
}

export const YouTubePlayer = forwardRef<YouTubePlayerRef, YouTubePlayerProps>(
	function YouTubePlayer(
		{
			videoId,
			activeSegment,
			onReady,
			onTimeUpdate,
			onSegmentEnd,
			onPlayPastEnd,
			onPlayingChange,
			onRateChange,
			onTogglePlay,
			className,
		},
		ref,
	) {
		const wrapperRef = useRef<HTMLDivElement>(null);
		const playerInstanceRef = useRef<YTPlayerInstance | null>(null);
		const segmentStartRef = useRef<number | null>(null);
		const segmentEndRef = useRef<number | null>(null);
		const isSeekingRef = useRef<boolean>(false);
		const intervalRef = useRef<number | null>(null);
		const [isPlaying, setIsPlaying] = useState(false);

		const callbacksRef = useRef({
			onReady,
			onTimeUpdate,
			onSegmentEnd,
			onPlayPastEnd,
			onPlayingChange,
			onRateChange,
			activeSegment,
		});
		useEffect(() => {
			callbacksRef.current = {
				onReady,
				onTimeUpdate,
				onSegmentEnd,
				onPlayPastEnd,
				onPlayingChange,
				onRateChange,
				activeSegment,
			};
		});

		useImperativeHandle(
			ref,
			() => ({
				playSegment: (start: number, end?: number) => {
					segmentStartRef.current = start;
					segmentEndRef.current = end !== undefined ? end : null;
					isSeekingRef.current = true;
					// The embed object exists as soon as `new YT.Player(...)`
					// returns, but its methods attach asynchronously once the
					// iframe's postMessage bridge finishes — callers (parent
					// effects firing on mount) can race ahead of that, so every
					// call here is try/caught rather than trusted to exist.
					safePlayerCall(() => {
						const player = playerInstanceRef.current;
						player?.seekTo(start, true);
						player?.playVideo();
					});
				},
				play: () => {
					safePlayerCall(() => playerInstanceRef.current?.playVideo());
				},
				pause: () => {
					segmentEndRef.current = null;
					segmentStartRef.current = null;
					isSeekingRef.current = false;
					safePlayerCall(() => playerInstanceRef.current?.pauseVideo());
				},
				seekTo: (seconds: number) => {
					safePlayerCall(() =>
						playerInstanceRef.current?.seekTo(seconds, true),
					);
				},
				setSpeed: (speed: number) => {
					safePlayerCall(() =>
						playerInstanceRef.current?.setPlaybackRate(speed),
					);
				},
				getCurrentTime: () => {
					return (
						safePlayerCall(() => playerInstanceRef.current?.getCurrentTime()) ??
						0
					);
				},
				getAvailableRates: () =>
					safePlayerCall(() =>
						playerInstanceRef.current?.getAvailablePlaybackRates(),
					) ?? [],
			}),
			[],
		);

		useEffect(() => {
			let isMounted = true;

			const startTracking = () => {
				if (intervalRef.current !== null) return;
				intervalRef.current = window.setInterval(() => {
					const player = playerInstanceRef.current;
					if (!player) return;
					const current = player.getCurrentTime();
					callbacksRef.current.onTimeUpdate?.(current);

					if (isSeekingRef.current && segmentStartRef.current !== null) {
						if (current >= segmentStartRef.current - 0.2) {
							isSeekingRef.current = false;
						}
					}

					const activeSeg = callbacksRef.current.activeSegment;
					if (!activeSeg) {
						segmentEndRef.current = null;
						segmentStartRef.current = null;
					}

					const effectiveEnd = activeSeg
						? (segmentEndRef.current ?? activeSeg.end)
						: null;

					if (
						!isSeekingRef.current &&
						effectiveEnd !== null &&
						current >= effectiveEnd
					) {
						segmentEndRef.current = null;
						segmentStartRef.current = null;
						player.pauseVideo();
						callbacksRef.current.onSegmentEnd?.();
					}
				}, 100);
			};

			const stopTracking = () => {
				if (intervalRef.current !== null) {
					window.clearInterval(intervalRef.current);
					intervalRef.current = null;
				}
			};

			const initPlayer = () => {
				if (!wrapperRef.current || !window.YT?.Player) return;
				playerInstanceRef.current?.destroy();
				playerInstanceRef.current = null;

				wrapperRef.current.innerHTML = "";
				const targetDiv = document.createElement("div");
				targetDiv.className = "size-full";
				wrapperRef.current.appendChild(targetDiv);

				const player = new window.YT.Player(targetDiv, {
					videoId,
					playerVars: {
						autoplay: 0,
						cc_load_policy: 0,
						controls: 0,
						disablekb: 1,
						enablejsapi: 1,
						fs: 0,
						iv_load_policy: 3,
						modestbranding: 1,
						playsinline: 1,
						rel: 0,
						origin: window.location.origin,
					},
					events: {
						onReady: () => {
							if (!isMounted) return;
							callbacksRef.current.onReady?.();
						},
						onStateChange: (event) => {
							if (!isMounted) return;
							const nextPlaying =
								event.data === window.YT?.PlayerState?.PLAYING ||
								event.data === window.YT?.PlayerState?.BUFFERING;
							setIsPlaying(nextPlaying);
							callbacksRef.current.onPlayingChange?.(nextPlaying);
							if (event.data === window.YT?.PlayerState?.PLAYING) {
								const current =
									playerInstanceRef.current?.getCurrentTime() ?? 0;
								const seg = callbacksRef.current.activeSegment;
								if (seg) {
									if (!isSeekingRef.current && current >= seg.end - 0.3) {
										playerInstanceRef.current?.pauseVideo();
										callbacksRef.current.onPlayPastEnd?.();
										return;
									}
									if (
										segmentEndRef.current === null ||
										segmentEndRef.current > seg.end
									) {
										segmentEndRef.current = seg.end;
										segmentStartRef.current = seg.start;
									}
								} else {
									segmentEndRef.current = null;
									segmentStartRef.current = null;
								}
								startTracking();
							} else {
								stopTracking();
							}
						},
						onPlaybackRateChange: (event) => {
							if (isMounted) callbacksRef.current.onRateChange?.(event.data);
						},
					},
				});
				playerInstanceRef.current = player;
			};

			if (window.YT?.Player) {
				initPlayer();
			} else {
				const existingScript = document.getElementById("yt-iframe-api");
				if (!existingScript) {
					const script = document.createElement("script");
					script.id = "yt-iframe-api";
					script.src = "https://www.youtube.com/iframe_api";
					document.body.appendChild(script);
				}

				const previousReady = window.onYouTubeIframeAPIReady;
				window.onYouTubeIframeAPIReady = () => {
					previousReady?.();
					if (isMounted) {
						initPlayer();
					}
				};
			}

			return () => {
				isMounted = false;
				stopTracking();
				playerInstanceRef.current?.destroy();
				playerInstanceRef.current = null;
			};
		}, [videoId]);

		useEffect(() => {
			if (!activeSegment) {
				segmentEndRef.current = null;
				segmentStartRef.current = null;
			}
		}, [activeSegment]);

		const handleOverlayClick = () => {
			if (onTogglePlay) {
				onTogglePlay();
				return;
			}
			if (isPlaying) {
				segmentEndRef.current = null;
				segmentStartRef.current = null;
				isSeekingRef.current = false;
				safePlayerCall(() => playerInstanceRef.current?.pauseVideo());
			} else {
				safePlayerCall(() => playerInstanceRef.current?.playVideo());
			}
		};

		return (
			<div
				className={cn(
					"group relative aspect-video w-full overflow-hidden bg-black",
					className,
				)}
			>
				<div ref={wrapperRef} className="pointer-events-none size-full" />
				<button
					type="button"
					onClick={handleOverlayClick}
					aria-label={
						isPlaying
							? m["videos.dictation.playback.pause"]()
							: m["videos.practice.video.play"]()
					}
					className="absolute inset-0 flex cursor-pointer items-center justify-center bg-transparent focus-visible:outline-3 focus-visible:outline-offset-[-3px] focus-visible:outline-ring"
				>
					<span
						aria-hidden="true"
						className={cn(
							"btn btn-primary inline-flex size-14 items-center justify-center rounded-full p-0 transition-opacity",
							isPlaying
								? "opacity-0 group-hover:opacity-90 group-focus-within:opacity-90"
								: "opacity-100",
						)}
					>
						{isPlaying ? (
							<Pause className="size-6" />
						) : (
							<Play className="size-6" />
						)}
					</span>
				</button>
			</div>
		);
	},
);
