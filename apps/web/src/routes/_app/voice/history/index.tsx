import type { ConversationMode, ConversationSummary } from "@engflex/contracts";
import { CONVERSATION_MODE_VALUES } from "@engflex/contracts";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { X } from "lucide-react";
import { APP_ROUTES } from "#/app/app-route";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { CardShell } from "#/components/common/card-shell";
import { MoMascot } from "#/components/common/mo-mascot";
import { PageLayout } from "#/components/common/page-layout";
import { SubmitButton } from "#/components/common/submit-button";
import { Button } from "#/components/ui/button";
import {
	Select,
	SelectContent,
	SelectItem,
	SelectTrigger,
	SelectValue,
} from "#/components/ui/select";
import {
	HistoryRow,
	HistoryRowSkeleton,
} from "#/features/voice/components/history/history-row";
import { useConversationHistory, useScenario } from "#/features/voice/queries";
import { RANGE_VALUES, type RangeParam, rangeToFrom } from "#/lib/date-range";
import { parseEnumParam } from "#/lib/router/search-params";
import { m } from "#/paraglide/messages";
import { getLocale } from "#/paraglide/runtime";

type HistorySearch = {
	scenarioId?: string;
	mode?: ConversationMode;
	range?: RangeParam;
};

const MODE_LABEL: Record<ConversationMode, () => string> = {
	free_talk: m["voice.history.filter.freeTalk"],
	roleplay: m["voice.history.filter.roleplay"],
};

const RANGE_LABEL: Record<RangeParam, () => string> = {
	all: m["voice.history.filter.rangeAll"],
	"7d": m["voice.history.filter.range7d"],
	"30d": m["voice.history.filter.range30d"],
	"90d": m["voice.history.filter.range90d"],
};

export const Route = createFileRoute("/_app/voice/history/")({
	validateSearch: (search: Record<string, unknown>): HistorySearch => ({
		scenarioId:
			typeof search.scenarioId === "string" ? search.scenarioId : undefined,
		mode: parseEnumParam(CONVERSATION_MODE_VALUES, search.mode),
		range: parseEnumParam(RANGE_VALUES, search.range),
	}),
	component: VoiceHistoryPage,
});

function dayLabel(date: Date): string {
	const today = new Date();
	const yesterday = new Date(today);
	yesterday.setDate(today.getDate() - 1);
	if (date.toDateString() === today.toDateString()) {
		return m["voice.history.today"]();
	}
	if (date.toDateString() === yesterday.toDateString()) {
		return m["voice.history.yesterday"]();
	}
	return new Intl.DateTimeFormat(getLocale(), {
		day: "numeric",
		month: "long",
		year: "numeric",
	}).format(date);
}

type DayGroup = { key: string; label: string; rows: ConversationSummary[] };

/** Rows arrive newest first, so day groups are contiguous and stay in order. */
function groupByDay(rows: ConversationSummary[]): DayGroup[] {
	const groups: DayGroup[] = [];
	for (const row of rows) {
		const date = new Date(row.startedAt);
		const key = date.toDateString();
		const last = groups[groups.length - 1];
		if (last?.key === key) {
			last.rows.push(row);
		} else {
			groups.push({ key, label: dayLabel(date), rows: [row] });
		}
	}
	return groups;
}

/** The scenario scope set by the scenario detail's "View all" link: a chip
 *  plus a clear action — no filter UI. Hidden until the title resolves. */
function ScenarioFilterChip({ scenarioId }: { scenarioId: string }) {
	const navigate = useNavigate();
	const scenario = useScenario(scenarioId);
	if (!scenario.data) return null;
	return (
		<div className="flex flex-wrap items-center gap-2">
			<span className="chip chip-selected px-3 py-1 text-xs">
				{m["voice.history.filter.scenario"]({ title: scenario.data.title })}
			</span>
			<button
				type="button"
				onClick={() => {
					void navigate({ to: APP_ROUTES.VOICE.HISTORY.LIST, search: {} });
				}}
				className="inline-flex items-center gap-1 text-xs font-bold text-muted-foreground hover:text-foreground"
			>
				<X className="size-3.5" />
				{m["voice.history.filter.clear"]()}
			</button>
		</div>
	);
}

function VoiceHistoryPage() {
	useBreadcrumbs([
		{ label: m["nav.item.voice"](), to: APP_ROUTES.VOICE.LIST },
		{ label: m["voice.crumb.history"]() },
	]);
	const { scenarioId, mode, range } = Route.useSearch();
	const rangeValue = range ?? "all";
	const navigate = useNavigate();
	const history = useConversationHistory({
		scenarioId,
		mode,
		from: rangeToFrom(rangeValue),
	});
	if (history.isError) throw history.error;

	const rows = history.data?.pages.flatMap((page) => page.items) ?? [];

	return (
		<PageLayout
			hero={{
				icon: <MoMascot variant="thinking" size={84} />,
				title: m["voice.history.title"](),
				description: m["voice.history.subtitle"](),
			}}
		>
			{scenarioId ? <ScenarioFilterChip scenarioId={scenarioId} /> : null}

			<div className="flex flex-wrap items-center gap-2">
				<Select
					value={mode ?? "all"}
					onValueChange={(next) =>
						void navigate({
							to: APP_ROUTES.VOICE.HISTORY.LIST,
							search: {
								scenarioId,
								mode: next === "all" ? undefined : (next as ConversationMode),
								range: rangeValue === "all" ? undefined : rangeValue,
							},
						})
					}
				>
					<SelectTrigger className="w-44">
						<SelectValue />
					</SelectTrigger>
					<SelectContent>
						<SelectItem value="all">
							{m["voice.history.filter.allModes"]()}
						</SelectItem>
						{CONVERSATION_MODE_VALUES.map((value) => (
							<SelectItem key={value} value={value}>
								{MODE_LABEL[value]()}
							</SelectItem>
						))}
					</SelectContent>
				</Select>
				<Select
					value={rangeValue}
					onValueChange={(next) =>
						void navigate({
							to: APP_ROUTES.VOICE.HISTORY.LIST,
							search: {
								scenarioId,
								mode,
								range: next === "all" ? undefined : (next as RangeParam),
							},
						})
					}
				>
					<SelectTrigger className="w-40">
						<SelectValue />
					</SelectTrigger>
					<SelectContent>
						{RANGE_VALUES.map((value) => (
							<SelectItem key={value} value={value}>
								{RANGE_LABEL[value]()}
							</SelectItem>
						))}
					</SelectContent>
				</Select>
			</div>

			{history.isPending ? (
				<CardShell
					pending
					skeleton={
						<>
							<HistoryRowSkeleton />
							<HistoryRowSkeleton />
							<HistoryRowSkeleton />
						</>
					}
				/>
			) : rows.length === 0 ? (
				<div className="surface-card flex flex-col items-center gap-3 p-8 text-center">
					<MoMascot variant="confused" size={72} />
					<h3 className="text-lg font-bold text-foreground">
						{m["voice.history.emptyTitle"]()}
					</h3>
					<p className="max-w-md text-sm font-medium text-muted-foreground">
						{m["voice.history.emptyBody"]()}
					</p>
					<Button asChild className="btn btn-primary">
						<Link to={APP_ROUTES.VOICE.LIST}>
							{m["voice.history.emptyCta"]()}
						</Link>
					</Button>
				</div>
			) : (
				groupByDay(rows).map((group) => (
					<section key={group.key} className="flex flex-col gap-2">
						<h2 className="text-[11px] font-bold tracking-wide text-muted-foreground uppercase">
							{group.label}
						</h2>
						<div className="surface-card divide-y overflow-hidden">
							{group.rows.map((conversation) => (
								<HistoryRow key={conversation.id} conversation={conversation} />
							))}
						</div>
					</section>
				))
			)}

			{history.hasNextPage ? (
				<SubmitButton
					type="button"
					className="btn w-fit"
					pending={history.isFetchingNextPage}
					onClick={() => {
						void history.fetchNextPage();
					}}
				>
					{m["voice.history.loadMore"]()}
				</SubmitButton>
			) : null}
		</PageLayout>
	);
}
