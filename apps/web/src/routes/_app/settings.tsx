import { createFileRoute } from "@tanstack/react-router";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { MoMascot } from "#/components/common/mo-mascot";
import { PageLayout } from "#/components/common/page-layout";
import { SettingsPanel } from "#/features/settings/components/settings-panel";
import { m } from "#/paraglide/messages";

export const Route = createFileRoute("/_app/settings")({
	component: SettingsPage,
});

function SettingsPage() {
	useBreadcrumbs([{ label: m["settings.page.title"]() }]);
	return (
		<PageLayout
			hero={{
				icon: <MoMascot variant="rest" size={84} />,
				title: m["settings.page.title"](),
				description: m["settings.page.subtitle"](),
			}}
		>
			<SettingsPanel />
		</PageLayout>
	);
}
