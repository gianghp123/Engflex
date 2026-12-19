package controllers

import (
	"strings"

	"github.com/gin-gonic/gin"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/modules/vocabulary/dtos/requests"
	"engflex-api/internal/modules/vocabulary/dtos/responses"
	"engflex-api/internal/modules/vocabulary/services"
	"engflex-api/internal/server/middleware"
	"engflex-api/internal/utils"
)

// VocabularyItemController exposes the shared dictionary.
type VocabularyItemController struct {
	items services.VocabularyItemService
	audio services.WordAudioService
}

// NewVocabularyItemController wires the controller to the service. The audio
// service is optional so existing lookup/list tests stay focused; the module
// always supplies it.
func NewVocabularyItemController(items services.VocabularyItemService, audio ...services.WordAudioService) *VocabularyItemController {
	ctl := &VocabularyItemController{items: items}
	if len(audio) > 0 {
		ctl.audio = audio[0]
	}
	return ctl
}

// List godoc
// @Summary      List vocabulary items
// @Tags         vocabulary-items
// @Security     BearerAuth
// @Produce      json
// @Param        search query string false "term or definition search"
// @Param        cefr query string false "CEFR level"
// @Param        publishStatus query string false "draft or published (admin only)"
// @Param        page query int false "page number"
// @Param        pageSize query int false "page size"
// @Success      200 {object} common.ApiResponse{data=[]responses.VocabularyItem}
// @Router       /vocabulary-items [get]
func (h *VocabularyItemController) List(c *gin.Context) {
	var req requests.ListVocabulary
	if err := c.ShouldBindQuery(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	page, pageSize := utils.ParsePagination(c)
	req.Page, req.PageSize = page, pageSize
	items, total, err := h.items.List(c.Request.Context(), req, middleware.Role(c) == enums.UserRoleAdmin)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dtos []responses.VocabularyItem
	_ = utils.MapSlice(&dtos, items)
	common.Paginated(c, "vocabulary items", dtos, page, pageSize, total)
}

// GetByID godoc
// @Summary      Get one vocabulary item
// @Tags         vocabulary-items
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "item id"
// @Success      200 {object} common.ApiResponse{data=responses.VocabularyItem}
// @Router       /vocabulary-items/{id} [get]
func (h *VocabularyItemController) GetByID(c *gin.Context) {
	m, err := h.items.GetByID(c.Request.Context(), c.Param("id"), middleware.UserID(c), middleware.Role(c) == enums.UserRoleAdmin)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.VocabularyItem
	_ = utils.Map(&dto, m)
	common.OK(c, "vocabulary item", dto)
}

// Create godoc
// @Summary      Add a custom vocabulary word
// @Tags         vocabulary-items
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body requests.CreateVocabularyItem true "word payload"
// @Success      201 {object} common.ApiResponse{data=responses.VocabularyItem}
// @Router       /vocabulary-items [post]
func (h *VocabularyItemController) Create(c *gin.Context) {
	var req requests.CreateVocabularyItem
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	m, err := h.items.Create(c.Request.Context(), middleware.UserID(c), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.VocabularyItem
	_ = utils.Map(&dto, m)
	common.Created(c, "vocabulary item created", dto)
}

// CreateSystemEntry godoc
// @Summary      Add a shared dictionary entry (admin)
// @Tags         vocabulary-items
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body requests.CreateVocabularyItem true "word payload"
// @Success      201 {object} common.ApiResponse{data=responses.VocabularyItem}
// @Router       /admin/vocabulary-items [post]
func (h *VocabularyItemController) CreateSystemEntry(c *gin.Context) {
	var req requests.CreateVocabularyItem
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	m, err := h.items.CreateSystemEntry(c.Request.Context(), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.VocabularyItem
	_ = utils.Map(&dto, m)
	common.Created(c, "vocabulary item created", dto)
}

// Lookup godoc
// @Summary      Look up one term in the dictionary
// @Description  Exact normalized match first, then inflection candidates; the caller's own entry wins, else the published curated one. matchedForm reports the surface form. A miss returns 200 with no item.
// @Tags         vocabulary-items
// @Security     BearerAuth
// @Produce      json
// @Param        term query string true "term to look up"
// @Success      200 {object} common.ApiResponse{data=responses.VocabularyLookup}
// @Router       /vocabulary-items/lookup [get]
func (h *VocabularyItemController) Lookup(c *gin.Context) {
	item, saved, matchedForm, err := h.items.Lookup(c.Request.Context(), middleware.UserID(c), c.Query("term"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	dto := responses.VocabularyLookup{
		Personal: item != nil && item.CreatedByUserID != nil,
		Saved:    saved,
	}
	if matchedForm != "" {
		dto.MatchedForm = matchedForm
		if item != nil {
			formType := ""
			for _, group := range item.Details.WordForms {
				for _, form := range group.Forms {
					if strings.EqualFold(form, matchedForm) {
						formType = group.FormType
						break
					}
				}
				if formType != "" {
					break
				}
			}
			if formType == "" {
				pos := ""
				if item.PartOfSpeech != nil {
					pos = string(*item.PartOfSpeech)
				}
				formType = utils.FormTypeFor(item.Term, pos, matchedForm)
			}
			dto.FormType = formType
		}
	}
	if item != nil {
		dto.Item = &responses.VocabularyItem{}
		if mErr := utils.Map(dto.Item, item); mErr != nil {
			common.Fail(c, common.Internal())
			return
		}
	}
	common.OK(c, "vocabulary lookup", dto)
}

// Audio godoc
// @Summary      Get or lazily synthesize a word's audio
// @Description  Returns the cached lesson-audio object key. On a miss the pronounce container synthesizes a 16 kHz WAV, uploads it to MinIO, and records the key on details.audioUs.
// @Tags         vocabulary-items
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "vocabulary item id"
// @Success      200 {object} common.ApiResponse{data=responses.VocabularyItemAudio}
// @Router       /vocabulary-items/{id}/audio [get]
func (h *VocabularyItemController) Audio(c *gin.Context) {
	item, err := h.items.GetByID(c.Request.Context(), c.Param("id"), middleware.UserID(c), false)
	if err != nil {
		common.Fail(c, err)
		return
	}
	if h.audio == nil {
		common.Fail(c, common.ServiceUnavailable("word audio unavailable"))
		return
	}
	key, err := h.audio.Ensure(c.Request.Context(), item)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "vocabulary item audio", responses.VocabularyItemAudio{AudioUS: key})
}

// WordAudio godoc
// @Summary      Get or lazily synthesize any word's audio
// @Description  Lazy TTS for a word from lesson feedback (not necessarily a vocabulary item). Returns the cached lesson-audio object key; the first request synthesizes and caches a 16 kHz WAV.
// @Tags         vocabulary-items
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body requests.WordAudio true "word to synthesize"
// @Success      200 {object} common.ApiResponse{data=responses.VocabularyItemAudio}
// @Router       /vocabulary-items/word-audio [post]
func (h *VocabularyItemController) WordAudio(c *gin.Context) {
	var req requests.WordAudio
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	if h.audio == nil {
		common.Fail(c, common.ServiceUnavailable("word audio unavailable"))
		return
	}
	key, err := h.audio.EnsureWord(c.Request.Context(), req.Term)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "word audio", responses.VocabularyItemAudio{AudioUS: key})
}

// Update godoc
// @Summary      Update a shared dictionary entry (admin)
// @Tags         vocabulary-items
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id path string true "item id"
// @Param        request body requests.UpdateVocabularyItem true "update payload"
// @Success      200 {object} common.ApiResponse{data=responses.VocabularyItem}
// @Router       /vocabulary-items/{id} [put]
func (h *VocabularyItemController) Update(c *gin.Context) {
	var req requests.UpdateVocabularyItem
	if err := c.ShouldBindJSON(&req); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	m, err := h.items.Update(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	var dto responses.VocabularyItem
	_ = utils.Map(&dto, m)
	common.OK(c, "vocabulary item updated", dto)
}

// Delete godoc
// @Summary      Delete a shared dictionary entry (admin)
// @Tags         vocabulary-items
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "item id"
// @Success      200 {object} common.ApiResponse
// @Router       /vocabulary-items/{id} [delete]
func (h *VocabularyItemController) Delete(c *gin.Context) {
	if err := h.items.Delete(c.Request.Context(), c.Param("id")); err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "vocabulary item deleted", nil)
}
