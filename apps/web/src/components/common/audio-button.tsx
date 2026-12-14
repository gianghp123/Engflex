import { cn } from "cn";
import { Loader2Icon, Volume2 } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { APP_ROUTES } from "#/app/app-route";
import { Button } from "#/components/ui/button";
import { m } from "#/paraglide/messages";

type AudioButtonProps = {
	label?: string;
	className?: string;
	/** Media object key under the lesson-audio bucket, e.g. "vocab/run.mp3". */
	src?: string;
	/** speechSynthesis fallback text (defaults to the label). */
	word?: string;
	accent?: "us" | "uk";
	/** Called when playback actually starts (articulation sync). */
	onPlay?: () => void;
	/** Lazy source: synthesize/cache the media key on first click. */
	onRequestSrc?: () => Promise<string | undefined>;
};

/** Plays a real word MP3 when one exists, else the device voice. */
export function AudioButton({
	label = m["common.audio.playPronunciation"](),
	className,
	src,
	word,
	accent = "us",
	onPlay,
	onRequestSrc,
}: AudioButtonProps) {
	const [playing, setPlaying] = useState(false);
	const [resolvedSrc, setResolvedSrc] = useState(src);
	const audioRef = useRef<HTMLAudioElement | null>(null);
	const requestId = useRef(0);
	const currentSrc = useRef(src);
	const lastWord = useRef(word);

	const stop = useCallback(() => {
		requestId.current += 1;
		audioRef.current?.pause();
		window.speechSynthesis?.cancel();
		setPlaying(false);
	}, []);

	useEffect(() => () => stop(), [stop]);

	// A different word must not keep playing the previous file, nor inherit a
	// lazily generated key from the previous item.
	useEffect(() => {
		const wordChanged = lastWord.current !== word;
		lastWord.current = word;
		if (!wordChanged && currentSrc.current === src) return;
		currentSrc.current = src;
		requestId.current += 1;
		setResolvedSrc(src);
		audioRef.current?.pause();
		audioRef.current = null;
		setPlaying(false);
	}, [src, word]);

	const speak = useCallback(() => {
		if (!window.speechSynthesis) return;
		const lang = accent === "uk" ? "en-GB" : "en-US";
		const utter = new SpeechSynthesisUtterance(word ?? label);
		utter.lang = lang;
		const voice = window.speechSynthesis
			.getVoices()
			.find((candidate) => candidate.lang.startsWith(lang));
		if (voice) utter.voice = voice;
		utter.onend = () => setPlaying(false);
		utter.onerror = () => setPlaying(false);
		window.speechSynthesis.cancel();
		window.speechSynthesis.speak(utter);
		setPlaying(true);
		onPlay?.();
	}, [accent, label, onPlay, word]);

	const playSource = (source: string) => {
		const element =
			audioRef.current ??
			new Audio(APP_ROUTES.MEDIA.DETAIL.replace("$", source));
		audioRef.current = element;
		let fellBack = false;
		const fallback = () => {
			if (fellBack) return;
			fellBack = true;
			if (onRequestSrc) {
				setPlaying(true);
				void onRequestSrc()
					.then((next) => {
						if (next && next !== source) {
							setResolvedSrc(next);
							playSource(next);
							return;
						}
						setPlaying(false);
						speak();
					})
					.catch(() => {
						setPlaying(false);
						speak();
					});
				return;
			}
			setPlaying(false);
			speak();
		};
		element.onended = () => setPlaying(false);
		element.onerror = fallback;
		element.currentTime = 0;
		void element
			.play()
			.then(() => {
				setPlaying(true);
				onPlay?.();
			})
			.catch(fallback);
	};

	const toggle = async () => {
		if (playing) {
			stop();
			return;
		}
		let source = resolvedSrc ?? src;
		if (!source && onRequestSrc) {
			const mine = ++requestId.current;
			setPlaying(true);
			try {
				source = await onRequestSrc();
			} catch {
				source = undefined;
			}
			if (requestId.current !== mine) return;
			if (!source) {
				setPlaying(false);
				speak();
				return;
			}
			setResolvedSrc(source);
		}
		if (source) {
			playSource(source);
			return;
		}
		speak();
	};

	return (
		<Button
			type="button"
			variant="ghost"
			size="icon-sm"
			aria-label={label}
			className={cn("text-muted-foreground hover:text-primary", className)}
			onClick={() => void toggle()}
		>
			{playing ? <Loader2Icon className="animate-spin" /> : <Volume2 />}
		</Button>
	);
}
