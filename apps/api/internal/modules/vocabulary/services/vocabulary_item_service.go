package services

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/vocabulary/dtos/requests"
	"engflex-api/internal/utils"
)

// VocabularyItemService owns the shared dictionary: admin-curated entries
// (CreatedByUserID nil, gated by Status) and user-submitted custom words
// (CreatedByUserID set, always published — no review step for personal
// words). Update/Delete only ever touch admin-curated entries; a user's
// custom word is never reachable through them.
type VocabularyItemService interface {
	List(ctx context.Context, req requests.ListVocabulary, isAdmin bool) ([]*models.VocabularyItem, int64, error)
	GetByID(ctx context.Context, id, userID string, isAdmin bool) (*models.VocabularyItem, error)
	Lookup(ctx context.Context, userID, term string) (*models.VocabularyItem, bool, string, error)
	AddWord(ctx context.Context, userID string, req requests.AddUserVocabularyWord) (*models.VocabularyItem, error)
	Create(ctx context.Context, userID string, req requests.CreateVocabularyItem) (*models.VocabularyItem, error)
	CreateSystemEntry(ctx context.Context, req requests.CreateVocabularyItem) (*models.VocabularyItem, error)
	Update(ctx context.Context, id string, req requests.UpdateVocabularyItem) (*models.VocabularyItem, error)
	Delete(ctx context.Context, id string) error
}

type vocabularyItemService struct {
	repo      repositories.VocabularyItemRepository
	userVocab repositories.UserVocabularyRepository
}

// NewVocabularyItemService builds the service over the repository interfaces.
func NewVocabularyItemService(repo repositories.VocabularyItemRepository, userVocab repositories.UserVocabularyRepository) VocabularyItemService {
	return &vocabularyItemService{repo: repo, userVocab: userVocab}
}

func (s *vocabularyItemService) List(ctx context.Context, req requests.ListVocabulary, isAdmin bool) ([]*models.VocabularyItem, int64, error) {
	status := req.PublishStatus
	if !isAdmin {
		status = ""
	}
	page, pageSize := req.Page, req.PageSize
	if page < 1 {
		page = common.DefaultPage
	}
	if pageSize < 1 {
		pageSize = common.DefaultPageSize
	}
	if pageSize > common.MaxPageSize {
		pageSize = common.MaxPageSize
	}
	f := repositories.VocabularyItemFilter{
		Search:        strings.TrimSpace(req.Search),
		CEFR:          req.CEFR,
		Status:        status,
		OnlyPublished: !isAdmin,
		Limit:         pageSize,
		Offset:        utils.Offset(page, pageSize),
	}
	items, err := s.repo.List(ctx, f)
	if err != nil {
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "list vocabulary items failed", appErr)
		return nil, 0, appErr
	}
	total, err := s.repo.Count(ctx, f)
	if err != nil {
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "count vocabulary items failed", appErr)
		return nil, 0, appErr
	}
	if f.OnlyPublished && f.Search != "" && page == 1 {
		key := utils.TermKey(f.Search)
		if len(items) < pageSize && len([]rune(key)) >= 3 {
			items, err = s.fillFuzzy(ctx, items, f, key, pageSize)
			if err != nil {
				return nil, 0, err
			}
		}
	}
	// Fuzzy fills are additions beyond the substring count; never report a
	// total smaller than the page the learner can actually see.
	if int64(len(items)) > total {
		total = int64(len(items))
	}
	slog.InfoContext(ctx, "vocabulary items listed", "count", len(items), "total", total)
	return items, total, nil
}

// fuzzyCandidateCap bounds the one extra query that feeds typo suggestions.
const fuzzyCandidateCap = 300

// fuzzyMaxDistance is the suggestion threshold by search length: short words
// tolerate one edit, medium two, long three.
func fuzzyMaxDistance(n int) int {
	switch {
	case n <= 4:
		return 1
	case n <= 7:
		return 2
	default:
		return 3
	}
}

// fillFuzzy appends near-spelling dictionary headwords to a short first page.
// Candidates come from one prefix query; filtering and ordering stay in Go so
// Count (substring semantics) is untouched.
func (s *vocabularyItemService) fillFuzzy(ctx context.Context, items []*models.VocabularyItem, f repositories.VocabularyItemFilter, key string, pageSize int) ([]*models.VocabularyItem, error) {
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		seen[utils.TermKey(item.Term)] = true
	}
	r := []rune(key)
	cands, err := s.repo.ListByTermKeyPrefix(ctx, string(r[:3]), fuzzyCandidateCap)
	if err != nil {
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "list vocabulary prefix candidates failed", appErr, "prefix", string(r[:3]))
		return nil, appErr
	}
	type scored struct {
		item     *models.VocabularyItem
		distance int
		lenDiff  int
	}
	maxDistance := fuzzyMaxDistance(len(r))
	fills := make([]scored, 0, len(cands))
	for _, cand := range cands {
		termKey := utils.TermKey(cand.Term)
		if seen[termKey] || termKey == key {
			continue
		}
		if f.CEFR != "" && (cand.CEFR == nil || *cand.CEFR != f.CEFR) {
			continue
		}
		distance := utils.Levenshtein(termKey, key)
		if distance > maxDistance {
			continue
		}
		fills = append(fills, scored{item: cand, distance: distance, lenDiff: abs(len([]rune(termKey)) - len(r))})
	}
	sort.SliceStable(fills, func(i, j int) bool {
		if fills[i].distance != fills[j].distance {
			return fills[i].distance < fills[j].distance
		}
		if fills[i].lenDiff != fills[j].lenDiff {
			return fills[i].lenDiff < fills[j].lenDiff
		}
		return utils.TermKey(fills[i].item.Term) < utils.TermKey(fills[j].item.Term)
	})
	for _, fill := range fills {
		if len(items) >= pageSize {
			break
		}
		items = append(items, fill.item)
	}
	return items, nil
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// GetByID: a draft entry is invisible to non-admins (404, not just hidden
// from lists) — its existence isn't disclosed either, same rule as a draft
// system deck.
func (s *vocabularyItemService) GetByID(ctx context.Context, id, userID string, isAdmin bool) (*models.VocabularyItem, error) {
	m, err := s.repo.GetByID(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "get vocabulary item failed", appErr, "id", id)
		return nil, appErr
	}
	if m.Status != enums.PublishStatusPublished && !isAdmin {
		return nil, common.NotFound("vocabulary item not found")
	}
	s.enrichWordForms(ctx, m)
	slog.InfoContext(ctx, "vocabulary item found", "id", m.ID)
	return m, nil
}

// enrichWordForms fills the read-only morphology the detail screen renders
// when the stored entry has none. Seed rows carry WordNet/CMUdict data but no
// forms; LLM-authored rows already have richer stored forms, which win.
func (s *vocabularyItemService) enrichWordForms(ctx context.Context, m *models.VocabularyItem) {
	if len(m.Details.WordForms) > 0 {
		return
	}
	pos := ""
	if m.PartOfSpeech != nil {
		pos = string(*m.PartOfSpeech)
	}
	groups := utils.WordFormGroups(m.Term, pos)
	if len(groups) == 0 {
		return
	}
	var forms []models.WordForm
	if err := utils.MapSlice(&forms, groups); err != nil {
		logger.Report(ctx, "map generated word forms failed", err, "term", m.Term)
		return
	}
	m.Details.WordForms = forms
}

func cefrPointer(value enums.CEFR) *enums.CEFR { return &value }

// Create adds the caller's own custom word. Always published: no review
// step for personal words.
func (s *vocabularyItemService) Create(ctx context.Context, userID string, req requests.CreateVocabularyItem) (*models.VocabularyItem, error) {
	i := &models.VocabularyItem{}
	if err := utils.Map(i, req); err != nil {
		logger.Report(ctx, "map create vocabulary item failed", err)
		return nil, common.Internal()
	}
	i.CEFR = cefrPointer(enums.CEFR(req.CEFR))
	i.Details.IPA = strings.TrimSpace(req.IPA)
	if userID != "" {
		uid := userID
		i.CreatedByUserID = &uid
	}
	i.Status = enums.PublishStatusPublished
	if err := s.repo.Create(ctx, i); err != nil {
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "create vocabulary item failed", appErr)
		return nil, appErr
	}
	slog.InfoContext(ctx, "vocabulary item created", "id", i.ID)
	return i, nil
}

// CreateSystemEntry adds a shared dictionary entry (admin-only), starting
// as draft until explicitly published.
func (s *vocabularyItemService) CreateSystemEntry(ctx context.Context, req requests.CreateVocabularyItem) (*models.VocabularyItem, error) {
	i := &models.VocabularyItem{}
	if err := utils.Map(i, req); err != nil {
		logger.Report(ctx, "map create system vocabulary item failed", err)
		return nil, common.Internal()
	}
	i.CEFR = cefrPointer(enums.CEFR(req.CEFR))
	i.Details.IPA = strings.TrimSpace(req.IPA)
	i.Status = enums.PublishStatusDraft
	if err := s.repo.Create(ctx, i); err != nil {
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "create system vocabulary item failed", appErr)
		return nil, appErr
	}
	slog.InfoContext(ctx, "system vocabulary item created", "id", i.ID)
	return i, nil
}

// Update edits a shared dictionary entry. Rejects a user's custom word
// (CreatedByUserID set) even though the route is admin-gated — an admin
// account is still not the entry's owner, and ownership stays with the
// user who submitted it.
func (s *vocabularyItemService) Update(ctx context.Context, id string, req requests.UpdateVocabularyItem) (*models.VocabularyItem, error) {
	i, err := s.repo.GetByID(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "get vocabulary item for update failed", appErr, "id", id)
		return nil, appErr
	}
	if i.CreatedByUserID != nil {
		return nil, common.Forbidden("cannot modify a user-submitted word")
	}
	if req.Term != nil {
		i.Term = *req.Term
	}
	if req.Definition != nil {
		i.Definition = *req.Definition
	}
	if req.CEFR != nil {
		i.CEFR = cefrPointer(enums.CEFR(*req.CEFR))
	}
	if req.PartOfSpeech != nil {
		i.PartOfSpeech = req.PartOfSpeech
	}
	if req.Status != nil {
		i.Status = *req.Status
	}
	if req.IPA != nil {
		i.Details.IPA = strings.TrimSpace(*req.IPA)
	}
	if err := s.repo.Update(ctx, i); err != nil {
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "update vocabulary item failed", appErr, "id", id)
		return nil, appErr
	}
	slog.InfoContext(ctx, "vocabulary item updated", "id", i.ID)
	return i, nil
}

func (s *vocabularyItemService) Delete(ctx context.Context, id string) error {
	i, err := s.repo.GetByID(ctx, id)
	if err != nil {
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "get vocabulary item for delete failed", appErr, "id", id)
		return appErr
	}
	if i.CreatedByUserID != nil {
		return common.Forbidden("cannot delete a user-submitted word")
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "delete vocabulary item failed", appErr, "id", id)
		return appErr
	}
	slog.InfoContext(ctx, "vocabulary item deleted", "id", id)
	return nil
}

// Lookup resolves a term to the caller's visible dictionary entry: their own
// entry first, then the published curated one. When the exact term key misses,
// inflection candidates are tried in order (running → run) and the surface form
// is returned as matchedForm so the UI can say "from running". A miss is
// (nil, false, "", nil) — a normal answer in a reading flow, not a 404. saved
// reports whether the entry is already in the caller's library.
func (s *vocabularyItemService) Lookup(ctx context.Context, userID, term string) (*models.VocabularyItem, bool, string, error) {
	key := utils.TermKey(term)
	if key == "" {
		return nil, false, "", common.BadRequest("term is required")
	}
	if len([]rune(key)) > common.TermMaxLength {
		return nil, false, "", common.BadRequest("term is too long")
	}
	item, err := s.lookupKey(ctx, userID, key)
	if err != nil {
		return nil, false, "", err
	}
	matchedForm := ""
	if item == nil {
		for _, base := range utils.BaseFormCandidates(key) {
			item, err = s.lookupKey(ctx, userID, base)
			if err != nil {
				return nil, false, "", err
			}
			if item != nil {
				matchedForm = key
				break
			}
		}
	}
	if item == nil {
		slog.InfoContext(ctx, "vocabulary lookup missed", "termKey", key)
		return nil, false, "", nil
	}

	saved := false
	if _, sErr := s.userVocab.Get(ctx, userID, item.ID); sErr == nil {
		saved = true
	} else if !errors.Is(sErr, gorm.ErrRecordNotFound) {
		appErr := common.FromDBError(sErr, "user vocabulary")
		logger.Report(ctx, "lookup saved state failed", appErr, "itemID", item.ID)
		return nil, false, "", appErr
	}
	slog.InfoContext(ctx, "vocabulary lookup hit", "termKey", key, "matchedForm", matchedForm, "itemID", item.ID, "saved", saved)
	return item, saved, matchedForm, nil
}

// lookupKey resolves one normalized key, treating record-not-found as a normal
// nil (the next candidate may resolve).
func (s *vocabularyItemService) lookupKey(ctx context.Context, userID, key string) (*models.VocabularyItem, error) {
	item, err := s.repo.GetVisibleByTermKey(ctx, userID, key)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "lookup vocabulary item failed", appErr, "termKey", key)
		return nil, appErr
	}
	return item, nil
}

func (s *vocabularyItemService) AddWord(ctx context.Context, userID string, req requests.AddUserVocabularyWord) (*models.VocabularyItem, error) {
	term := utils.TidyTerm(req.Term)
	if term == "" {
		return nil, common.BadRequest("term is required")
	}
	key := utils.TermKey(term)
	if key == "" {
		return nil, common.BadRequest("term is required")
	}
	// TermKey only case-folds, so a punctuation-only term ("!!!") still
	// yields a non-empty key with no dictionary identity. Reject it here,
	// before any DB call, like a blank term.
	if !strings.ContainsFunc(key, func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsNumber(r)
	}) {
		return nil, common.BadRequest("term is required")
	}

	item, err := s.repo.GetVisibleByTermKey(ctx, userID, key)
	switch {
	case err == nil:
		// A visible entry is enrolled, never rewritten. A definition the
		// caller typed for an existing word cannot be stored (no per-user
		// override), so reject it instead of silently discarding it.
		if strings.TrimSpace(req.Definition) != "" && req.Definition != item.Definition {
			return nil, common.Conflict("word already exists in the dictionary")
		}
	case errors.Is(err, gorm.ErrRecordNotFound):
		item = &models.VocabularyItem{
			Term:       term,
			Definition: req.Definition,
			CEFR:       cefrPointer(enums.CEFR(req.CEFR)),
			Status:     enums.PublishStatusPublished,
		}
		uid := userID
		item.CreatedByUserID = &uid
		if req.PartOfSpeech != nil {
			pos := enums.VocabularyPartOfSpeech(*req.PartOfSpeech)
			item.PartOfSpeech = &pos
		}
		if req.Details != nil {
			if mErr := utils.Map(&item.Details, req.Details); mErr != nil {
				logger.Report(ctx, "map added word details failed", mErr)
				return nil, common.Internal()
			}
		}
		item.Details = sanitizeDetails(item.Details)
		item.Details = prependContext(item.Details, req.Context)
		// Stub is server-owned truth: an empty definition is exactly the
		// enroll-without-definition path, regardless of request details.
		item.Details.Stub = strings.TrimSpace(req.Definition) == ""

		if cErr := s.repo.Create(ctx, item); cErr != nil {
			if isDuplicateKey(cErr) {
				found, fErr := s.repo.GetVisibleByTermKey(ctx, userID, key)
				if fErr != nil {
					appErr := common.FromDBError(fErr, "vocabulary item")
					logger.Report(ctx, "re-read added word after duplicate failed", appErr, "termKey", key)
					return nil, appErr
				}
				item = found
				break
			}
			appErr := common.FromDBError(cErr, "vocabulary item")
			logger.Report(ctx, "create added word failed", appErr, "termKey", key)
			return nil, appErr
		}
	case err != nil:
		appErr := common.FromDBError(err, "vocabulary item")
		logger.Report(ctx, "lookup added word failed", appErr, "termKey", key)
		return nil, appErr
	}

	if err := s.enroll(ctx, userID, item.ID, req.SourceType, req.SourceID, noteSeed(req.Context)); err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "vocabulary word added", "itemID", item.ID, "termKey", key)
	return item, nil
}

const (
	detailsFieldCap        = 400
	detailsContextsCap     = 4
	detailsCollocationsCap = 6
	detailsFormsCap        = 4
	detailsListCap         = 8
)

// sanitizeDetails caps client-supplied details so one request cannot bloat
// the jsonb document. The LLM path has its own caps; this is the write-path
// guard for edited drafts.
func sanitizeDetails(d models.VocabularyDetails) models.VocabularyDetails {
	capText := func(s string) string {
		s = strings.TrimSpace(s)
		if r := []rune(s); len(r) > detailsFieldCap {
			return string(r[:detailsFieldCap])
		}
		return s
	}
	d.IPA = capText(d.IPA)
	d.AudioUS = capText(d.AudioUS)
	d.AudioUK = capText(d.AudioUK)
	d.Syllables = capText(d.Syllables)
	d.StressTip = capText(d.StressTip)
	d.CommonSlip = capText(d.CommonSlip)
	d.LongDefinition = capText(d.LongDefinition)
	d.Etymology = capText(d.Etymology)
	capList := func(in []string) []string {
		out := make([]string, 0, len(in))
		for _, v := range in {
			if v = capText(v); v != "" {
				out = append(out, v)
			}
			if len(out) == detailsListCap {
				break
			}
		}
		return out
	}
	d.Pronunciations = capList(d.Pronunciations)
	d.Synonyms = capList(d.Synonyms)
	d.Antonyms = capList(d.Antonyms)

	contexts := make([]models.VocabularyContext, 0, len(d.Contexts))
	for _, c := range d.Contexts {
		c.Label = capText(c.Label)
		c.Quote = capText(c.Quote)
		if c.Quote == "" {
			continue
		}
		contexts = append(contexts, c)
		if len(contexts) == detailsContextsCap {
			break
		}
	}
	d.Contexts = contexts

	collocations := make([]models.Collocation, 0, len(d.Collocations))
	for _, c := range d.Collocations {
		c.Phrase = capText(c.Phrase)
		c.Pattern = capText(c.Pattern)
		c.Example = capText(c.Example)
		if c.Phrase == "" {
			continue
		}
		collocations = append(collocations, c)
		if len(collocations) == detailsCollocationsCap {
			break
		}
	}
	d.Collocations = collocations

	forms := make([]models.WordForm, 0, len(d.WordForms))
	for _, f := range d.WordForms {
		f.FormType = capText(f.FormType)
		kept := make([]string, 0, len(f.Forms))
		for _, form := range f.Forms {
			if form = capText(form); form != "" {
				kept = append(kept, form)
			}
		}
		if f.FormType == "" || len(kept) == 0 {
			continue
		}
		f.Forms = kept
		forms = append(forms, f)
		if len(forms) == detailsFormsCap {
			break
		}
	}
	d.WordForms = forms
	return d
}

// prependContext makes the learner's own sentence the first context quote,
// once, without displacing the generated contexts beyond the cap.
func prependContext(d models.VocabularyDetails, context string) models.VocabularyDetails {
	context = strings.TrimSpace(context)
	if context == "" {
		return d
	}
	for _, c := range d.Contexts {
		if c.Quote == context {
			return d
		}
	}
	d.Contexts = append([]models.VocabularyContext{{Label: "From the text", Quote: context}}, d.Contexts...)
	if len(d.Contexts) > detailsContextsCap {
		d.Contexts = d.Contexts[:detailsContextsCap]
	}
	return d
}

// enroll creates the per-user row only when it does not exist. An existing
// enrolment is never touched: a re-add must not reset note, source, mastery,
// or the SRS schedule, and only a new enrolment counts against the word cap.
// noteSeed turns the capture sentence into an enrolment note, nil when blank.
func noteSeed(context string) *string {
	note := strings.TrimSpace(context)
	if note == "" {
		return nil
	}
	return &note
}

func (s *vocabularyItemService) enroll(ctx context.Context, userID, itemID, source string, sourceID, note *string) error {
	existing, err := s.userVocab.Get(ctx, userID, itemID)
	switch {
	case err == nil:
		// A re-save may fill a NULL note, but never replaces the learner's
		// own note. Existing rows otherwise stay untouched (no cap charge).
		if existing.Note == nil && note != nil {
			if nErr := s.userVocab.FillNoteIfNull(ctx, userID, itemID, note); nErr != nil {
				appErr := common.FromDBError(nErr, "user vocabulary")
				logger.Report(ctx, "fill enrolment note failed", appErr, "itemID", itemID)
				return appErr
			}
			slog.InfoContext(ctx, "enrolment note filled", "itemID", itemID)
		}
		return nil
	case !errors.Is(err, gorm.ErrRecordNotFound):
		appErr := common.FromDBError(err, "user vocabulary")
		logger.Report(ctx, "lookup enrolment failed", appErr, "itemID", itemID)
		return appErr
	}

	owned, cErr := s.userVocab.CountByUser(ctx, userID)
	if cErr != nil {
		appErr := common.FromDBError(cErr, "user vocabulary")
		logger.Report(ctx, "count saved words failed", appErr)
		return appErr
	}
	if owned >= common.MaxUserWords {
		return common.UnprocessableEntity("word list limit reached")
	}
	now := time.Now().UTC()
	src := enums.VocabularySourceManual
	if source != "" {
		src = enums.VocabularySource(source)
	}
	u := &models.UserVocabulary{
		UserID:     userID,
		ItemID:     itemID,
		SourceType: src,
		SourceID:   sourceID,
		Note:       note,
		SRSDueAt:   &now,
	}
	if uErr := s.userVocab.Upsert(ctx, u); uErr != nil {
		appErr := common.FromDBError(uErr, "user vocabulary")
		logger.Report(ctx, "enrol added word failed", appErr, "itemID", itemID)
		return appErr
	}
	return nil
}

func isDuplicateKey(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
