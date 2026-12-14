import { createFileRoute, Link } from "@tanstack/react-router";
import { LibraryBig, Pencil } from "lucide-react";
import { useState } from "react";
import { APP_ROUTES } from "#/app/app-route";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { EmptyList } from "#/components/common/empty-list";
import { MoMascot } from "#/components/common/mo-mascot";
import { PageLayout } from "#/components/common/page-layout";
import { ProgressBar } from "#/components/common/progress-bar";
import { QueryErrorCard } from "#/components/common/query-error-card";
import { Button } from "#/components/ui/button";
import { AddWordDialog } from "#/features/vocabulary/components/add-word-dialog";
import { DefinitionLanguageToggle } from "#/features/vocabulary/components/definition-language-toggle";
import { ReviewSettingsRow } from "#/features/vocabulary/components/review-settings-row";
import { VocabCard } from "#/features/vocabulary/components/vocab-card";
import {
	DEFAULT_VOCAB_FILTERS,
	VocabFilterBar,
	type VocabFilters,
} from "#/features/vocabulary/components/vocab-filter-bar";
import { isDue, isMature } from "#/features/vocabulary/dates";
import { useMyVocabularyItems } from "#/features/vocabulary/queries";
import { isRelatedForm } from "#/features/vocabulary/word-forms";
import { m } from "#/paraglide/messages";

export const Route = createFileRoute("/_app/vocabulary/")({
	component: VocabularyPage,
});

function VocabularyPage() {
	useBreadcrumbs([{ label: m["nav.item.vocabulary"]() }]);
	const [filters, setFilters] = useState<VocabFilters>(DEFAULT_VOCAB_FILTERS);
	const { items, isPending, isError, isFetching, refetch } =
		useMyVocabularyItems();

	const totalSaved = items.length;
	// Mastery is derived from the FSRS state, never stored: a word whose
	// review interval has grown past 21 days reads as "đã thuộc". The hub
	// computes it locally — the interval of a saved word is known only to
	// the learner's row, and one unfiltered page already carries them all.
	const matureCount = items.filter((item) => isMature(item.userState)).length;
	const dueToday = items.filter((item) =>
		isDue(item.userState?.srsDueAt),
	).length;
	const customAdditions = items.filter(
		(item) => item.userState?.sourceType === "manual",
	).length;
	const masteryPct =
		totalSaved > 0 ? Math.round((matureCount / totalSaved) * 100) : 0;

	const visible = items.filter((item) => {
		const query = filters.search.trim().toLowerCase();
		if (query) {
			const haystack =
				`${item.term} ${item.definition} ${item.definitionVi}`.toLowerCase();
			const inflected = !query.includes(" ") && isRelatedForm(query, item.term);
			if (!haystack.includes(query) && !inflected) return false;
		}
		if (item.cefr !== filters.cefr && filters.cefr !== "all") return false;
		if (
			item.userState?.sourceType !== filters.source &&
			filters.source !== "all"
		)
			return false;
		return true;
	});

	const sorted = [...visible];
	if (filters.sort === "alphabetical") {
		sorted.sort((a, b) => a.term.localeCompare(b.term));
	} else if (filters.sort === "interval") {
		sorted.sort((a, b) =>
			(a.userState?.srsDueAt ?? "9999").localeCompare(
				b.userState?.srsDueAt ?? "9999",
			),
		);
	}

	return (
		<PageLayout
			hero={{
				icon: <MoMascot variant="open" size={84} />,
				title: m["vocabulary.hub.title"](),
				description: m["vocabulary.hub.subtitle"](),
			}}
		>
			{isError ? null : (
				<div className="grid gap-4 md:grid-cols-3">
					<div className="surface-card flex flex-col gap-2 p-5">
						<span className="text-[11px] font-bold text-muted-foreground">
							{m["vocabulary.stats.mastered"]()}
						</span>
						<span className="stat-display">{masteryPct}%</span>
						<ProgressBar value={masteryPct} tone="accuracy" />
						<span className="text-xs font-medium text-muted-foreground">
							{m["vocabulary.hub.masteredOf"]({
								done: matureCount,
								total: totalSaved,
							})}
							{" · "}
							{m["vocabulary.review.stableCaption"]()}
						</span>
					</div>
					<div className="surface-card flex flex-col gap-2 p-5">
						<span className="inline-flex items-center gap-1 text-[11px] font-bold text-muted-foreground">
							{m["vocabulary.stats.needsReview"]()}
							<span className="size-1.5 rounded-full bg-secondary" />
						</span>
						<span className="text-2xl font-bold text-foreground">
							{dueToday}{" "}
							<span className="text-sm font-medium text-muted-foreground">
								{m["vocabulary.stats.needsReviewSub"]()}
							</span>
						</span>
						<div className="mt-auto">
							<Button asChild variant="outline" className="btn btn-outline">
								<Link to={APP_ROUTES.VOCABULARY.REVIEW}>
									{m["vocabulary.hub.reviewNow"]()}
								</Link>
							</Button>
						</div>
					</div>
					<div className="surface-card flex flex-col gap-2 p-5">
						<span className="inline-flex items-center gap-1 text-[11px] font-bold text-muted-foreground">
							<LibraryBig className="size-3.5" />
							{m["vocabulary.stats.custom"]()}
						</span>
						<span className="text-2xl font-bold text-foreground">
							{customAdditions}
						</span>
						<span className="text-xs font-medium text-muted-foreground">
							{m["vocabulary.stats.customSub"]()}
						</span>
						<span className="tile mt-auto bg-secondary text-secondary-foreground">
							<Pencil className="size-5" />
						</span>
					</div>
				</div>
			)}

			<div className="flex justify-end">
				<DefinitionLanguageToggle />
			</div>

			<VocabFilterBar filters={filters} onChange={setFilters} />

			<ReviewSettingsRow />

			{isError ? (
				<QueryErrorCard
					title={m["vocabulary.hub.loadError"]()}
					onRetry={() => void refetch()}
					pending={isFetching}
				/>
			) : !isPending && sorted.length === 0 ? (
				<EmptyList
					title={m["vocabulary.hub.emptyTitle"]()}
					onReset={() => setFilters(DEFAULT_VOCAB_FILTERS)}
				/>
			) : (
				<div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
					{sorted.map((item) => (
						<VocabCard key={item.id} item={item} />
					))}
				</div>
			)}

			{isError ? null : (
				<p className="text-xs font-medium text-muted-foreground">
					{m["vocabulary.hub.showing"]({
						shown: sorted.length,
						total: totalSaved,
					})}
				</p>
			)}

			<section className="surface-card flex flex-col gap-4 p-5 md:flex-row md:items-center">
				<span
					className="inline-flex h-16 w-16 shrink-0 items-center justify-center"
					style={{
						background: "var(--secondary)",
						borderRadius: 13,
						boxShadow: "0 3px 0 rgba(0,0,0,.2)",
					}}
				>
					<MoMascot variant="nice" size={52} />
				</span>
				<div className="min-w-0 flex-1">
					<h2 className="text-lg font-bold text-foreground">
						{m["vocabulary.addWord.title"]()}
					</h2>
					<p className="text-[15px] font-medium text-muted-foreground">
						{m["vocabulary.addWord.description"]()}
					</p>
				</div>
				<div>
					<AddWordDialog />
				</div>
			</section>
		</PageLayout>
	);
}
