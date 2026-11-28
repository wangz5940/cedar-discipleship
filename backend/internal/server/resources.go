package server

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	assetdomain "agp/backend/internal/asset"
	"agp/backend/internal/learning"

	pdfapi "github.com/pdfcpu/pdfcpu/pkg/api"
	pdfmodel "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

const (
	assetPlaybackTTL           = 12 * time.Hour
	assetPlaybackSuffix        = ".playback.mp4"
	assetUploadMemoryThreshold = 8 << 20
	pdfRangeTrimConcurrency    = 2
)

var pdfRangeTrimSlots = make(chan struct{}, pdfRangeTrimConcurrency)

func (a *app) handleListAssets(w http.ResponseWriter, r *http.Request) {
	u := mustUser(r)
	groupID := requireGroupID(w, u)
	if groupID == 0 {
		return
	}
	items, err := a.assets.List(r.Context(), groupID, 200)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "assets_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"assets": items})
}

func (a *app) handleDownloadAsset(w http.ResponseWriter, r *http.Request) {
	groupID := requireGroupID(w, mustUser(r))
	if groupID == 0 {
		return
	}
	settings, err := a.groupLearningConfig(r.Context(), groupID)
	if err != nil {
		logBusinessDiagnostic(r, "download_learning_config", err)
		writeError(w, http.StatusInternalServerError, "learning_config_failed")
		return
	}
	if !learning.ResourceDownloadsAllowed(settings) {
		writeError(w, http.StatusForbidden, "resource_download_disabled")
		return
	}
	a.handleAssetContent(w, r)
}

func (a *app) handleAssetContent(w http.ResponseWriter, r *http.Request) {
	u := mustUser(r)
	groupID := requireGroupID(w, u)
	if groupID == 0 {
		return
	}
	id, _ := strconv.ParseUint(r.PathValue("id"), 10, 64)
	file, err := a.assets.DownloadFile(r.Context(), groupID, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "asset_not_found")
		return
	}
	serveAssetFile(w, r, file)
}

func (a *app) handleAssetPlayback(w http.ResponseWriter, r *http.Request) {
	u := mustUser(r)
	groupID := requireGroupID(w, u)
	if groupID == 0 {
		return
	}
	id, _ := strconv.ParseUint(r.PathValue("id"), 10, 64)
	file, err := a.assets.DownloadFile(r.Context(), groupID, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "asset_not_found")
		return
	}
	if !isPlaybackMediaAsset(file) {
		writeError(w, http.StatusBadRequest, "asset_not_video")
		return
	}
	expiresAt := time.Now().Add(assetPlaybackTTL).Unix()
	signature := a.signAssetPlayback(id, groupID, expiresAt)
	playbackURL := fmt.Sprintf(
		"/api/assets/%d/stream?group_id=%d&expires=%d&signature=%s",
		id,
		groupID,
		expiresAt,
		signature,
	)
	response := map[string]any{
		"url":        playbackURL,
		"expires_at": expiresAt,
	}
	if playbackAssetFile(file).AbsolutePath != file.AbsolutePath {
		fallbackSignature := a.signAssetPlaybackSource(id, groupID, expiresAt, "original")
		response["fallback_url"] = fmt.Sprintf(
			"/api/assets/%d/stream?group_id=%d&expires=%d&source=original&signature=%s",
			id,
			groupID,
			expiresAt,
			fallbackSignature,
		)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, response)
}

func (a *app) handleStreamAsset(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseUint(r.PathValue("id"), 10, 64)
	groupID, _ := strconv.ParseUint(r.URL.Query().Get("group_id"), 10, 64)
	expiresAt, _ := strconv.ParseInt(r.URL.Query().Get("expires"), 10, 64)
	source := strings.TrimSpace(r.URL.Query().Get("source"))
	signature := strings.TrimSpace(r.URL.Query().Get("signature"))
	validSignature := source == "" && a.verifyAssetPlayback(id, groupID, expiresAt, signature)
	if source == "original" {
		validSignature = a.verifyAssetPlaybackSource(id, groupID, expiresAt, source, signature)
	}
	if id == 0 || groupID == 0 || expiresAt < time.Now().Unix() || !validSignature {
		if validSignature && id != 0 && groupID != 0 {
			logBusinessDiagnostic(r, "playback_link_expired", nil)
			a.reportPlaybackRejection(r.Context(), groupID, id, "playback_link_expired")
		}
		writeError(w, http.StatusForbidden, "invalid_playback_url")
		return
	}
	if a.db != nil && !a.playbackSessionAllowed(r, groupID) {
		a.reportPlaybackRejection(r.Context(), groupID, id, "playback_session_unavailable")
		writeError(w, http.StatusForbidden, "invalid_playback_url")
		return
	}
	file, err := a.assets.DownloadFile(r.Context(), groupID, id)
	if err != nil || !isPlaybackMediaAsset(file) {
		writeError(w, http.StatusNotFound, "asset_not_found")
		return
	}
	if source == "original" {
		serveAssetFile(w, r, file)
		return
	}
	serveAssetFile(w, r, playbackAssetFile(file))
}

func (a *app) playbackSessionAllowed(r *http.Request, groupID uint64) bool {
	cookie, err := r.Cookie(refreshCookieName)
	if err != nil || cookie.Value == "" {
		logBusinessDiagnostic(r, "playback_cookie_missing", nil)
		return false
	}
	var userID uint64
	err = a.db.QueryRowContext(r.Context(), `SELECT user_id FROM refresh_sessions
		WHERE token_hash=? AND current_group_id=? AND revoked_at IS NULL AND expires_at>?`,
		tokenHash(cookie.Value), groupID, time.Now().UTC()).Scan(&userID)
	if err != nil {
		stage := "playback_session_lookup"
		if errors.Is(err, sql.ErrNoRows) {
			stage = "playback_session_inactive"
		}
		logBusinessDiagnostic(r, stage, err)
		return false
	}
	u, err := a.users.CurrentUser(r.Context(), userID, groupID)
	if err != nil {
		logBusinessDiagnostic(r, "playback_user_lookup", err)
		return false
	}
	if u.CurrentGroupID != groupID {
		logBusinessDiagnostic(r, "playback_group_unavailable", nil)
		return false
	}
	return true
}

func serveAssetFile(w http.ResponseWriter, r *http.Request, file *assetdomain.DownloadFile) {
	fh, err := os.Open(file.AbsolutePath)
	if err != nil {
		writeError(w, http.StatusNotFound, "asset_not_found")
		return
	}
	defer fh.Close()
	info, err := fh.Stat()
	if err != nil || info.IsDir() {
		writeError(w, http.StatusNotFound, "asset_not_found")
		return
	}
	setAssetDownloadHeaders(w, file, info)
	http.ServeContent(w, r, file.OriginalName, info.ModTime(), fh)
}

func (a *app) signAssetPlayback(assetID, groupID uint64, expiresAt int64) string {
	mac := hmac.New(sha256.New, a.secret)
	_, _ = fmt.Fprintf(mac, "%d:%d:%d", assetID, groupID, expiresAt)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (a *app) verifyAssetPlayback(assetID, groupID uint64, expiresAt int64, signature string) bool {
	got, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil {
		return false
	}
	expected, err := base64.RawURLEncoding.DecodeString(a.signAssetPlayback(assetID, groupID, expiresAt))
	return err == nil && hmac.Equal(expected, got)
}

func (a *app) signAssetPlaybackSource(assetID, groupID uint64, expiresAt int64, source string) string {
	mac := hmac.New(sha256.New, a.secret)
	_, _ = fmt.Fprintf(mac, "%d:%d:%d:%s", assetID, groupID, expiresAt, source)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (a *app) verifyAssetPlaybackSource(assetID, groupID uint64, expiresAt int64, source, signature string) bool {
	got, err := base64.RawURLEncoding.DecodeString(signature)
	if err != nil {
		return false
	}
	expected, err := base64.RawURLEncoding.DecodeString(a.signAssetPlaybackSource(assetID, groupID, expiresAt, source))
	return err == nil && hmac.Equal(expected, got)
}

func isVideoAsset(file *assetdomain.DownloadFile) bool {
	if file == nil {
		return false
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(file.MimeType)), "video/") {
		return true
	}
	switch strings.ToLower(filepath.Ext(file.OriginalName)) {
	case ".mp4", ".m4v", ".mov", ".webm":
		return true
	default:
		return false
	}
}

func isAudioAsset(file *assetdomain.DownloadFile) bool {
	if file == nil {
		return false
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(file.MimeType)), "audio/") {
		return true
	}
	switch strings.ToLower(filepath.Ext(file.OriginalName)) {
	case ".aac", ".flac", ".m4a", ".ma4", ".mp3", ".ogg", ".opus", ".wav", ".weba":
		return true
	default:
		return false
	}
}

func isPlaybackMediaAsset(file *assetdomain.DownloadFile) bool {
	return isVideoAsset(file) || isAudioAsset(file)
}

func playbackAssetFile(file *assetdomain.DownloadFile) *assetdomain.DownloadFile {
	if file == nil {
		return nil
	}
	if !isVideoAsset(file) {
		return file
	}
	playbackPath := file.AbsolutePath + assetPlaybackSuffix
	info, err := os.Stat(playbackPath)
	if err != nil || info.IsDir() || info.Size() == 0 {
		return file
	}
	optimized := *file
	optimized.AbsolutePath = playbackPath
	optimized.MimeType = "video/mp4"
	return &optimized
}

func (a *app) handleDownloadAssetRange(w http.ResponseWriter, r *http.Request) {
	u := mustUser(r)
	groupID := requireGroupID(w, u)
	if groupID == 0 {
		return
	}
	id, _ := strconv.ParseUint(r.PathValue("id"), 10, 64)
	file, err := a.assets.DownloadFile(r.Context(), groupID, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "asset_not_found")
		return
	}
	pages, err := normalizePageRange(r.URL.Query().Get("pages"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_pages")
		return
	}
	if strings.ToLower(filepath.Ext(file.OriginalName)) != ".pdf" {
		writeError(w, http.StatusBadRequest, "asset_not_pdf")
		return
	}
	if err := a.servePDFRange(w, r, groupID, id, file, pages); err != nil {
		slog.ErrorContext(r.Context(), "PDF range failed", "group_id", groupID, "asset_id", id, "pages", pages, "source_path", file.AbsolutePath, "error", err)
		writePDFRangeError(w, err)
	}
}

func writePDFRangeError(w http.ResponseWriter, err error) {
	detail := strings.TrimSpace(strings.SplitN(err.Error(), "\n", 2)[0])
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		detail = "PDF file access failed: " + pathErr.Err.Error()
	}
	w.Header().Set("X-AGP-Error-Code", "pdf_range_failed")
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "pdf_range_failed", "detail": detail})
}

func setAssetDownloadHeaders(w http.ResponseWriter, file *assetdomain.DownloadFile, info os.FileInfo) {
	mt := file.MimeType
	if mt == "" {
		mt = mime.TypeByExtension(filepath.Ext(file.OriginalName))
	}
	if mt == "" {
		mt = "application/octet-stream"
	}
	w.Header().Set("Content-Type", mt)
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Content-Disposition", assetContentDisposition(file.OriginalName))
	w.Header().Set("Cache-Control", "private, max-age=604800, immutable")
	w.Header().Set("ETag", fmt.Sprintf(`"agp-%x-%x"`, info.Size(), info.ModTime().UTC().Unix()))
	w.Header().Set("Last-Modified", info.ModTime().UTC().Format(http.TimeFormat))
}

func assetContentDisposition(originalName string) string {
	return mime.FormatMediaType("inline", map[string]string{
		"filename": filepath.Base(originalName),
	})
}

func normalizePageRange(input string) (string, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return "", errors.New("empty_pages")
	}
	parts := strings.SplitN(raw, "-", 2)
	start, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || start < 1 {
		return "", errors.New("invalid_start")
	}
	end := start
	if len(parts) == 2 {
		end, err = strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil || end < start {
			return "", errors.New("invalid_end")
		}
	}
	return fmt.Sprintf("%d-%d", start, end), nil
}

func (a *app) servePDFRange(
	w http.ResponseWriter,
	r *http.Request,
	groupID uint64,
	assetID uint64,
	file *assetdomain.DownloadFile,
	pages string,
) error {
	info, err := os.Stat(file.AbsolutePath)
	if err != nil {
		return fmt.Errorf("stat source PDF: %w", err)
	}
	key := pdfRangeCacheKey{
		groupID:       groupID,
		assetID:       assetID,
		pages:         pages,
		sourceSize:    info.Size(),
		sourceModUnix: info.ModTime().UnixNano(),
	}
	if a.pdfRangeCache != nil {
		if payload, ok := a.pdfRangeCache.Get(key); ok {
			w.Header().Set("X-AGP-PDF-Cache", "HIT")
			servePDFRangeBytes(w, r, file.OriginalName, pages, info.ModTime(), payload)
			return nil
		}
	}

	payload, err := trimPDFRange(r.Context(), file.AbsolutePath, pages)
	if err != nil {
		return fmt.Errorf("trim PDF: %w", err)
	}
	if a.pdfRangeCache != nil {
		a.pdfRangeCache.putOwned(key, payload)
	}
	w.Header().Set("X-AGP-PDF-Cache", "MISS")
	servePDFRangeBytes(w, r, file.OriginalName, pages, info.ModTime(), payload)
	return nil
}

func trimPDFRange(ctx context.Context, srcPath, pages string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// PDF parsing retains source objects as well as the generated output.
	// Bound foreground requests and prewarming with the same process-wide limit.
	select {
	case pdfRangeTrimSlots <- struct{}{}:
		defer func() { <-pdfRangeTrimSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp("", "agp-pdf-range-*.pdf")
	if err != nil {
		return nil, err
	}
	tmpName := tmp.Name()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return nil, err
	}
	defer os.Remove(tmpName)
	conf := pdfmodel.NewDefaultConfiguration()
	conf.ValidationMode = pdfmodel.ValidationRelaxed
	if err := pdfapi.TrimFile(srcPath, tmpName, []string{pages}, conf); err != nil {
		if !strings.Contains(err.Error(), "unsupported in version") {
			return nil, fmt.Errorf("pdfcpu: %w", err)
		}
		// Some PDFs declare an older version while using newer annotation fields.
		// Update only a temporary copy so pdfcpu can validate the actual content.
		src, openErr := os.Open(srcPath)
		if openErr != nil {
			return nil, openErr
		}
		defer src.Close()
		header := make([]byte, 8)
		if _, readErr := src.ReadAt(header, 0); readErr != nil || !strings.HasPrefix(string(header), "%PDF-1.") || header[7] >= '7' {
			return nil, err
		}
		patched, createErr := os.CreateTemp("", "agp-pdf-version-*.pdf")
		if createErr != nil {
			return nil, createErr
		}
		defer os.Remove(patched.Name())
		if _, copyErr := io.Copy(patched, src); copyErr != nil {
			patched.Close()
			return nil, copyErr
		}
		if _, writeErr := patched.WriteAt([]byte("1.7"), 5); writeErr != nil {
			patched.Close()
			return nil, writeErr
		}
		if closeErr := patched.Close(); closeErr != nil {
			return nil, closeErr
		}
		if err := pdfapi.TrimFile(patched.Name(), tmpName, []string{pages}, conf); err != nil {
			return nil, fmt.Errorf("pdfcpu after version correction: %w", err)
		}
	}
	payload, err := os.ReadFile(tmpName)
	if err != nil {
		return nil, err
	}
	return payload, nil
}

func servePDFRangeBytes(
	w http.ResponseWriter,
	r *http.Request,
	original string,
	pages string,
	modTime time.Time,
	payload []byte,
) {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", assetContentDisposition(original))
	w.Header().Set("Cache-Control", "private, max-age=86400, immutable")
	checksum := sha256.Sum256(payload)
	w.Header().Set("ETag", fmt.Sprintf(`"agp-pdf-%x-%s"`, checksum[:8], pages))
	http.ServeContent(w, r, original, modTime, bytes.NewReader(payload))
}

func (a *app) handleAdminUploadAsset(w http.ResponseWriter, r *http.Request) {
	u := mustUser(r)
	groupID := requireGroupID(w, u)
	if groupID == 0 {
		return
	}
	if err := r.ParseMultipartForm(assetUploadMemoryThreshold); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_upload_form")
		return
	}
	defer r.MultipartForm.RemoveAll()
	category := strings.TrimSpace(r.FormValue("category"))
	if category == "" {
		category = "uploaded"
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file_required")
		return
	}
	defer file.Close()
	item, err := a.assets.Upload(r.Context(), assetdomain.UploadRequest{
		GroupID:  groupID,
		ActorID:  u.ID,
		Category: category,
		FileName: header.Filename,
		Reader:   file,
	})
	if err != nil {
		if errors.Is(err, assetdomain.ErrInvalidFilename) {
			writeError(w, http.StatusBadRequest, "invalid_filename")
			return
		}
		if errors.Is(err, assetdomain.ErrInvalidAssetCategory) ||
			errors.Is(err, assetdomain.ErrAssetCategoryFileMismatch) {
			a.writeAssetError(w, err)
			return
		}
		if errors.Is(err, assetdomain.ErrStorageDirectory) {
			writeError(w, http.StatusInternalServerError, "asset_dir_failed")
			return
		}
		if errors.Is(err, assetdomain.ErrStorageWrite) {
			writeError(w, http.StatusInternalServerError, "asset_write_failed")
			return
		}
		writeError(w, http.StatusInternalServerError, "asset_save_failed")
		return
	}
	a.audit(groupID, u.ID, "upload_asset", "assets", item.ID, nil, map[string]any{"title": item.Title, "category": item.Category}, r)
	writeJSON(w, http.StatusCreated, map[string]any{"asset": item})
}

func (a *app) handleAdminResourceLibrary(w http.ResponseWriter, r *http.Request) {
	u := mustUser(r)
	groupID := requireGroupID(w, u)
	if groupID == 0 {
		return
	}
	sections, err := a.assets.ResourceLibrary(r.Context(), groupID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "resource_library_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sections": sections})
}

func (a *app) handleResourceLibrary(w http.ResponseWriter, r *http.Request) {
	u := mustUser(r)
	groupID := requireGroupID(w, u)
	if groupID == 0 {
		return
	}
	sections, err := a.assets.ResourceLibrary(r.Context(), groupID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "resource_library_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sections": sections})
}
