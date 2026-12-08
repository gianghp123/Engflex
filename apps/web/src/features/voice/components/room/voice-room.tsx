import type { Turn } from "@engflex/contracts";
import {
	PipecatClientAudio,
	PipecatClientProvider,
} from "@pipecat-ai/client-react";
import { type ReactNode, type RefObject, useState } from "react";
import { OutOfCreditsModal } from "#/features/payments/components/out-of-credits-modal";
import { isInsufficientCredits } from "#/features/payments/entitlements";
import { EndedReview } from "#/features/voice/components/room/ended-review";
import { ReportProblemDialog } from "#/features/voice/components/room/report-problem-dialog";
import { RoomErrorListener } from "#/features/voice/components/room/room-error-listener";
import { SessionModal } from "#/features/voice/components/room/session-modal";
import {
	SparringGuideButton,
	SparringGuideDialog,
} from "#/features/voice/components/room/sparring-guide-dialog";
import { VoicePanel } from "#/features/voice/components/room/voice-panel";
import { VoiceRoomLayout } from "#/features/voice/components/room/voice-room-layout";
import { VoiceRoomSkeleton } from "#/features/voice/components/room/voice-room-skeleton";
import { PersistedTranscript } from "#/features/voice/components/transcript/persisted-transcript";
import {
	TranscriptPanel,
	turnsToMessages,
} from "#/features/voice/components/transcript/transcript-panel";
import { useSparringGuide } from "#/features/voice/hooks/use-sparring-guide";
import type { UsePipecatAppOptions } from "#/hooks/use-pipecat-app";
import { usePipecatApp } from "#/hooks/use-pipecat-app";
import { m } from "#/paraglide/messages";
import "@pipecat-ai/voice-ui-kit/styles.scoped.css";

/** Where the room's transcript data comes from. */
export type RoomSource =
	| { kind: "live"; conversationId: string }
	| {
			kind: "fixture";
			turns: Turn[];
			correctionText: string;
			transcript: "live" | "saved";
			/** Preview-only scene override (fixtures carry no scenarioId). */
			scene?: { title: string; body: string };
			/** Preview-only duration (fixtures carry no durationSec). */
			durationSec?: number;
	  };

/** Everything session-ish the room needs, as plain data + callbacks. */
export type RoomSession = {
	ready: boolean;
	query: "pending" | "error" | "ok";
	ended: boolean;
	endPending: boolean;
	connectionLost: boolean;
	errorDetail: string | null;
	/** Countdown text ("09:59 left"); null when the session has no limit. */
	timeLeft?: string | null;
	/** The scenario this session runs, for the call header; absent = free talk. */
	scene?: { title: string; body: string };
	/** Standard top return action on the finished-session review. The DEV
	 *  fixture preview omits it (no real route to return to). */
	reviewBack?: { to: string; params?: Record<string, string>; label?: string };
	/** End server-side, then leave. */
	onExit: () => void;
	/** Leave without ending (already ended). */
	onBack: () => void;
	/** End server-side and stay for the review. */
	onEnd: () => void;
	onConnectionLost: () => void;
	onRuntimeError: (detail: string | null) => void;
	isUserDisconnectingRef: RefObject<boolean>;
};

/** How the room connects. Preview injects `{ key, connect: false }` and the
base becomes provider context only — never connects, never touches devices. */
export type RoomConnection = {
	key: string;
	startBotParams?: UsePipecatAppOptions["startBotParams"];
	transformStartResponse?: UsePipecatAppOptions["startBotResponseTransformer"];
	connect: boolean;
};

/** No-op analyze for fixture sources: buttons render, clicks go nowhere. */
function noopAnalyze(_position: number): void {}

/**
 * The voice room — the ONE room component. Production and the DEV preview
 * render this same component; they only inject different `session`,
 * `connection`, and `source`. Nothing here fetches, connects, or navigates:
 * the route builds those and passes them in.
 */
export function VoiceRoom({
	session,
	connection,
	source,
}: {
	session: RoomSession;
	connection: RoomConnection;
	source: RoomSource;
}) {
	const [reportOpen, setReportOpen] = useState(false);
	const conversationId =
		source.kind === "live" ? source.conversationId : undefined;

	if (!session.ready || session.query === "pending") {
		return <VoiceRoomSkeleton />;
	}

	if (session.query === "error") {
		return (
			<div className="p-8" aria-hidden="true">
				<SessionModal
					open
					title={m["voice.connection.failed"]()}
					description={m["voice.room.sessionEnded"]()}
					actionLabel={m["voice.room.backToScenarios"]()}
					onAction={session.onExit}
					secondaryAction={
						conversationId
							? {
									label: m["voice.room.report.action"](),
									onClick: () => setReportOpen(true),
								}
							: undefined
					}
				/>
				{conversationId ? (
					<ReportProblemDialog
						conversationId={conversationId}
						clientErrorCode="room_query_error"
						trigger={null}
						open={reportOpen}
						onOpenChange={setReportOpen}
					/>
				) : null}
			</div>
		);
	}

	if (session.ended) {
		return source.kind === "live" ? (
			<EndedReview
				conversationId={source.conversationId}
				backTo={session.reviewBack?.to}
				backParams={session.reviewBack?.params}
				backToLabel={session.reviewBack?.label}
				onBack={session.onBack}
			/>
		) : (
			<EndedReview
				turns={source.turns}
				scene={source.scene}
				durationSec={source.durationSec}
				analyze={{ pending: false, failed: false, onAnalyze: noopAnalyze }}
				onBack={session.onBack}
			/>
		);
	}

	// The call header shows the scenario the session runs; free talk is the
	// default. The DEV preview's fixture scene rides the same slot, so the
	// preview mirrors a real scenario session.
	const scene =
		session.scene ?? (source.kind === "fixture" ? source.scene : undefined);
	const title = scene?.title ?? m["voice.room.freeTalk.title"]();
	const objective = scene?.body ?? m["voice.room.freeTalk.objective"]();
	const transcript =
		source.kind === "live" ? (
			<TranscriptPanel
				className="w-full"
				conversationId={source.conversationId}
			/>
		) : source.transcript === "live" ? (
			<TranscriptPanel
				className="w-full"
				messages={turnsToMessages(source.turns)}
				persistedTurns={source.turns}
				allowReview
				analyze={{ pending: false, failed: false, onAnalyze: noopAnalyze }}
				fixtureText={source.correctionText}
			/>
		) : (
			<PersistedTranscript
				className="w-full"
				turns={source.turns}
				analyze={{ pending: false, failed: false, onAnalyze: noopAnalyze }}
			/>
		);

	return (
		<VoiceRoomClient
			key={connection.key}
			session={session}
			connection={connection}
			title={title}
			objective={objective}
			transcript={transcript}
			conversationId={conversationId}
		/>
	);
}

type VoiceRoomClientProps = {
	session: RoomSession;
	connection: RoomConnection;
	title: string;
	objective: string;
	transcript: ReactNode;
	conversationId?: string;
};

/**
 * The connected half of the room, owned by Pipecat's `usePipecatApp` hook.
 *
 * `PipecatAppBase`'s mount effect is not StrictMode-safe: its cleanup runs
 * while the async transport load is still suspended, so `currentClient` is
 * still null and the first client is never disconnected. Two clients then
 * race /start and /offer — one wins, the other gets the engine's 409
 * "session already live", and the winner keeps an orphaned peer connection
 * after the room unmounts. The hook checks `cancelled` after every await and
 * disconnects exactly the client it created, removing both symptoms.
 */
function VoiceRoomClient({
	session,
	connection,
	title,
	objective,
	transcript,
	conversationId,
}: VoiceRoomClientProps) {
	const guide = useSparringGuide();
	const [reportOpen, setReportOpen] = useState(false);
	const { client, disconnect, error, errorCause } = usePipecatApp({
		transportFactory: async () => {
			const { SmallWebRTCTransport } = await import(
				"@pipecat-ai/small-webrtc-transport"
			);
			return new SmallWebRTCTransport();
		},
		startBotParams: connection.startBotParams,
		startBotResponseTransformer: connection.transformStartResponse,
		initDevicesOnMount: connection.connect,
		connectOnMount: connection.connect,
	});

	// Transport-load failure: there is no client to provide. Keep the shape
	// and the way out the room always had while the kit reported an error.
	if (!client && !error) return <VoiceRoomSkeleton />;
	if (!client) {
		return (
			<>
				<VoiceRoomSkeleton />
				{isInsufficientCredits(errorCause) ? (
					<OutOfCreditsModal
						error={errorCause}
						onClose={() => void session.onExit()}
					/>
				) : (
					<SessionModal
						open
						title={m["voice.connection.failed"]()}
						description={error ?? m["voice.room.sessionEnded"]()}
						actionLabel={m["voice.room.backToScenarios"]()}
						onAction={session.onExit}
						secondaryAction={
							conversationId
								? {
										label: m["voice.room.report.action"](),
										onClick: () => setReportOpen(true),
									}
								: undefined
						}
					/>
				)}
				{conversationId ? (
					<ReportProblemDialog
						conversationId={conversationId}
						clientErrorCode="room_client_error"
						trigger={null}
						open={reportOpen}
						onOpenChange={setReportOpen}
					/>
				) : null}
			</>
		);
	}

	return (
		<PipecatClientProvider client={client}>
			{!session.connectionLost ? (
				<>
					<RoomErrorListener
						isUserDisconnectingRef={session.isUserDisconnectingRef}
						onConnectionLost={session.onConnectionLost}
						onRuntimeError={session.onRuntimeError}
					/>
					<VoiceRoomLayout
						objective={objective}
						voice={
							<VoicePanel
								title={title}
								objective={objective}
								ending={session.endPending}
								timeLeft={session.timeLeft}
								headerAction={
									<SparringGuideButton onClick={() => guide.setOpen(true)} />
								}
								onEnd={() => {
									session.isUserDisconnectingRef.current = true;
									void (async () => {
										await disconnect();
										session.onEnd();
									})();
								}}
							/>
						}
						transcript={transcript}
					/>
				</>
			) : (
				<VoiceRoomSkeleton />
			)}
			{isInsufficientCredits(errorCause) ? (
				<OutOfCreditsModal
					error={errorCause}
					onClose={() => void session.onExit()}
				/>
			) : (
				<SessionModal
					open={error != null || session.connectionLost}
					title={m["voice.connection.failed"]()}
					description={
						error ?? session.errorDetail ?? m["voice.room.sessionEnded"]()
					}
					actionLabel={m["voice.room.backToScenarios"]()}
					onAction={session.onExit}
					secondaryAction={
						conversationId
							? {
									label: m["voice.room.report.action"](),
									onClick: () => setReportOpen(true),
								}
							: undefined
					}
				/>
			)}
			{conversationId ? (
				<ReportProblemDialog
					conversationId={conversationId}
					clientErrorCode="room_error"
					trigger={null}
					open={reportOpen}
					onOpenChange={setReportOpen}
				/>
			) : null}
			<SparringGuideDialog open={guide.open} onClose={guide.close} />
			<PipecatClientAudio />
		</PipecatClientProvider>
	);
}
