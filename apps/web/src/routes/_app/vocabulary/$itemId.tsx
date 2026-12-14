import { createFileRoute } from "@tanstack/react-router";
import { cn } from "cn";
import { useState } from "react";
import { toast } from "sonner";
import { APP_ROUTES } from "#/app/app-route";
import { useBreadcrumbs } from "#/app/breadcrumbs";
import { BackButton } from "#/components/common/back-button";
import { PageLayout } from "#/components/common/page-layout";
import { QueryErrorCard } from "#/components/common/query-error-card";
import { useUpdateSavedNote } from "#/features/bookmarks/queries";
import { useVoicedSpan } from "#/features/vocabulary/articulation/use-voiced-span";
import { vocabAudioSrc } from "#/features/vocabulary/audio";
import { AcousticBreakdownCard } from "#/features/vocabulary/components/acoustic-breakdown-card";
import { ArticulationPlate } from "#/features/vocabulary/components/articulation-plate";
import { CollocationsGrid } from "#/features/vocabulary/components/collocations-grid";
import { ContextsSection } from "#/features/vocabulary/components/contexts-section";
import { LongDefinitionSection } from "#/features/vocabulary/components/long-definition-section";
import { MorphologyCard } from "#/features/vocabulary/components/morphology-card";
import { PersonalNoteCard } from "#/features/vocabulary/components/personal-note-card";
import { ReviewInspector } from "#/features/vocabulary/components/review-inspector";
import { WordHeroCard } from "#/features/vocabulary/components/word-hero-card";
import { WordRelations } from "#/features/vocabulary/components/word-relations";
import { useDefinitionLanguage } from "#/features/vocabulary/definition-language";
import {
	useForgetReview,
	useReviewHistory,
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
	const reviewHistory = useReviewHistory(itemId);
	const forget = useForgetReview();
	const updateNote = useUpdateSavedNote();
	const definitionLanguage = useDefinitionLanguage();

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
	// One play clock for the page: the hero speaker and the rail plate share
	// it, so the mouth animation always syncs with whatever audio is playing.
	const [playId, setPlayId] = useState(0);
	const span = useVoicedSpan(item ? vocabAudioSrc(item) : undefined);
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
	const ipa = details?.ipa || details?.pronunciations?.[0] || "";
	// The rail exists only when there is something glanceable to put in it; a
	// stub word with neither IPA nor reference cards stays one reading column.
	const hasRail = Boolean(
		ipa ||
			hasMorphology ||
			hasAcoustic ||
			(details?.synonyms?.length ?? 0) > 0 ||
			(details?.antonyms?.length ?? 0) > 0 ||
			(details?.collocations?.length ?? 0) > 0,
	);

	return (
		<PageLayout
			action={
				<BackButton
					to={APP_ROUTES.VOCABULARY.LIST}
					label={m["common.actions.back"]()}
				/>
			}
		>
			<div
				className={cn(
					"flex flex-col gap-5",
					hasRail &&
						"lg:grid lg:grid-cols-[minmax(0,1fr)_20rem] lg:items-start lg:gap-x-6",
				)}
			>
				<WordHeroCard
					item={item}
					onPlay={() => setPlayId((value) => value + 1)}
				/>

				{hasRail ? (
					<ArticulationPlate
						ipa={ipa}
						playId={playId}
						delayMs={span?.delayMs}
						durationMs={span?.durationMs}
						className="lg:col-start-2"
					/>
				) : null}

				<div
					className={cn(
						"flex min-w-0 flex-col gap-5",
						hasRail && "lg:col-start-1",
					)}
				>
					<ContextsSection
						term={item.term}
						forms={contextForms}
						contexts={details?.contexts ?? null}
					/>
					<LongDefinitionSection
						text={
							definitionLanguage === "vi" && details?.longDefinitionVi
								? details.longDefinitionVi
								: (details?.longDefinition ?? "")
						}
						primary={
							definitionLanguage === "vi" && item.definitionVi
								? item.definitionVi
								: item.definition
						}
					/>
				</div>

				{hasRail ? (
					<aside className="flex min-w-0 flex-col gap-5 lg:col-start-2">
						<AcousticBreakdownCard
							syllables={details?.syllables ?? ""}
							stressTip={details?.stressTip ?? ""}
							commonSlip={details?.commonSlip ?? ""}
						/>
						<MorphologyCard
							wordForms={wordForms}
							etymology={details?.etymology ?? ""}
						/>
						<WordRelations
							synonyms={details?.synonyms}
							antonyms={details?.antonyms}
						/>
						<CollocationsGrid collocations={details?.collocations ?? null} />
						{item.userState ? (
							<>
								<ReviewInspector
									userState={item.userState}
									history={reviewHistory.data?.items ?? []}
									historyPending={reviewHistory.isPending}
									forgetPending={forget.isPending}
									onForget={() =>
										forget.mutate(itemId, {
											onError: () => toast.error(m["common.toast.error"]()),
										})
									}
								/>
								<PersonalNoteCard
									note={item.userState.note}
									createdAt={item.userState.createdAt}
									pending={updateNote.isPending}
									onSave={(note) =>
										updateNote.mutateAsync({
											target: { vocabId: itemId },
											note,
										})
									}
								/>
							</>
						) : null}
					</aside>
				) : null}
			</div>

			{item.userState && !hasRail ? (
				<>
					<ReviewInspector
						userState={item.userState}
						history={reviewHistory.data?.items ?? []}
						historyPending={reviewHistory.isPending}
						forgetPending={forget.isPending}
						onForget={() =>
							forget.mutate(itemId, {
								onError: () => toast.error(m["common.toast.error"]()),
							})
						}
					/>
					<PersonalNoteCard
						note={item.userState.note}
						createdAt={item.userState.createdAt}
						pending={updateNote.isPending}
						onSave={(note) =>
							updateNote.mutateAsync({ target: { vocabId: itemId }, note })
						}
					/>
				</>
			) : itemQuery.userStateError ? (
				<QueryErrorCard
					onRetry={() => void itemQuery.refetchUserState()}
					pending={itemQuery.userStateFetching}
				/>
			) : null}
		</PageLayout>
	);
}
