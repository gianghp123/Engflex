import { createFileRoute } from "@tanstack/react-router";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { MoMascot } from "#/components/common/mo-mascot";
import { PageLayout } from "#/components/common/page-layout";
import { ChatRoom } from "#/features/chat/components/chat-room";
import { m } from "#/paraglide/messages";

export const Route = createFileRoute("/_app/chat")({
	component: ChatPage,
});

function ChatPage() {
	useBreadcrumbs([{ label: m["chat.crumb"]() }]);
	return (
		<PageLayout
			hero={{
				icon: <MoMascot variant="heart" size={84} />,
				title: m["chat.title"](),
				description: m["chat.subtitle"](),
			}}
		>
			<ChatRoom />
		</PageLayout>
	);
}
