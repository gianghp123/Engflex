import type { Turn } from "@engflex/contracts";
import { BackButton } from "#/components/common/back-button";
import { MoMascot } from "#/components/common/mo-mascot";
import { PageSplit } from "#/components/common/page-layout";
import { Button } from "#/components/ui/button";
import { ReportProblemDialog } from "#/features/voice/components/room/report-problem-dialog";
import { SurveyCard } from "#/features/voice/components/room/survey-card";
import { SessionSummaryCard } from "#/features/voice/components/session-summary-card";
import { PersistedTranscript } from "#/features/voice/components/transcript/persisted-transcript";
import type { AnalyzeControl } from "#/features/voice/components/transcript/turn-feedback";
import {
	useConversation,
	useRegenerateSummary,
	useScenario,
	useSessionSummary,
} from "#/features/voice/queries";
import { useExplanationLanguageValue } from "#/hooks/use-explanation-language";
import {
	languageDisplayName,
	languageNameEnglish,
} from "#/lib/language/language-label";
import { m } from "#/paraglide/messages";

/** Scene summary: what this session just was. The eyebrow frames it so a
 * bare title + objective never reads as a stray card. */
function SceneCard({
	title,
	body,
	label,
}: {
	title: string;
	body: string;
	label?: string;
}) {
	return (
		<section className="surface-card flex flex-col gap-1 p-5">
			<div className="flex items-center gap-3">
				<MoMascot variant="cheer" size={40} />

				<div className="flex flex-col gap-1">
					<p className="text-xs font-bold tracking-wide text-muted-foreground uppercase">
						{label ?? m["voice.room.scene.label"]()}
					</p>
					<h2 className="text-base font-bold tracking-tight text-foreground">
						{title}
					</h2>
				</div>
			</div>
			<p className="text-sm text-muted-foreground">{body}</p>
		</section>
	);
}

/**
 * A finished conversation renders its persisted transcript (review state)
 * with per-turn Analyze — no live session, no modal, no redirect. Two panes:
 * the transcript scrolls in the main column while a sticky recap rail
 * anchors the aside: scene card (scenario title + objective, or the
 * free-talk line), honest session stats + the way back, then the
 * post-session survey. Empty sessions skip the split: one centered card with the way
 * back. The room passes `conversationId` (query-backed); the DEV preview
 * passes `turns` fixtures instead.
 */
export function EndedReview({
	conversationId,
	turns,
	scene: sceneOverride,
	durationSec: durationSecOverride,
	analyze,
	onBack,
	variant = "review",
	backLabel,
	backTo,
	backParams,
	backToLabel,
}: {
	conversationId?: string;
	turns?: Turn[];
	/** Preview-only scene override (fixtures carry no scenarioId). */
	scene?: { title: string; body: string };
	/** Preview-only duration (fixtures carry no durationSec). */
	durationSec?: number;
	analyze?: AnalyzeControl;
	onBack: () => void;
	/** "history" hides the post-session survey and frames the scene as a past session. */
	variant?: "review" | "history";
	/** Back-action label; defaults to the room's "Pick another mode". */
	backLabel?: string;
	/** Top-of-page return target (an APP_ROUTES value). Omitted by the DEV
	 *  fixture preview, which has nowhere real to go. */
	backTo?: string;
	backParams?: Record<string, string>;
	/** Top return label when it differs from the recap button's label. */
	backToLabel?: string;
}) {
	const history = variant === "history";
	const backText = backLabel ?? m["voice.room.chooseMode"]();
	const backAction = backTo ? (
		<div className="flex items-center gap-2">
			<BackButton
				to={backTo}
				params={backParams}
				label={backToLabel ?? backText}
			/>
		</div>
	) : null;
	const useFixtures = turns !== undefined;
	// Same query key as PersistedTranscript — shared cache, no extra request.
	// Also tells the aside whether the session produced anything worth a survey.
	const conversation = useConversation(conversationId ?? "", {
		enabled: !useFixtures && Boolean(conversationId),
	});
	const sessionTurns = turns ?? conversation.data?.turns ?? [];
	const summaryReady =
		!useFixtures &&
		Boolean(conversationId) &&
		conversation.data?.status === "ended" &&
		conversation.data?.summary == null &&
		sessionTurns.length > 0;
	const summaryQuery = useSessionSummary(conversationId ?? "", {
		enabled: summaryReady,
	});
	const objectives = conversation.data?.objectives ?? [];
	const summary = conversation.data?.summary ?? summaryQuery.data ?? null;
	const currentLanguageCode = useExplanationLanguageValue();
	const currentLanguage = languageDisplayName(currentLanguageCode);
	const currentLanguageName = languageNameEnglish(currentLanguageCode);
	const summaryLanguage = summary?.language ?? null;
	const summaryStale =
		summary != null && summaryLanguage !== currentLanguageName;
	const regenerate = useRegenerateSummary(conversationId ?? "");
	const scenarioId = useFixtures ? undefined : conversation.data?.scenarioId;
	const scenario = useScenario(scenarioId);
	const scene =
		sceneOverride ??
		(scenario.data
			? { title: scenario.data.title, body: scenario.data.objective }
			: undefined);
	const showFreeTalk =
		!scene && !useFixtures && conversation.data?.mode === "free_talk";

	if (sessionTurns.length === 0) {
		return (
			<div className="flex min-h-0 flex-1 flex-col gap-4 p-4">
				{backAction}
				<div className="flex flex-col items-center">
					<div className="surface-card flex w-full max-w-xl flex-col items-center gap-4 p-6 text-center">
						<MoMascot variant="confused" size={72} />
						<div className="flex flex-col gap-1">
							<h2 className="text-lg font-bold text-foreground">
								{m["voice.room.review.emptyTitle"]()}
							</h2>
							<p className="text-sm text-muted-foreground">
								{m["voice.room.review.emptyBody"]()}
							</p>
						</div>
						<Button
							type="button"
							className="btn btn-primary w-fit"
							onClick={onBack}
						>
							{backText}
						</Button>
						{conversationId ? (
							<ReportProblemDialog
								conversationId={conversationId}
								clientErrorCode="review_empty"
								trigger={
									<Button type="button" variant="outline" className="w-fit">
										{m["voice.room.report.action"]()}
									</Button>
								}
							/>
						) : null}
					</div>
				</div>
			</div>
		);
	}

	const userTurns = sessionTurns.filter((turn) => turn.role === "user");
	const corrections = userTurns.filter(
		(turn) => (turn.feedback?.payload.spans?.length ?? 0) > 0,
	).length;
	const durationSec = durationSecOverride ?? conversation.data?.durationSec;
	const minutes =
		durationSec == null ? null : Math.max(1, Math.round(durationSec / 60));

	return (
		<div className="flex min-h-0 flex-1 flex-col gap-4 p-4">
			{backAction}
			<PageSplit
				main={
					<PersistedTranscript
						conversationId={conversationId}
						turns={turns}
						analyze={analyze}
					/>
				}
				aside={
					<div className="flex flex-col gap-4 lg:sticky lg:top-4">
						{scene ? (
							<SceneCard
								title={scene.title}
								body={scene.body}
								label={history ? m["voice.history.sceneLabel"]() : undefined}
							/>
						) : null}
						{!scene && showFreeTalk ? (
							<SceneCard
								title={m["voice.room.scene.freeTitle"]()}
								body={m["voice.room.scene.freeBody"]()}
								label={history ? m["voice.history.sceneLabel"]() : undefined}
							/>
						) : null}
						<section className="surface-card flex flex-col gap-4 p-5">
							<div className="flex items-center gap-3">
								<MoMascot variant="cheer" size={40} />
								<p className="text-lg font-bold text-foreground">
									{m["voice.room.recap.title"]()}
								</p>
							</div>
							<div
								className={
									minutes === null
										? "grid grid-cols-1 gap-2 min-[420px]:grid-cols-2"
										: "grid grid-cols-1 gap-2 min-[420px]:grid-cols-3"
								}
							>
								<div className="flex flex-col items-center gap-0.5 rounded-xl border-2 border-border bg-muted px-2 py-3">
									<span className="text-2xl leading-none font-bold text-foreground">
										{userTurns.length}
									</span>
									<span className="text-xs font-bold text-muted-foreground">
										{m["voice.room.recap.exchanges"]()}
									</span>
								</div>
								{minutes === null ? null : (
									<div className="flex flex-col items-center gap-0.5 rounded-xl border-2 border-border bg-muted px-2 py-3">
										<span className="text-2xl leading-none font-bold text-foreground">
											{minutes}
										</span>
										<span className="text-xs font-bold text-muted-foreground">
											{m["voice.room.recap.minutes"]()}
										</span>
									</div>
								)}
								<div className="flex flex-col items-center gap-0.5 rounded-xl border-2 border-border bg-muted px-2 py-3">
									<span className="text-2xl leading-none font-bold text-foreground">
										{corrections}
									</span>
									<span className="text-xs font-bold text-muted-foreground">
										{m["voice.room.recap.corrections"]()}
									</span>
								</div>
							</div>
							<Button
								type="button"
								className="btn btn-primary w-full"
								onClick={onBack}
							>
								{backText}
							</Button>
						</section>
						{useFixtures ? null : (
							<SessionSummaryCard
								summary={summary}
								objectives={objectives}
								pending={summaryQuery.isPending && summaryReady}
								language={summaryLanguage ?? undefined}
								currentLanguage={currentLanguage}
								stale={summaryStale}
								onRegenerate={() => regenerate.mutate()}
								regenerating={regenerate.isPending}
							/>
						)}
						{conversationId ? (
							<ReportProblemDialog
								conversationId={conversationId}
								clientErrorCode="review"
								trigger={
									<Button type="button" variant="outline" className="w-full">
										{m["voice.room.report.action"]()}
									</Button>
								}
							/>
						) : null}
						{history ? null : <SurveyCard />}
					</div>
				}
			/>
		</div>
	);
}
