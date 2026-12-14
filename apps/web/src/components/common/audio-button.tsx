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
};

/** Plays a real word MP3 when one exists, else the device voice. */
export function AudioButton({
	label = m["common.audio.playPronunciation"](),
	className,
	src,
	word,
	accent = "us",
	onPlay,
}: AudioButtonProps) {
	const [playing, setPlaying] = useState(false);
	const audioRef = useRef<HTMLAudioElement | null>(null);

	const stop = useCallback(() => {
		audioRef.current?.pause();
		window.speechSynthesis?.cancel();
		setPlaying(false);
	}, []);

	useEffect(() => () => stop(), [stop]);

	const currentSrc = useRef(src);
	// A different word must not keep playing the previous file.
	useEffect(() => {
		if (currentSrc.current === src) return;
		currentSrc.current = src;
		audioRef.current?.pause();
		audioRef.current = null;
		setPlaying(false);
	}, [src]);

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

	const toggle = () => {
		if (playing) {
			stop();
			return;
		}
		if (src) {
			const element =
				audioRef.current ??
				new Audio(APP_ROUTES.MEDIA.DETAIL.replace("$", src));
			audioRef.current = element;
			let fellBack = false;
			const fallback = () => {
				if (fellBack) return;
				fellBack = true;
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
			onClick={toggle}
		>
			{playing ? <Loader2Icon className="animate-spin" /> : <Volume2 />}
		</Button>
	);
}
