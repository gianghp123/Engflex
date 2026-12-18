import type {
	CoachingTip,
	MispronouncedWord,
	ReferencePhone,
} from "@engflex/contracts";
import { cn } from "cn";
import { Pause, Play } from "lucide-react";
import { useRef, useState } from "react";
import { AudioButton } from "#/components/common/audio-button";
import { MoMascot, type MoVariant } from "#/components/common/mo-mascot";
import { ProgressBar } from "#/components/common/progress-bar";
import { Button } from "#/components/ui/button";
import { ArticulationView } from "#/features/vocabulary/articulation/articulation-view";
import { ipaPhones } from "#/features/vocabulary/articulation/poses";
import { ensureWordAudio } from "#/features/vocabulary/service";
import { m } from "#/paraglide/messages";
import { CurvesSection } from "./curves-section";

/**
 * PronunciationView is the subset every feedback surface can provide. A
 * read-aloud attempt supplies the full engine result; a targeted re-speak
 * supplies only score/errors/tip, so the recipe bars disappear rather than
 * inventing 100%.
 */
export interface PronunciationView {
	score: number;
	errors?: MispronouncedWord[] | null;
	phonemeErrorRate?: number | null;
	wordErrorRate?: number | null;
	referencePhones?: ReferencePhone[] | null;
	totalErrors?: number | null;
	tip?: string | null;
	modelCurve?: number[] | null;
	learnerCurve?: number[] | null;
	prosody?: { f0: number[]; energy: number[] } | null;
}

/** Go nil slices arrive as `null` — every list below null-guards before use. */
function errorEntries(result: PronunciationView): MispronouncedWord[] {
	return result.errors ?? [];
}

/**
 * Coaching tips arrive as closed codes (enums.CoachingTip) so the prose
 * follows the current UI locale, including results rehydrated after a reload.
 * Unknown values (legacy rows persisted as English prose) fall through to the
 * generic coach line instead of leaking English into a localized panel.
 */
const TIP_MESSAGES: Record<CoachingTip, () => string> = {
	final_consonant: () => m["lessons.speaking.tips.finalConsonant"](),
	theta_to_t: () => m["lessons.speaking.tips.thetaToT"](),
	eth_to_d: () => m["lessons.speaking.tips.ethToD"](),
	esh_to_s: () => m["lessons.speaking.tips.eshToS"](),
	ch_to_tr: () => m["lessons.speaking.tips.chToTr"](),
	l_to_n: () => m["lessons.speaking.tips.lToN"](),
	ng_to_n: () => m["lessons.speaking.tips.ngToN"](),
	v_to_w: () => m["lessons.speaking.tips.vToW"](),
	z_to_s: () => m["lessons.speaking.tips.zToS"](),
	b_to_p: () => m["lessons.speaking.tips.bToP"](),
	f_to_p: () => m["lessons.speaking.tips.fToP"](),
	long_i_to_short_i: () => m["lessons.speaking.tips.longIToShortI"](),
	ae_to_e: () => m["lessons.speaking.tips.aeToE"](),
	t_to_k: () => m["lessons.speaking.tips.tToK"](),
	t_to_p: () => m["lessons.speaking.tips.tToP"](),
	d_to_w: () => m["lessons.speaking.tips.dToW"](),
	ng_to_l: () => m["lessons.speaking.tips.ngToL"](),
};

function localizedTip(code: string | null | undefined): string | null {
	if (!code) return null;
	const resolve = TIP_MESSAGES[code as CoachingTip] as
		| (() => string)
		| undefined;
	return resolve ? resolve() : null;
}

/**
 * Coaching bubble: the localized server tip wins; a clean attempt gets the
 * positive default (same `>= 70` boundary as the "Near model" band); a flagged
 * attempt with no matching rule falls back to the generic prompt. Ranking and
 * word-highlighting live in the chips below, not in this string.
 */
function coachingMessage(
	score: number,
	errors: MispronouncedWord[],
	tipCode: string | null | undefined,
): string {
	const tip = localizedTip(tipCode);
	if (tip) return tip;
	if (errors.length === 0) {
		return score >= 70
			? m["lessons.speaking.coachCorrect"]()
			: m["lessons.speaking.coachNone"]();
	}
	return m["lessons.speaking.coachFlagged"]();
}

/**
 * Mo's face follows the coaching story: flagged words get the coach's
 * thinking pose (or the puzzled face when nothing was heard at all), a clean
 * attempt gets approval — cheer for a near-model score, a thumbs up above the
 * 70 band, a soft smile below it. No sad/tears: Mo is a coach, not a judge.
 */
function moVariant(score: number, errors: MispronouncedWord[]): MoVariant {
	if (errors.length > 0) {
		return errors.some((error) => error.heard.length > 0)
			? "thinking"
			: "confused";
	}
	if (score >= 85) return "cheer";
	return score >= 70 ? "thumbsup" : "nice";
}

function bandLabel(score: number): string {
	if (score >= 70) return m["lessons.speaking.bandNearModel"]();
	if (score >= 50) return m["lessons.speaking.bandGettingThere"]();
	if (score >= 30) return m["lessons.speaking.bandKeepPracticing"]();
	return m["lessons.speaking.bandHardToRecognize"]();
}

function clampPct(value: number): number {
	if (!Number.isFinite(value)) return 0;
	return Math.min(100, Math.max(0, Math.round(value)));
}

type ChipStatus = "good" | "error" | "missing";

interface WordChip {
	key: string;
	display: string;
	status: ChipStatus;
	/** Target IPA (`/…/`) — same source as Mo's message — or null when unknown. */
	subline: string | null;
	/** Target IPA without slashes, for the articulation widget. */
	expectedIpa: string | null;
}

/** Strip punctuation for matching only — the display token keeps it. */
function stripWord(token: string): string {
	return token.replace(/[^\p{L}\p{N}'’]+/gu, "");
}

/**
 * One chip per reference word (transcript order): joined to errors and to
 * `referencePhones` by lowercased word. Every chip carries the word's target
 * IPA (same source as Mo's message). Pill tint carries the status: red = error
 * entry, gray = not heard at all, blue = good.
 */
function buildChips(
	referenceText: string,
	errors: MispronouncedWord[],
	referencePhones: ReferencePhone[],
): WordChip[] {
	const byWord = new Map<string, MispronouncedWord>();
	for (const error of errors) {
		const key = error.word.toLowerCase();
		if (!byWord.has(key)) byWord.set(key, error);
	}
	const phonesByWord = new Map<string, string>();
	for (const entry of referencePhones) {
		const key = entry.word.toLowerCase();
		if (!phonesByWord.has(key)) phonesByWord.set(key, entry.phones);
	}
	return referenceText
		.split(/\s+/)
		.filter((token) => token.length > 0)
		.map((token, index) => {
			const match = stripWord(token).toLowerCase();
			// Duplicate words recur, so the index disambiguates identical keys.
			const key = `${token}-${index}`;
			if (match.length === 0) {
				return {
					key,
					display: token,
					status: "good" as ChipStatus,
					subline: null,
					expectedIpa: null,
				};
			}
			const error = byWord.get(match) ?? null;
			const expected = phonesByWord.get(match) || error?.expected || "";
			const subline = expected.length > 0 ? `/${expected}/` : null;
			if (!error) {
				return {
					key,
					display: token,
					status: "good" as ChipStatus,
					subline,
					expectedIpa: expected || null,
				};
			}
			if (error.heard.length === 0) {
				return {
					key,
					display: token,
					status: "missing" as ChipStatus,
					subline,
					expectedIpa: expected || null,
				};
			}
			return {
				key,
				display: token,
				status: "error" as ChipStatus,
				subline,
				expectedIpa: expected || null,
			};
		});
}

const CHIP_TONE: Record<ChipStatus, string> = {
	good: "bg-accuracy-tint",
	error: "bg-ai-coral-tint",
	missing: "bg-muted",
};

function chipLabel(chip: WordChip): string {
	return stripWord(chip.display) || chip.display;
}

function SelfPlayback({ url }: { url: string }) {
	const ref = useRef<HTMLAudioElement | null>(null);
	const [playing, setPlaying] = useState(false);
	return (
		<div className="flex-1">
			{/* biome-ignore lint/a11y/useMediaCaption: learner's own recording — no caption track exists; the reference sentence renders as transcript chips above. */}
			<audio
				ref={ref}
				src={url}
				preload="metadata"
				onEnded={() => setPlaying(false)}
			/>
			<Button
				type="button"
				className="btn btn-accent w-full"
				onClick={() => {
					const audio = ref.current;
					if (!audio) return;
					if (playing) {
						audio.pause();
						setPlaying(false);
					} else {
						audio.currentTime = 0;
						void audio.play().then(
							() => setPlaying(true),
							() => setPlaying(false),
						);
					}
				}}
			>
				{playing ? <Pause className="size-4" /> : <Play className="size-4" />}
				{m["lessons.speaking.listenSelf"]()}
			</Button>
		</div>
	);
}

/**
 * Mo coach panel: coaching bubble, score + band, recipe bars, sentence ribbon
 * with every reference word, one focused correction card (word + IPA +
 * articulation mouth/tongue), curves section, and playback/next actions.
 * Never shows acousticDistance, raw error rates, confidence numbers, or the
 * ASR transcript. Flagged words carry the actionable detail; good words stay
 * in the ribbon and the correction card shows the selected flagged word.
 */
export function PronunciationPanel({
	result,
	referenceText,
	selfAudioUrl,
}: {
	result: PronunciationView;
	referenceText: string;
	selfAudioUrl: string | null;
}) {
	const errors = errorEntries(result);
	const score = Number.isFinite(result.score) ? result.score : 0;
	const chips = buildChips(referenceText, errors, result.referencePhones ?? []);
	const flaggedChips = chips.filter((chip) => chip.status !== "good");
	const [selectedKey, setSelectedKey] = useState<string | null>(null);
	const [playId, setPlayId] = useState(0);
	const selectedIndex = flaggedChips.findIndex(
		(chip) => chip.key === selectedKey,
	);
	const activeIndex = selectedIndex >= 0 ? selectedIndex : 0;
	const active = flaggedChips[activeIndex] ?? null;
	const activeArticulation = active?.expectedIpa
		? ipaPhones(active.expectedIpa)
		: [];
	const activeWord = active ? chipLabel(active) : "";
	const resetKey = `${result.score}-${errors.length}`;

	// Recipe bars only when the source supplied rates — a re-speak response
	// omits them, and 100% would be a lie.
	const hasRates =
		Number.isFinite(result.phonemeErrorRate) &&
		Number.isFinite(result.wordErrorRate);
	const sounds = hasRates
		? clampPct(100 * (1 - (result.phonemeErrorRate ?? 0)))
		: 0;
	const words = hasRates
		? clampPct(100 * (1 - (result.wordErrorRate ?? 0)))
		: 0;
	const totalErrors = result.totalErrors ?? errors.length;
	const showTotal = totalErrors > errors.length;
	// Re-speak carries one top-level tip; a read-aloud result carries per-error
	// tips, with the first engine-ordered error used as fallback.
	const tipCode = result.tip ?? errors[0]?.tip;

	function selectChip(chip: WordChip) {
		setSelectedKey(chip.key);
		setPlayId((value) => value + 1);
	}

	function selectNextWord() {
		const next = flaggedChips[(activeIndex + 1) % flaggedChips.length];
		if (next) selectChip(next);
	}

	return (
		<div className="surface-card flex flex-col gap-4 p-5">
			<div className="flex items-start gap-2.5">
				<MoMascot variant={moVariant(score, errors)} size={44} />
				<p className="bubble bubble-partner min-w-0 flex-1 text-[15px]">
					{coachingMessage(score, errors, tipCode)}
				</p>
			</div>
			<div>
				<div className="flex flex-wrap items-baseline gap-x-2">
					<span className="text-sm font-bold text-muted-foreground">
						{m["lessons.speaking.scoreLabel"]()}
					</span>
					<span className="text-2xl font-bold text-foreground">
						{Math.round(score)} / 100
					</span>
					<span className="text-sm font-medium text-muted-foreground">
						· {bandLabel(score)}
					</span>
				</div>
				{hasRates ? (
					<div className="mt-2 flex flex-col gap-2">
						<div>
							<div className="flex items-baseline justify-between text-xs font-medium text-muted-foreground">
								<span>{m["lessons.speaking.soundsLabel"]()}</span>
								<span>{sounds}</span>
							</div>
							<ProgressBar value={sounds} tone="accuracy" />
						</div>
						<div>
							<div className="flex items-baseline justify-between text-xs font-medium text-muted-foreground">
								<span>{m["lessons.speaking.wordsLabel"]()}</span>
								<span>{words}</span>
							</div>
							<ProgressBar value={words} tone="primary" />
						</div>
					</div>
				) : null}
				{showTotal ? (
					<p className="mt-2 text-xs font-medium text-muted-foreground">
						{m["lessons.speaking.showingErrors"]({
							shown: errors.length,
							total: totalErrors,
						})}
					</p>
				) : null}
			</div>
			<div className="flex flex-col gap-2">
				<div className="flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1">
					<span className="text-xs font-bold text-foreground">
						{m["lessons.speaking.yourSentence"]()}
					</span>
					{flaggedChips.length > 0 ? (
						<span className="text-[11px] font-semibold text-muted-foreground">
							{m["lessons.speaking.wordMouthHint"]()}
						</span>
					) : null}
				</div>
				<div className="flex flex-wrap items-center gap-1.5">
					{chips.map((chip) => {
						const isFlagged = chip.status !== "good";
						const isActive = active?.key === chip.key;
						const className = cn(
							"inline-flex items-center rounded-lg px-2 py-1 text-[13px] font-bold text-foreground",
							CHIP_TONE[chip.status],
							isActive &&
								"outline-2 outline-offset-1 outline-ai-coral focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring",
						);
						return isFlagged ? (
							<button
								key={chip.key}
								type="button"
								aria-pressed={isActive}
								onClick={() => selectChip(chip)}
								className={cn(className, "cursor-pointer transition")}
							>
								{chip.display}
							</button>
						) : (
							<span key={chip.key} className={className}>
								{chip.display}
							</span>
						);
					})}
				</div>
			</div>
			{active ? (
				<div className="flex flex-col gap-2">
					<div className="flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1">
						<span className="text-xs font-bold text-foreground">
							{m["lessons.speaking.needsWork"]({ count: flaggedChips.length })}
						</span>
						{flaggedChips.length > 1 ? (
							<span className="text-[11px] font-semibold text-muted-foreground">
								{activeIndex + 1}/{flaggedChips.length}
							</span>
						) : null}
					</div>
					{flaggedChips.length > 1 ? (
						<div className="flex flex-wrap items-center gap-1.5">
							{flaggedChips.map((chip, index) => {
								const isActiveTab = index === activeIndex;
								return (
									<button
										key={chip.key}
										type="button"
										aria-pressed={isActiveTab}
										onClick={() => selectChip(chip)}
										className={cn(
											"inline-flex cursor-pointer items-center gap-1.5 rounded-full border-2 px-2.5 py-0.5 text-xs font-bold transition focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring",
											isActiveTab
												? "border-primary bg-primary text-primary-foreground shadow-edge-primary-xs"
												: "border-border bg-card text-muted-foreground hover:border-primary",
										)}
									>
										{chipLabel(chip)}
									</button>
								);
							})}
						</div>
					) : null}
					<div
						className={cn(
							"grid gap-2 rounded-[16px] border-2 border-border bg-card p-2.5",
							activeArticulation.length > 0 &&
								"sm:grid-cols-[minmax(0,1fr)_auto] sm:items-center sm:gap-3",
						)}
					>
						<div className="flex min-w-0 flex-col gap-1">
							<div className="flex flex-wrap items-center gap-1">
								<span className="text-sm font-bold text-foreground">
									{activeWord}
								</span>
								<AudioButton
									key={`${active.key}-${resetKey}`}
									word={activeWord}
									onRequestSrc={() => ensureWordAudio(activeWord)}
									onPlay={() => setPlayId((value) => value + 1)}
									className="shrink-0"
								/>
								{active.subline ? (
									<span className="text-[11px] font-semibold text-muted-foreground">
										{active.subline}
									</span>
								) : null}
							</div>
						</div>
						{activeArticulation.length > 0 ? (
							<div className="pron-art flex flex-col items-center gap-1">
								<span className="text-[8px] font-bold tracking-wide text-muted-foreground uppercase">
									{m["lessons.speaking.mouthShape"]()}
								</span>
								<ArticulationView
									key={`${active.key}-${resetKey}`}
									phones={activeArticulation}
									playId={playId}
									holdPhones={activeArticulation}
								/>
							</div>
						) : null}
					</div>
				</div>
			) : null}
			<CurvesSection
				modelCurve={result.modelCurve ?? undefined}
				learnerCurve={result.learnerCurve ?? undefined}
				prosody={result.prosody ?? undefined}
			/>
			{selfAudioUrl || flaggedChips.length > 1 ? (
				<div className="flex flex-col gap-2 sm:flex-row">
					{selfAudioUrl ? <SelfPlayback url={selfAudioUrl} /> : null}
					{flaggedChips.length > 1 ? (
						<Button
							type="button"
							className="btn btn-primary w-full flex-1"
							onClick={selectNextWord}
						>
							{m["lessons.speaking.nextWord"]()}
						</Button>
					) : null}
				</div>
			) : null}
		</div>
	);
}
