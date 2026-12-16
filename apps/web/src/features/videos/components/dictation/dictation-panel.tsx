import { cn } from "cn";
import {
	Check,
	ChevronLeft,
	ChevronRight,
	Eye,
	Pause,
	Play,
	RotateCw,
	X,
} from "lucide-react";
import {
	type ComponentProps,
	type ReactNode,
	useId,
	useRef,
	useState,
} from "react";
import {
	AlertDialog,
	AlertDialogAction,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
	AlertDialogTrigger,
} from "#/components/ui/alert-dialog";
import { Button } from "#/components/ui/button";
import { Input } from "#/components/ui/input";
import { Textarea } from "#/components/ui/textarea";
import { ToggleGroup, ToggleGroupItem } from "#/components/ui/toggle-group";
import {
	PlayerTools,
	ToolbarButton,
} from "#/features/videos/components/player-tools";
import {
	type checkDictation,
	type DictationLevel,
	dictationInputWords,
	maskWord,
	normalizeWord,
	splitWords,
} from "#/features/videos/dictation";
import { m } from "#/paraglide/messages";

const levelItemClass =
	"h-6 rounded-sm! px-2 text-xs font-semibold data-[state=on]:bg-primary data-[state=on]:text-primary-foreground disabled:data-[state=on]:opacity-100";

const LEVEL_DESCRIPTION: Record<DictationLevel, () => string> = {
	easy: () => m["videos.dictation.level.description.easy"](),
	normal: () => m["videos.dictation.level.description.normal"](),
	hard: () => m["videos.dictation.level.description.hard"](),
};

export function DictationPanel({
	slots,
	draft,
	answers = [],
	revealed,
	completed,
	level,
	hasCompletedProgress,
	finished,
	showCorrect,
	isPlaying,
	onLevel,
	onAnswers,
	onCheck,
	onRevealAll,
	onDraftChange,
	onReveal,
	speed,
	rates,
	onPrev,
	onReplaySentence,
	onPlaySentence,
	onNextSentence,
	onSpeed,
	onSettings,
	onShortcuts,
	children,
}: {
	slots: ReturnType<typeof checkDictation>["slots"];
	draft: string;
	answers?: string[];
	revealed: number[];
	completed: boolean;
	level: DictationLevel;
	hasCompletedProgress: boolean;
	finished: boolean;
	showCorrect: boolean;
	isPlaying: boolean;
	onLevel: (level: DictationLevel) => void;
	onAnswers: (answers: string[]) => void;
	onCheck: () => boolean;
	onRevealAll: () => void;
	onDraftChange: (draft: string) => void;
	onReveal: (positions: number[]) => void;
	speed: number;
	rates: number[];
	onPrev?: () => void;
	onReplaySentence?: () => void;
	onPlaySentence?: () => void;
	onNextSentence?: () => void;
	onSpeed: (speed: number) => void;
	onSettings: () => void;
	onShortcuts: () => void;
	children?: ReactNode;
}) {
	const inputId = useId();
	const levelHintId = useId();
	const [composition, setComposition] = useState<string | null>(null);
	const [checkedAttempt, setCheckedAttempt] = useState(false);
	const [pendingLevel, setPendingLevel] = useState<DictationLevel | null>(null);
	const inputs = useRef<Array<HTMLInputElement | null>>([]);
	const blankCount = slots.filter(
		(slot) => slot.blankIndex !== undefined,
	).length;
	const showFeedback = completed || showCorrect || checkedAttempt;

	const focusEditable = (
		fromIndex: number,
		direction: "next" | "prev",
		wrap = false,
	) => {
		if (direction === "next") {
			for (let i = fromIndex + 1; i < blankCount; i++) {
				const node = inputs.current[i];
				if (node) {
					node.focus();
					return;
				}
			}
			if (wrap) {
				for (let i = 0; i < fromIndex; i++) {
					const node = inputs.current[i];
					if (node) {
						node.focus();
						return;
					}
				}
			}
			return;
		}
		for (let i = fromIndex - 1; i >= 0; i--) {
			const node = inputs.current[i];
			if (node) {
				node.focus();
				return;
			}
		}
	};

	const updateAnswers = (
		index: number,
		values: string[],
		coreWord?: string,
	) => {
		setCheckedAttempt(false);
		const next = Array.from({ length: blankCount }, (_, i) => answers[i] ?? "");
		for (const [offset, value] of values.entries()) {
			if (index + offset < blankCount) next[index + offset] = value;
		}
		onAnswers(next);
		if (
			showCorrect &&
			values.length === 1 &&
			coreWord &&
			splitWords(values[0]).length === 1 &&
			normalizeWord(values[0]) === normalizeWord(coreWord)
		) {
			window.requestAnimationFrame(() => focusEditable(index, "next", true));
		}
	};

	const handleCheck = () => {
		const passed = onCheck();
		if (passed) {
			setCheckedAttempt(false);
			return;
		}
		setCheckedAttempt(true);
		if (level !== "hard") {
			const firstWrong = slots.find(
				(slot) =>
					slot.blankIndex !== undefined &&
					!revealed.includes(slot.position) &&
					slot.status !== "correct",
			);
			if (firstWrong?.blankIndex !== undefined) {
				inputs.current[firstWrong.blankIndex]?.focus();
			}
		}
	};

	const handleRevealSlot = (position: number, blankIndex?: number) => {
		setCheckedAttempt(false);
		onReveal([position]);
		if (blankIndex !== undefined) {
			window.requestAnimationFrame(() =>
				focusEditable(blankIndex, "next", true),
			);
		}
	};

	const wordSlots = slots.map((slot, index) => ({
		...slot,
		position: index,
		id: `word-${index}`,
		revealed: revealed.includes(index),
	}));

	return (
		<section className="surface-card flex flex-col gap-2.5 p-3">
			<div className="flex flex-col items-center gap-1">
				<ToggleGroup
					type="single"
					value={level}
					disabled={finished}
					aria-describedby={levelHintId}
					onValueChange={(value) => {
						if (value !== "easy" && value !== "normal" && value !== "hard")
							return;
						if (value === level) return;
						if (hasCompletedProgress) {
							setPendingLevel(value);
							return;
						}
						onLevel(value);
					}}
					aria-label={m["videos.dictation.level.label"]()}
					className="mx-auto rounded-md border border-border bg-muted p-0.5"
				>
					<ToggleGroupItem value="easy" className={levelItemClass}>
						{m["videos.dictation.level.easy"]()}
					</ToggleGroupItem>
					<ToggleGroupItem value="normal" className={levelItemClass}>
						{m["videos.dictation.level.normal"]()}
					</ToggleGroupItem>
					<ToggleGroupItem value="hard" className={levelItemClass}>
						{m["videos.dictation.level.hard"]()}
					</ToggleGroupItem>
				</ToggleGroup>
				<p
					id={levelHintId}
					className="text-center text-xs text-muted-foreground"
				>
					{LEVEL_DESCRIPTION[level]()}
				</p>
			</div>

			<AlertDialog
				open={pendingLevel !== null}
				onOpenChange={(open) => {
					if (!open) setPendingLevel(null);
				}}
			>
				<AlertDialogContent>
					<AlertDialogHeader>
						<AlertDialogTitle>
							{m["videos.dictation.level.switchTitle"]()}
						</AlertDialogTitle>
						<AlertDialogDescription>
							{m["videos.dictation.level.switchConfirm"]()}
						</AlertDialogDescription>
					</AlertDialogHeader>
					<AlertDialogFooter>
						<AlertDialogCancel>
							{m["common.actions.cancel"]()}
						</AlertDialogCancel>
						<AlertDialogAction
							onClick={() => {
								if (pendingLevel) onLevel(pendingLevel);
								setPendingLevel(null);
							}}
						>
							{m["videos.dictation.level.switchAction"]()}
						</AlertDialogAction>
					</AlertDialogFooter>
				</AlertDialogContent>
			</AlertDialog>

			<div className="flex flex-wrap items-center rounded-xl border border-border bg-muted/40 p-1">
				<ToolbarButton
					icon={ChevronLeft}
					label={m["videos.practice.player.prev"]()}
					onClick={onPrev}
				/>
				<ToolbarButton
					icon={RotateCw}
					label={m["videos.practice.player.replay"]()}
					onClick={onReplaySentence}
				/>
				<ToolbarButton
					icon={isPlaying ? Pause : Play}
					label={
						isPlaying
							? m["videos.dictation.playback.pause"]()
							: m["videos.practice.player.play"]()
					}
					onClick={onPlaySentence}
				/>
				<ToolbarButton
					icon={ChevronRight}
					label={m["videos.practice.player.next"]()}
					onClick={onNextSentence}
				/>
				<span className="ml-auto" />
				<PlayerTools
					speed={speed}
					rates={rates}
					onSelectSpeed={onSpeed}
					onSettings={onSettings}
					onShortcuts={onShortcuts}
				/>
			</div>

			{level === "hard" ? (
				<>
					{!completed ? (
						<div className="relative rounded-xl border border-primary bg-card px-3 pt-2 shadow-sm focus-within:ring-2 focus-within:ring-ring/30">
							<label htmlFor={inputId} className="block">
								<span className="text-xs font-bold uppercase tracking-wide text-muted-foreground">
									{m["videos.dictation.input.hint"]()}
								</span>
								<Textarea
									id={inputId}
									value={composition ?? draft}
									onCompositionStart={(event) =>
										setComposition(event.currentTarget.value)
									}
									onCompositionEnd={(event) => {
										setComposition(null);
										setCheckedAttempt(false);
										onDraftChange(event.currentTarget.value);
									}}
									onChange={(event) => {
										const value = event.currentTarget.value;
										if (composition !== null) {
											setComposition(value);
										} else {
											setCheckedAttempt(false);
											onDraftChange(value);
										}
									}}
									onKeyDown={(event) => {
										if (event.nativeEvent.isComposing) return;
										if (event.key === "Enter" && !event.shiftKey) {
											event.preventDefault();
											if (!showCorrect) {
												handleCheck();
											}
										}
									}}
									rows={4}
									className="min-h-24 resize-none border-0 bg-transparent px-0 pt-1 pr-7 pb-3 shadow-none focus-visible:ring-0 dark:bg-transparent"
									autoComplete="off"
									autoCapitalize="off"
									spellCheck={false}
								/>
							</label>
						</div>
					) : null}
					<ul className="flex flex-wrap gap-1.5">
						{wordSlots.map((slot) => {
							const correct =
								!slot.revealed && (completed || slot.status === "correct");
							const incorrect =
								!correct &&
								!slot.revealed &&
								(slot.status === "incorrect" ||
									(checkedAttempt && slot.status === "empty"));
							const visible =
								completed ||
								slot.revealed ||
								(correct && (showCorrect || checkedAttempt));
							const resolved =
								completed || slot.revealed || (correct && showCorrect);
							const status =
								showFeedback && correct
									? m["videos.dictation.feedback.correct"]()
									: slot.revealed
										? m["videos.dictation.feedback.revealed"]()
										: showFeedback && incorrect
											? m["videos.dictation.feedback.incorrect"]()
											: undefined;
							const chipClass = cn(
								"inline-flex items-center gap-1 rounded-sm border border-border bg-card px-2 py-1 font-mono text-xs tracking-widest transition-colors",
								showFeedback &&
									correct &&
									"border-green-600/40 bg-green-600/10 text-green-700 dark:text-green-400",
								showFeedback &&
									incorrect &&
									"border-destructive/40 bg-destructive/10 text-destructive",
								slot.revealed &&
									!correct &&
									"border-primary/40 bg-primary/10 text-primary",
							);
							if (resolved) {
								return (
									<li key={slot.id}>
										<span className={chipClass}>
											{visible ? slot.word : maskWord(slot.word)}
											{showFeedback && correct ? (
												<Check aria-hidden="true" className="size-3" />
											) : null}
											{slot.revealed && !correct ? (
												<Eye aria-hidden="true" className="size-3" />
											) : null}
											{status ? (
												<span className="sr-only"> {status}</span>
											) : null}
										</span>
									</li>
								);
							}
							return (
								<li key={slot.id}>
									<button
										type="button"
										onClick={() => handleRevealSlot(slot.position)}
										aria-label={m["videos.dictation.hints.reveal"]({
											index: slot.position + 1,
										})}
										title={m["videos.dictation.hints.reveal"]({
											index: slot.position + 1,
										})}
										className={cn(
											chipClass,
											"group cursor-pointer hover:border-primary/60 hover:bg-primary/5 focus-visible:outline-2 focus-visible:outline-ring",
										)}
									>
										<span>{visible ? slot.word : maskWord(slot.word)}</span>
										{showFeedback && correct ? (
											<Check aria-hidden="true" className="size-3" />
										) : showFeedback && incorrect ? (
											<X aria-hidden="true" className="size-3" />
										) : (
											<Eye
												aria-hidden="true"
												className="size-3 text-muted-foreground opacity-50 transition-opacity group-hover:opacity-100 group-focus-visible:opacity-100"
											/>
										)}
										{status ? <span className="sr-only"> {status}</span> : null}
									</button>
								</li>
							);
						})}
					</ul>
				</>
			) : (
				<ul className="flex flex-wrap items-baseline gap-x-1.5 gap-y-2 rounded-xl border border-border bg-card/50 p-3 leading-relaxed">
					{wordSlots.map((slot) => {
						const index = slot.blankIndex;
						if (index === undefined) {
							return (
								<li
									key={slot.id}
									className="text-sm text-foreground sm:text-base"
								>
									{slot.word}
								</li>
							);
						}
						const correct =
							!slot.revealed && (completed || slot.status === "correct");
						const incorrect =
							!correct &&
							!slot.revealed &&
							(slot.status === "incorrect" ||
								(checkedAttempt && slot.status === "empty"));
						const locked =
							completed || slot.revealed || (correct && showCorrect);
						const status =
							showFeedback && correct
								? m["videos.dictation.feedback.correct"]()
								: slot.revealed
									? m["videos.dictation.feedback.revealed"]()
									: showFeedback && incorrect
										? m["videos.dictation.feedback.incorrect"]()
										: undefined;

						if (locked) {
							return (
								<li
									key={slot.id}
									className="inline-flex items-baseline gap-0.5 text-sm sm:text-base"
								>
									{slot.leading ? <span>{slot.leading}</span> : null}
									<span
										className={cn(
											"inline-flex items-center gap-1 rounded-md border px-2 py-0.5 font-medium",
											correct &&
												"border-green-600/40 bg-green-600/10 text-green-700 dark:text-green-400",
											slot.revealed &&
												!correct &&
												"border-primary/40 bg-primary/10 text-primary",
										)}
									>
										<span>{slot.core}</span>
										{correct ? (
											<Check aria-hidden="true" className="size-3.5" />
										) : null}
										{slot.revealed && !correct ? (
											<Eye aria-hidden="true" className="size-3.5" />
										) : null}
										{status ? <span className="sr-only"> {status}</span> : null}
									</span>
									{slot.trailing ? <span>{slot.trailing}</span> : null}
								</li>
							);
						}

						return (
							<li
								key={slot.id}
								className="inline-flex max-w-full items-baseline gap-0.5 text-sm sm:text-base"
							>
								{slot.leading ? <span>{slot.leading}</span> : null}
								<span className="group relative inline-flex max-w-full min-w-0 items-center">
									<BlankInput
										ref={(node) => {
											inputs.current[index] = node;
										}}
										aria-label={m["videos.dictation.input.word"]({
											index: slot.position + 1,
										})}
										value={answers[index] ?? ""}
										className={cn(
											"h-8 min-w-16 px-2.5 pr-7 font-mono text-sm md:text-sm",
											showFeedback &&
												correct &&
												"border-green-600/60 bg-green-600/10 text-green-700 dark:text-green-400",
											showFeedback &&
												incorrect &&
												"border-destructive/60 bg-destructive/10 text-destructive",
										)}
										onAnswer={(value) =>
											updateAnswers(index, [value], slot.core)
										}
										onKeyDown={(event) => {
											if (event.nativeEvent.isComposing) return;
											if (event.key === " ") {
												event.preventDefault();
												if (event.currentTarget.value.trim() !== "") {
													focusEditable(index, "next");
												}
											}
											if (
												event.key === "Backspace" &&
												event.currentTarget.value === ""
											) {
												event.preventDefault();
												focusEditable(index, "prev");
											}
											if (event.key === "Enter") {
												event.preventDefault();
												if (!showCorrect) {
													handleCheck();
												}
											}
										}}
										onPaste={(event) => {
											event.preventDefault();
											const words = dictationInputWords(
												event.clipboardData.getData("text"),
											);
											if (words.length) updateAnswers(index, words);
										}}
									/>
									<button
										type="button"
										tabIndex={-1}
										onMouseDown={(event) => event.preventDefault()}
										onClick={() => handleRevealSlot(slot.position, index)}
										aria-label={m["videos.dictation.hints.reveal"]({
											index: slot.position + 1,
										})}
										title={m["videos.dictation.hints.reveal"]({
											index: slot.position + 1,
										})}
										className="absolute right-1 inline-flex size-5 items-center justify-center rounded-sm text-muted-foreground opacity-0 transition-opacity hover:text-primary focus-visible:opacity-100 group-hover:opacity-100 group-focus-within:opacity-100"
									>
										<Eye className="size-3.5" />
									</button>
								</span>
								{slot.trailing ? <span>{slot.trailing}</span> : null}
								{status ? <span className="sr-only"> {status}</span> : null}
							</li>
						);
					})}
				</ul>
			)}

			{!completed && !showCorrect ? (
				<div className="flex flex-col gap-1.5">
					<Button
						type="button"
						onClick={handleCheck}
						className="btn btn-secondary w-full uppercase"
					>
						<Check data-icon="inline-start" />
						{m["videos.dictation.check.submit"]()}
					</Button>
					{checkedAttempt ? (
						<output className="text-xs font-medium text-destructive">
							{m["videos.dictation.check.incomplete"]()}
						</output>
					) : null}
				</div>
			) : null}

			<output
				className={cn(
					"text-sm font-medium text-green-700 dark:text-green-400",
					!completed && "sr-only",
				)}
			>
				{completed ? m["videos.dictation.feedback.completed"]() : null}
			</output>
			{children}
			{!completed ? (
				<>
					<p className="text-xs text-muted-foreground">
						{m["videos.dictation.hints.note"]()}
					</p>
					<AlertDialog>
						<AlertDialogTrigger asChild>
							<Button type="button" className="btn btn-accent w-full uppercase">
								{m["videos.dictation.hints.revealAll"]()}
							</Button>
						</AlertDialogTrigger>
						<AlertDialogContent>
							<AlertDialogHeader>
								<AlertDialogTitle>
									{m["videos.dictation.hints.revealAll"]()}
								</AlertDialogTitle>
								<AlertDialogDescription>
									{m["videos.dictation.hints.confirm"]()}
								</AlertDialogDescription>
							</AlertDialogHeader>
							<AlertDialogFooter>
								<AlertDialogCancel>
									{m["common.actions.cancel"]()}
								</AlertDialogCancel>
								<AlertDialogAction onClick={onRevealAll}>
									{m["videos.dictation.hints.submit"]()}
								</AlertDialogAction>
							</AlertDialogFooter>
						</AlertDialogContent>
					</AlertDialog>
				</>
			) : null}
			<Button
				type="button"
				onClick={onNextSentence}
				disabled={!onNextSentence}
				className="btn btn-primary w-full uppercase"
			>
				{m["videos.dictation.next"]()}
				<ChevronRight data-icon="inline-end" />
			</Button>
		</section>
	);
}

function BlankInput({
	value,
	onAnswer,
	className,
	...props
}: ComponentProps<typeof Input> & {
	value: string;
	onAnswer: (value: string) => void;
}) {
	const [composition, setComposition] = useState<string | null>(null);
	const displayValue = composition ?? value;
	return (
		<span className="inline-grid max-w-full min-w-0 items-center">
			<span
				aria-hidden="true"
				className="pointer-events-none invisible col-start-1 row-start-1 whitespace-pre border border-transparent px-2.5 pr-7 font-mono text-sm"
			>
				{displayValue || " "}
			</span>
			<Input
				{...props}
				value={displayValue}
				className={cn("col-start-1 row-start-1", className)}
				autoComplete="off"
				autoCapitalize="off"
				spellCheck={false}
				onCompositionStart={(event) =>
					setComposition(event.currentTarget.value)
				}
				onCompositionEnd={(event) => {
					setComposition(null);
					onAnswer(event.currentTarget.value);
				}}
				onChange={(event) => {
					if (composition !== null) setComposition(event.currentTarget.value);
					else onAnswer(event.currentTarget.value);
				}}
			/>
		</span>
	);
}
