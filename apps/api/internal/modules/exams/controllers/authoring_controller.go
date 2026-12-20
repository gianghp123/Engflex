package controllers

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/exams/toeic"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/exams/dtos/requests"
	"engflex-api/internal/modules/exams/dtos/responses"
	"engflex-api/internal/modules/exams/services"
	"engflex-api/internal/storage"
)

// maxImportFileCount caps how many assets one folder-import's content.json
// may declare, independent of their combined size (a presigned upload
// bypasses the API server, so total byte size is no longer something the
// server can cap).
const maxImportFileCount = 300

// maxContentBytes caps one uploaded question document. A full TOEIC test
// is a few hundred kilobytes; this leaves generous headroom while keeping
// a runaway client from streaming a gigabyte into memory.
const maxContentBytes = 16 << 20

// maxMediaUploadBytes caps one admin-uploaded exam audio/image asset.
const maxMediaUploadBytes = 50 * 1024 * 1024

var mediaSlugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// presignExpiry bounds how long a presigned upload URL stays valid — long
// enough for an admin to upload every file in a folder, short enough that
// a leaked URL is useless soon after.
const presignExpiry = 15 * time.Minute

// mediaFolderForExt maps a lowercase, jpeg-normalized-to-jpg file extension
// to the MinIO folder, asset kind, and content-type fallback — the one
// place every media-accepting handler (manual upload, TOEIC import) agrees
// on what's acceptable.
func mediaFolderForExt(ext string) (folder, mediaType, fallbackMIME string, ok bool) {
	switch ext {
	case ".mp3":
		return "audio", "audio", "audio/mpeg", true
	case ".jpg":
		return "images", "image", "image/jpeg", true
	case ".png":
		return "images", "image", "image/png", true
	case ".webp":
		return "images", "image", "image/webp", true
	case ".gif":
		return "images", "image", "image/gif", true
	default:
		return "", "", "", false
	}
}

type AuthoringController struct {
	authoring *services.AuthoringService
	storage   *storage.Client
}

func NewAuthoringController(authoring *services.AuthoringService, storageClient *storage.Client) *AuthoringController {
	return &AuthoringController{authoring: authoring, storage: storageClient}
}

func toAuthoringDTO(d *services.Draft) responses.AuthoringTest {
	return responses.AuthoringTest{
		ID:              d.Test.ID,
		CategoryID:      d.Test.CategoryID,
		SourceKey:       d.Test.SourceKey,
		Slug:            d.Test.Slug,
		Title:           d.Test.Title,
		Skill:           d.Test.Skill,
		SubType:         d.Test.SubType,
		Status:          d.Test.Status,
		Origin:          d.Test.Origin,
		Content:         json.RawMessage(d.Test.Content),
		ValidationError: d.ValidationError,
		CreatedAt:       d.Test.CreatedAt,
		UpdatedAt:       d.Test.UpdatedAt,
	}
}

// bindBounded reads a size-capped JSON body. Without the cap the content
// document is an unbounded allocation driven by the request.
func bindBounded(c *gin.Context, out any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxContentBytes)
	if err := c.ShouldBindJSON(out); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			common.Fail(c, common.BadRequest("exam content is too large"))
			return false
		}
		common.Fail(c, common.BadRequest(err.Error()))
		return false
	}
	return true
}

// GetAuthoringTest godoc
// @Summary      Get a test for authoring, answer keys included
// @Tags         exams
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "test UUID"
// @Success      200 {object} common.ApiResponse{data=responses.AuthoringTest}
// @Router       /admin/exam-tests/{id} [get]
func (h *AuthoringController) GetAuthoringTest(c *gin.Context) {
	draft, err := h.authoring.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "exam test", toAuthoringDTO(draft))
}

// CreateTest godoc
// @Summary      Create a draft exam test
// @Tags         exams
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body requests.CreateExamTest true "test payload"
// @Success      201 {object} common.ApiResponse{data=responses.AuthoringTest}
// @Router       /exam-tests [post]
func (h *AuthoringController) CreateTest(c *gin.Context) {
	var req requests.CreateExamTest
	if !bindBounded(c, &req) {
		return
	}
	draft, err := h.authoring.Create(c.Request.Context(), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.Created(c, "exam test created", toAuthoringDTO(draft))
}

// UpdateTest godoc
// @Summary      Replace a test's content
// @Tags         exams
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id path string true "test UUID"
// @Param        request body requests.UpdateExamTest true "test payload"
// @Success      200 {object} common.ApiResponse{data=responses.AuthoringTest}
// @Router       /exam-tests/{id} [put]
func (h *AuthoringController) UpdateTest(c *gin.Context) {
	var req requests.UpdateExamTest
	if !bindBounded(c, &req) {
		return
	}
	draft, err := h.authoring.Update(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "exam test updated", toAuthoringDTO(draft))
}

// PublishTest godoc
// @Summary      Publish a test to the learner catalogue
// @Description  Rejected with 422 unless the content document passes the same validator the import scripts use.
// @Tags         exams
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "test UUID"
// @Success      200 {object} common.ApiResponse{data=responses.AuthoringTest}
// @Router       /exam-tests/{id}/publish [post]
func (h *AuthoringController) PublishTest(c *gin.Context) {
	draft, err := h.authoring.Publish(c.Request.Context(), c.Param("id"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "exam test published", toAuthoringDTO(draft))
}

// UnpublishTest godoc
// @Summary      Withdraw a test from the learner catalogue
// @Tags         exams
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "test UUID"
// @Success      200 {object} common.ApiResponse{data=responses.AuthoringTest}
// @Router       /exam-tests/{id}/unpublish [post]
func (h *AuthoringController) UnpublishTest(c *gin.Context) {
	draft, err := h.authoring.Unpublish(c.Request.Context(), c.Param("id"))
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "exam test unpublished", toAuthoringDTO(draft))
}

// DeleteTest godoc
// @Summary      Delete a test
// @Tags         exams
// @Security     BearerAuth
// @Produce      json
// @Param        id path string true "test UUID"
// @Success      200 {object} common.ApiResponse
// @Router       /exam-tests/{id} [delete]
func (h *AuthoringController) DeleteTest(c *gin.Context) {
	if err := h.authoring.Delete(c.Request.Context(), c.Param("id")); err != nil {
		common.Fail(c, err)
		return
	}
	common.OK(c, "exam test deleted", nil)
}

// UploadMedia godoc
// @Summary      Upload an exam audio or image asset to MinIO
// @Description  Stores media under bucket toeic|ielts at <categorySlug>/<testSlug>/(audio|images)/<testSlug>-<id>.<ext> and returns sourceId + sha256.
// @Tags         exams
// @Security     BearerAuth
// @Accept       multipart/form-data
// @Produce      json
// @Param        examType     formData string true  "Exam type (toeic or ielts)"
// @Param        categorySlug formData string true  "Category slug"
// @Param        testSlug     formData string true  "Test slug"
// @Param        kind         formData string false "Expected asset kind (audio or image)"
// @Param        file         formData file   true  "Audio (.mp3) or image (.jpg, .png, .webp, .gif)"
// @Success      200 {object} common.ApiResponse{data=responses.UploadedExamMedia}
// @Router       /exam-tests/upload [post]
func (h *AuthoringController) UploadMedia(c *gin.Context) {
	if h.storage == nil {
		common.Fail(c, common.New(http.StatusServiceUnavailable, "uploads are not configured"))
		return
	}
	examType := enums.ExamType(strings.TrimSpace(c.PostForm("examType")))
	if examType != enums.ExamTypeTOEIC && examType != enums.ExamTypeIELTS {
		common.Fail(c, common.BadRequest("examType must be toeic or ielts"))
		return
	}
	categorySlug := strings.TrimSpace(c.PostForm("categorySlug"))
	testSlug := strings.TrimSpace(c.PostForm("testSlug"))
	if !mediaSlugPattern.MatchString(categorySlug) || !mediaSlugPattern.MatchString(testSlug) {
		common.Fail(c, common.BadRequest("categorySlug and testSlug must be lowercase words separated by single hyphens"))
		return
	}
	file, err := c.FormFile("file")
	if err != nil {
		common.Fail(c, common.BadRequest("file is required"))
		return
	}
	if file.Size > maxMediaUploadBytes {
		common.Fail(c, common.New(http.StatusRequestEntityTooLarge, "file too large"))
		return
	}
	ext := strings.ToLower(path.Ext(file.Filename))
	if ext == ".jpeg" {
		ext = ".jpg"
	}
	folder, mediaType, fallbackMIME, ok := mediaFolderForExt(ext)
	if !ok {
		common.Fail(c, common.BadRequest("unsupported media format; expected mp3, jpg, png, webp, or gif"))
		return
	}
	if requestedKind := strings.TrimSpace(c.PostForm("kind")); requestedKind != "" && requestedKind != mediaType {
		common.Fail(c, common.BadRequest("uploaded file type does not match requested kind"))
		return
	}

	f, err := file.Open()
	if err != nil {
		common.Fail(c, common.BadRequest("file is required"))
		return
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxMediaUploadBytes+1))
	if err != nil {
		common.Fail(c, common.BadRequest("failed to read uploaded file"))
		return
	}
	if len(data) == 0 {
		common.Fail(c, common.BadRequest("uploaded file is empty"))
		return
	}
	if len(data) > maxMediaUploadBytes {
		common.Fail(c, common.New(http.StatusRequestEntityTooLarge, "file too large"))
		return
	}

	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	filename := fmt.Sprintf("%s-%s%s", testSlug, suffix, ext)
	bucket := string(examType)
	objectKey := fmt.Sprintf("%s/%s/%s/%s", categorySlug, testSlug, folder, filename)
	contentType := file.Header.Get("Content-Type")
	if contentType == "" {
		contentType = fallbackMIME
	}
	if err := h.storage.Upload(c.Request.Context(), bucket, objectKey, bytes.NewReader(data), int64(len(data)), contentType); err != nil {
		logger.Report(c.Request.Context(), "exam media upload failed", common.Internal(), "bucket", bucket, "key", objectKey, "error", err)
		common.Fail(c, common.Internal())
		return
	}
	sourceID := fmt.Sprintf("%s/%s", bucket, objectKey)
	common.OK(c, "exam media uploaded", responses.UploadedExamMedia{
		SourceID: sourceID,
		SHA256:   hash,
		Type:     mediaType,
		URL:      "/api/media/" + sourceID,
	})
}

// validateImportSlugs is the categorySlug/testSlug/categoryTitle check
// shared by the presign and confirm steps — both bind the same three
// fields, and must reject the same way so a presign that succeeds never
// confirms into a different validation error.
func validateImportSlugs(categorySlug, testSlug, categoryTitle string) error {
	if !mediaSlugPattern.MatchString(categorySlug) || !mediaSlugPattern.MatchString(testSlug) {
		return fmt.Errorf("categorySlug and testSlug must be lowercase words separated by single hyphens")
	}
	if categoryTitle == "" {
		return fmt.Errorf("categoryTitle is required")
	}
	return nil
}

// PresignImportTOEICLocal godoc
// @Summary      Get presigned upload URLs for a TOEIC folder import (admin)
// @Description  content.json travels in the request body; every referenced
// @Description  image/audio file does not — the browser PUTs each one
// @Description  directly to its presigned URL, then calls the confirm
// @Description  endpoint once every upload has finished.
// @Tags         exams
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body requests.PresignImportTOEICLocal true "category/test identity + content.json"
// @Success      200 {object} common.ApiResponse{data=responses.PresignedImport}
// @Router       /exam-tests/import-toeic-local/presign [post]
func (h *AuthoringController) PresignImportTOEICLocal(c *gin.Context) {
	if h.storage == nil {
		common.Fail(c, common.New(http.StatusServiceUnavailable, "uploads are not configured"))
		return
	}
	var req requests.PresignImportTOEICLocal
	if !bindBounded(c, &req) {
		return
	}
	categorySlug := strings.TrimSpace(req.CategorySlug)
	testSlug := strings.TrimSpace(req.TestSlug)
	if err := validateImportSlugs(categorySlug, testSlug, strings.TrimSpace(req.CategoryTitle)); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	parsed, err := toeic.ParseContent(req.Content)
	if err != nil {
		common.Fail(c, common.UnprocessableEntity(err.Error()))
		return
	}
	if len(parsed.Assets) > maxImportFileCount {
		common.Fail(c, common.BadRequest("too many files in one import"))
		return
	}

	assets := make([]responses.PresignedImportAsset, 0, len(parsed.Assets))
	for _, asset := range parsed.Assets {
		basename := path.Base(asset.SourceID)
		ext := strings.ToLower(path.Ext(basename))
		if ext == ".jpeg" {
			ext = ".jpg"
		}
		folder, _, fallbackMIME, ok := mediaFolderForExt(ext)
		if !ok {
			common.Fail(c, common.BadRequest("unsupported media format: "+basename))
			return
		}
		suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
		objectKey := fmt.Sprintf("%s/%s/%s/%s-%s%s", categorySlug, testSlug, folder, testSlug, suffix, ext)
		uploadURL, err := h.storage.PresignedPutURL(c.Request.Context(), "toeic", objectKey, presignExpiry)
		if err != nil {
			logger.Report(c.Request.Context(), "toeic import presign failed", common.Internal(), "key", objectKey, "error", err)
			common.Fail(c, common.Internal())
			return
		}
		assets = append(assets, responses.PresignedImportAsset{
			SourceID:    asset.SourceID,
			ObjectKey:   objectKey,
			UploadURL:   uploadURL,
			ContentType: fallbackMIME,
		})
	}
	common.OK(c, "presigned", responses.PresignedImport{
		TestID: parsed.TestID,
		Title:  parsed.Title,
		Assets: assets,
	})
}

// ConfirmImportTOEICLocal godoc
// @Summary      Finish a TOEIC folder import after every asset has been uploaded (admin)
// @Description  Re-verifies each object's real SHA-256 against content.json
// @Description  (the server never saw the uploaded bytes in transit — this
// @Description  is the trust boundary a presigned PUT otherwise skips)
// @Description  before rewriting asset ids and creating the draft test.
// @Tags         exams
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request body requests.ConfirmImportTOEICLocal true "category/test identity + content.json + uploaded object keys"
// @Success      201 {object} common.ApiResponse{data=responses.AuthoringTest}
// @Router       /exam-tests/import-toeic-local/confirm [post]
func (h *AuthoringController) ConfirmImportTOEICLocal(c *gin.Context) {
	if h.storage == nil {
		common.Fail(c, common.New(http.StatusServiceUnavailable, "uploads are not configured"))
		return
	}
	var req requests.ConfirmImportTOEICLocal
	if !bindBounded(c, &req) {
		return
	}
	categorySlug := strings.TrimSpace(req.CategorySlug)
	categoryTitle := strings.TrimSpace(req.CategoryTitle)
	testSlug := strings.TrimSpace(req.TestSlug)
	if err := validateImportSlugs(categorySlug, testSlug, categoryTitle); err != nil {
		common.Fail(c, common.BadRequest(err.Error()))
		return
	}
	parsed, err := toeic.ParseContent(req.Content)
	if err != nil {
		common.Fail(c, common.UnprocessableEntity(err.Error()))
		return
	}

	objectKeyBySource := make(map[string]string, len(req.Assets))
	for _, a := range req.Assets {
		objectKeyBySource[a.SourceID] = a.ObjectKey
	}

	// Resolve every declared asset to its uploaded object and verify the
	// real bytes hash to what content.json declares — the browser uploaded
	// straight to MinIO, so this read-back is the only point the server
	// ever checks what actually landed there.
	rewrite := make(map[string]string, len(parsed.Assets))
	for _, asset := range parsed.Assets {
		basename := path.Base(asset.SourceID)
		objectKey, ok := objectKeyBySource[asset.SourceID]
		if !ok {
			common.Fail(c, common.BadRequest("missing uploaded file for "+basename))
			return
		}
		hash, err := h.storage.HashObject(c.Request.Context(), "toeic", objectKey)
		if err != nil {
			logger.Report(c.Request.Context(), "toeic import verify failed", common.Internal(), "key", objectKey, "error", err)
			common.Fail(c, common.UnprocessableEntity("could not read uploaded file for "+basename))
			return
		}
		if !strings.EqualFold(hash, asset.SHA256) {
			common.Fail(c, common.UnprocessableEntity("hash mismatch for "+basename+" — upload is corrupted or incomplete"))
			return
		}
		rewrite[asset.SourceID] = "toeic/" + objectKey
	}

	rewritten, err := rewriteAssetIDs(req.Content, rewrite)
	if err != nil {
		logger.Report(c.Request.Context(), "toeic import content rewrite failed", common.Internal(), "error", err)
		common.Fail(c, common.Internal())
		return
	}
	if _, err := toeic.ParseContent(rewritten); err != nil {
		logger.Report(c.Request.Context(), "toeic import rewritten content invalid", common.Internal(), "error", err)
		common.Fail(c, common.Internal())
		return
	}

	draft, err := h.authoring.ImportTOEICLocal(c.Request.Context(), categorySlug, categoryTitle, testSlug, parsed.TestID, parsed.Title, rewritten)
	if err != nil {
		common.Fail(c, err)
		return
	}
	common.Created(c, "exam test imported", toAuthoringDTO(draft))
}

// rewriteAssetIDs walks content.json's parsed JSON tree and replaces every
// string value found under an "assetId", "sourceId", or "audioAssetId" key
// with its uploaded counterpart from rewrite — the Go equivalent of the
// Python import pipeline's relocate_content, keeping everything else
// (questions, answer keys, transcripts) byte-identical.
func rewriteAssetIDs(raw []byte, rewrite map[string]string) ([]byte, error) {
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return nil, err
	}
	var visit func(any) any
	visit = func(value any) any {
		switch v := value.(type) {
		case map[string]any:
			out := make(map[string]any, len(v))
			for key, child := range v {
				if s, ok := child.(string); ok && (key == "assetId" || key == "sourceId" || key == "audioAssetId") {
					if mapped, found := rewrite[s]; found {
						out[key] = mapped
						continue
					}
				}
				out[key] = visit(child)
			}
			return out
		case []any:
			out := make([]any, len(v))
			for i, child := range v {
				out[i] = visit(child)
			}
			return out
		default:
			return value
		}
	}
	return json.Marshal(visit(generic))
}
