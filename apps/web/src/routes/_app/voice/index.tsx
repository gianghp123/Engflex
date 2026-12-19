import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import { toast } from "sonner";
import { APP_ROUTES } from "#/app/app-route";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { MoMascot } from "#/components/common/mo-mascot";
import { PageLayout } from "#/components/common/page-layout";
import { TipCard } from "#/components/common/tip-card";
import { OutOfCreditsModal } from "#/features/payments/components/out-of-credits-modal";
import {
	isInsufficientCredits,
	useEntitlements,
} from "#/features/payments/entitlements";
import { ActiveCallDialog } from "#/features/voice/components/active-call-dialog";
import { HistoryPreview } from "#/features/voice/components/history/history-preview";
import {
	ModeCard,
	VOICE_MODES,
} from "#/features/voice/components/mode/mode-card";
import { useCreateConversation } from "#/features/voice/queries";
import { isActiveConversation } from "#/features/voice/service";
import type { ApiError } from "#/lib/api";
import { m } from "#/paraglide/messages";

export const Route = createFileRoute("/_app/voice/")({
	component: VoiceModesPage,
});

function VoiceModesPage() {
	useBreadcrumbs([{ label: m["nav.item.voice"]() }]);
	const navigate = useNavigate();
	const createConversation = useCreateConversation();
	const { data: entitlements } = useEntitlements();
	const [quotaError, setQuotaError] = useState<ApiError | null>(null);
	const [activeCall, setActiveCall] = useState(false);
	const freeTalkCost =
		entitlements?.costs.find((cost) => cost.action === "free_talk_start")
			?.credits ?? 0;

	async function startFreeTalk() {
		if (createConversation.isPending) return;
		try {
			const conversation = await createConversation.mutateAsync({
				mode: "free_talk",
			});
			await navigate({
				to: APP_ROUTES.VOICE.ROOM,
				params: { conversationId: conversation.id },
			});
		} catch (error) {
			if (isInsufficientCredits(error)) {
				setQuotaError(error);
				return;
			}
			if (isActiveConversation(error)) {
				setActiveCall(true);
				return;
			}
			toast.error(m["voice.create.failed"]());
		}
	}

	return (
		<PageLayout
			hero={{
				icon: <MoMascot variant="listening" size={84} />,
				title: m["voice.modes.title"](),
				description: m["voice.modes.subtitle"](),
			}}
		>
			<div className="grid items-start gap-4 lg:grid-cols-2">
				{VOICE_MODES.map((mode) => (
					<ModeCard
						key={mode}
						mode={mode}
						pending={
							mode === "spontaneous" ? createConversation.isPending : false
						}
						onStart={() => {
							if (mode === "spontaneous") {
								void startFreeTalk();
								return;
							}
							navigate({ to: APP_ROUTES.VOICE.SCENARIOS });
						}}
						creditCost={mode === "spontaneous" ? freeTalkCost : undefined}
					/>
				))}
			</div>
			<HistoryPreview />
			<TipCard title={m["voice.tip.title"]()} body={m["voice.tip.body"]()} />
			<OutOfCreditsModal
				error={quotaError}
				onClose={() => setQuotaError(null)}
			/>
			<ActiveCallDialog
				open={activeCall}
				onClose={() => setActiveCall(false)}
			/>
		</PageLayout>
	);
}
