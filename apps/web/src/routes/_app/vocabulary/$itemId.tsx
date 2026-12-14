import { createFileRoute, Link } from "@tanstack/react-router";
import { cn } from "cn";
import { ArrowLeft } from "lucide-react";
import { toast } from "sonner";
import { APP_ROUTES } from "#/app/app-route";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { PageLayout } from "#/components/common/page-layout";
import { QueryErrorCard } from "#/components/common/query-error-card";
import { Button } from "#/components/ui/button";
import { useUpdateSavedNote } from "#/features/bookmarks/queries";
import { AcousticBreakdownCard } from "#/features/vocabulary/components/acoustic-breakdown-card";
import { CollocationsGrid } from "#/features/vocabulary/components/collocations-grid";
import { ContextsSection } from "#/features/vocabulary/components/contexts-section";
import { LongDefinitionSection } from "#/features/vocabulary/components/long-definition-section";
import { MorphologyCard } from "#/features/vocabulary/components/morphology-card";
import { PersonalNoteCard } from "#/features/vocabulary/components/personal-note-card";
import { WordHeroCard } from "#/features/vocabulary/components/word-hero-card";
import { WordRelations } from "#/features/vocabulary/components/word-relations";
import {
	useSaveUserVocabulary,
	useVocabularyItemDetail,
	vocabularyItemQueryOptions,
} from "#/features/vocabulary/queries";
import { loadOr404 } from "#/lib/router/route-loader";
import { m } from "#/paraglide/messages";

export const Route = createFileRoute("/_app/vocabulary/$itemId")({
	// Preload here: a draft/unpublished word 404s, a missing active voice
	// session is session_required (RouteErrorFallback renders the session
	// start prompt), both via loadOr404's shared routing — the component
	// below never special-cases either.
	loader: ({ context: { queryClient }, params: { itemId } }) =>
		loadOr404(queryClient, vocabularyItemQueryOptions(itemId)),
	component: WordDetailPage,
});

function WordDetailPage() {
	const { itemId } = Route.useParams();
	const itemQuery = useVocabularyItemDetail(itemId);
	const saveState = useSaveUserVocabulary();
	const updateNote = useUpdateSavedNote();

	if (itemQuery.isError) throw itemQuery.error;
	const item = itemQuery.data;
	useBreadcrumbs(
		item
			? [
					{ label: m["nav.item.vocabulary"](), to: APP_ROUTES.VOCABULARY.LIST },
					{ label: item.term },
				]
			: [],
	);
	if (!item) return null;
	const details = item.details;
	const wordForms = details?.wordForms ?? [];
	const contextForms = wordForms.flatMap((form) => form.forms);
	const hasMorphology =
		wordForms.some((form) => form.forms.length > 0) ||
		(details?.etymology.trim().length ?? 0) > 0;
	const hasAcoustic =
		(details?.syllables.trim().length ?? 0) > 0 ||
		(details?.stressTip.trim().length ?? 0) > 0 ||
		(details?.commonSlip.trim().length ?? 0) > 0;

	const userState = item.userState;

	function toggleMastered() {
		if (!userState) return;
		saveState.mutate(
			{
				itemId,
				sourceType: userState.sourceType,
				sourceId: userState.sourceId,
				note: userState.note,
				mastered: !userState.mastered,
			},
			{ onError: () => toast.error(m["common.toast.error"]()) },
		);
	}

	return (
		<PageLayout
			action={
				<Button asChild variant="ghost" size="sm" className="w-fit">
					<Link to={APP_ROUTES.VOCABULARY.LIST}>
						<ArrowLeft data-icon="inline-start" />
						{m["common.actions.back"]()}
					</Link>
				</Button>
			}
		>
			<WordHeroCard item={item} onToggleMastered={toggleMastered} />

			{details ? (
				<>
					<ContextsSection
						term={item.term}
						forms={contextForms}
						contexts={details.contexts}
					/>
					<WordRelations
						synonyms={details.synonyms}
						antonyms={details.antonyms}
					/>
					<CollocationsGrid collocations={details.collocations} />
					{hasMorphology || hasAcoustic ? (
						<div
							className={cn(
								"grid gap-5",
								hasMorphology && hasAcoustic && "lg:grid-cols-2",
							)}
						>
							{hasMorphology ? (
								<MorphologyCard
									wordForms={wordForms}
									etymology={details.etymology}
								/>
							) : null}
							{hasAcoustic ? (
								<AcousticBreakdownCard
									syllables={details.syllables}
									stressTip={details.stressTip}
									commonSlip={details.commonSlip}
								/>
							) : null}
						</div>
					) : null}
					<LongDefinitionSection
						text={details.longDefinition}
						primary={item.definition}
					/>
				</>
			) : null}

			{item.userState ? (
				<PersonalNoteCard
					note={item.userState.note}
					createdAt={item.userState.createdAt}
					pending={updateNote.isPending}
					onSave={(note) =>
						updateNote.mutateAsync({ target: { vocabId: itemId }, note })
					}
				/>
			) : itemQuery.userStateError ? (
				<QueryErrorCard
					onRetry={() => void itemQuery.refetchUserState()}
					pending={itemQuery.userStateFetching}
				/>
			) : null}
		</PageLayout>
	);
}
