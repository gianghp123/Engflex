package controllers

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path"
	"regexp"
	"strings"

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
// may declare.
const maxImportFileCount = 300

// maxContentBytes caps one uploaded question document. A full TOEIC test
// is a few hundred kilobytes; this leaves generous headroom while keeping
// a runaway client from streaming a gigabyte into memory.
const maxContentBytes = 16 << 20

// maxMediaUploadBytes caps one admin-uploaded exam audio/image asset.
const maxMediaUploadBytes = 50 * 1024 * 1024

var mediaSlugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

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

// ImportTOEICLocal godoc
// @Summary      Import a TOEIC test from a content.json + images/audio folder (admin)
// @Description  The browser sends content.json plus every referenced image/
// @Description  audio file as one multipart request; the server verifies
// @Description  each file's sha256 against content.json, uploads to MinIO,
// @Description  rewrites asset ids, and creates the draft test.
// @Tags         exams
// @Security     BearerAuth
// @Accept       multipart/form-data
// @Produce      json
// @Param        categorySlug formData string true "exam category slug"
// @Param        categoryTitle formData string true "exam category title"
// @Param        testSlug formData string true "new test's slug"
// @Param        content formData file true "content.json"
// @Param        files formData []file true "every image/audio file referenced by content.json" collectionFormat(multi)
// @Success      201 {object} common.ApiResponse{data=responses.AuthoringTest}
// @Router       /exam-tests/import-toeic-local [post]
func (h *AuthoringController) ImportTOEICLocal(c *gin.Context) {
	if h.storage == nil {
		common.Fail(c, common.New(http.StatusServiceUnavailable, "uploads are not configured"))
		return
	}
	categorySlug := strings.TrimSpace(c.PostForm("categorySlug"))
	categoryTitle := strings.TrimSpace(c.PostForm("categoryTitle"))
	testSlug := strings.TrimSpace(c.PostForm("testSlug"))
	if !mediaSlugPattern.MatchString(categorySlug) || !mediaSlugPattern.MatchString(testSlug) {
		common.Fail(c, common.BadRequest("categorySlug and testSlug must be lowercase words separated by single hyphens"))
		return
	}
	if categoryTitle == "" {
		common.Fail(c, common.BadRequest("categoryTitle is required"))
		return
	}

	contentFile, err := c.FormFile("content")
	if err != nil {
		common.Fail(c, common.BadRequest("content.json file is required"))
		return
	}
	contentRaw, err := readFormFile(contentFile, maxContentBytes)
	if err != nil {
		common.Fail(c, common.New(http.StatusRequestEntityTooLarge, "content.json too large or unreadable"))
		return
	}
	parsed, err := toeic.ParseContent(contentRaw)
	if err != nil {
		common.Fail(c, common.UnprocessableEntity(err.Error()))
		return
	}

	form, err := c.MultipartForm()
	if err != nil {
		common.Fail(c, common.BadRequest("expected multipart/form-data"))
		return
	}
	files := form.File["files"]
	if len(files) == 0 {
		common.Fail(c, common.BadRequest("no media files uploaded"))
		return
	}
	if len(files) > maxImportFileCount {
		common.Fail(c, common.BadRequest("too many files in one import"))
		return
	}
	byBasename := make(map[string]*multipart.FileHeader, len(files))
	for _, fh := range files {
		byBasename[path.Base(fh.Filename)] = fh
	}

	// Resolve every declared asset to its uploaded file, verify its hash
	// against what content.json declares, and upload under the same key
	// convention UploadMedia uses — a folder import and a manual per-asset
	// upload land in the same shape.
	rewrite := make(map[string]string, len(parsed.Assets))
	for _, asset := range parsed.Assets {
		basename := path.Base(asset.SourceID)
		fh, ok := byBasename[basename]
		if !ok {
			common.Fail(c, common.BadRequest("missing uploaded file for "+basename))
			return
		}
		data, err := readFormFile(fh, maxMediaUploadBytes)
		if err != nil {
			common.Fail(c, common.New(http.StatusRequestEntityTooLarge, basename+" too large or unreadable"))
			return
		}
		sum := sha256.Sum256(data)
		hash := hex.EncodeToString(sum[:])
		if !strings.EqualFold(hash, asset.SHA256) {
			common.Fail(c, common.UnprocessableEntity("hash mismatch for "+basename+" — file does not match content.json"))
			return
		}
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
		contentType := fh.Header.Get("Content-Type")
		if contentType == "" {
			contentType = fallbackMIME
		}
		if err := h.storage.Upload(c.Request.Context(), "toeic", objectKey, bytes.NewReader(data), int64(len(data)), contentType); err != nil {
			logger.Report(c.Request.Context(), "toeic import media upload failed", common.Internal(), "key", objectKey, "error", err)
			common.Fail(c, common.Internal())
			return
		}
		rewrite[asset.SourceID] = "toeic/" + objectKey
	}

	rewritten, err := rewriteAssetIDs(contentRaw, rewrite)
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

// readFormFile reads one multipart file fully, rejecting anything over max
// (the +1 lets us distinguish "exactly max" from "over max" with one read).
func readFormFile(fh *multipart.FileHeader, max int64) ([]byte, error) {
	f, err := fh.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("file exceeds size limit")
	}
	return data, nil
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
