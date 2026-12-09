package handler

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/mediaprobe"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	directUploadIntentTTL          = 10 * time.Minute
	directUploadDefaultLeaseSecond = 600
	directUploadImageHeadProbeSize = 64 << 10
)

// serveOSSMedia 为存储在阿里云 OSS 上的临时素材提供访问：
//   - HEAD 请求直接在服务端 Stat 后返回 200（不发 307），兼容老客户端 redirect:'error' 预检；
//   - GET 请求按素材用途（参考素材/生成产物）和对应传输加速开关签发短期预签名 URL 并 307 跳转。
func (h *AgentHandler) serveOSSMedia(c *gin.Context, key, name, contentType string, size int64, purpose string) bool {
	if h.fileStorage == nil {
		c.Status(http.StatusServiceUnavailable)
		return false
	}
	if c.Request.Method == http.MethodHead {
		ossStore, _, err := h.fileStorage.AliyunOSSStore(c.Request.Context())
		if err != nil {
			c.Status(http.StatusServiceUnavailable)
			return false
		}
		actual, err := ossStore.Stat(c.Request.Context(), key, false)
		if err != nil || actual != size {
			c.Status(http.StatusNotFound)
			return false
		}
		c.Header("Content-Type", contentType)
		c.Header("Content-Disposition", fmt.Sprintf("inline; filename=%q", name))
		c.Header("Accept-Ranges", "bytes")
		c.Header("Content-Length", strconv.FormatInt(size, 10))
		c.Status(http.StatusOK)
		return true
	}
	direct, err := h.fileStorage.PresignOSSObjectURL(c.Request.Context(), key, purpose, contentType)
	if err != nil || direct == "" {
		c.Status(http.StatusServiceUnavailable)
		return false
	}
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusTemporaryRedirect, direct)
	return true
}

type uploadIntentRequest struct {
	SHA256       string `json:"sha256"`
	Size         int64  `json:"size"`
	ContentType  string `json:"content_type"`
	Filename     string `json:"filename"`
	LeaseSeconds int    `json:"lease_seconds"`
}

// CreateTemporaryAssetUploadIntent 协商一次参考素材上传：
//  1. 优先在同凭据与同分组下按 sha256+size+mime 秒传命中并原子续租（适用于 local/s3/oss）；
//  2. 未命中且当前参考素材后端为阿里云 OSS 时，执行配额与容量检查并签发直传 PUT 预签名 URL；
//  3. 未命中且当前后端非 OSS 时返回 direct_upload=false，由客户端回退至 POST /v1/files。
func (h *AgentHandler) CreateTemporaryAssetUploadIntent(c *gin.Context) {
	key, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || key == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": gin.H{"code": "invalid_api_key", "message": "Invalid API key"}})
		return
	}
	var req uploadIntentRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "invalid_upload_intent", "message": "Invalid upload intent request"}})
		return
	}
	req.SHA256 = strings.ToLower(strings.TrimSpace(req.SHA256))
	req.ContentType = canonicalUploadMIME(req.ContentType)
	req.Filename = filepath.Base(strings.TrimSpace(req.Filename))
	digestBytes, hexErr := hex.DecodeString(req.SHA256)
	policy, validPolicy := mediaPolicies[req.ContentType]
	if hexErr != nil || len(digestBytes) != 32 || !validPolicy || req.Size <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "unsupported_media", "message": "Unsupported reference media type or invalid digest"}})
		return
	}
	if req.Size > policy.limit {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": gin.H{"code": "media_too_large", "message": "Reference material exceeds size limit", "limit_bytes": policy.limit}})
		return
	}
	if req.Filename == "" || req.Filename == "." || req.Filename == "/" {
		req.Filename = "reference" + canonicalMediaExtension(req.ContentType)
	}
	if !policy.extensions[strings.ToLower(filepath.Ext(req.Filename))] {
		req.Filename = "reference" + canonicalMediaExtension(req.ContentType)
	}
	if req.LeaseSeconds == 0 {
		req.LeaseSeconds = directUploadDefaultLeaseSecond
	}
	if req.LeaseSeconds < 60 || req.LeaseSeconds > 3600 {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "invalid_lease", "message": "lease_seconds must be between 60 and 3600"}})
		return
	}

	publicBaseURL, err := h.resolvePublicBaseURL(c)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "temporary_asset_public_url_invalid", "message": err.Error()}})
		return
	}

	// 步骤 1：先尝试秒传复用（与 /assets/resolve 一致的凭据与分组隔离、物理存在确认与原子续租）。
	if reused, err := h.tryReuseTemporaryAsset(c, key, req, publicBaseURL); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "storage_unavailable", "message": "Failed to check existing reference asset"}})
		return
	} else if reused != nil {
		c.JSON(http.StatusOK, gin.H{
			"hit":           true,
			"direct_upload": false,
			"asset":         reused,
		})
		return
	}

	// 步骤 2：检查当前存储运行时；非 OSS 后端通知客户端回退传统上传接口。
	runtime, err := h.temporaryAssetStorageRuntime(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "file_storage_unavailable", "message": "File storage is unavailable"}})
		return
	}
	if runtime.Config.Backend != "oss" {
		c.JSON(http.StatusOK, gin.H{
			"hit":           false,
			"direct_upload": false,
			"backend":       runtime.Config.Backend,
		})
		return
	}
	if runtime.OSSStore == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "file_storage_unavailable", "message": "Aliyun OSS storage is unavailable"}})
		return
	}

	// 步骤 3：前置校验 24 小时滚动配额与总容量水位。
	maxCount, maxBytes := runtime.Config.DailyMaxCount, runtime.Config.DailyMaxBytes
	var currentCount, currentBytes int64
	err = h.db.QueryRowContext(c, `SELECT COUNT(*),COALESCE(SUM(size_bytes),0) FROM temporary_assets WHERE api_key_id=$1 AND user_id=$2 AND purpose=$3 AND created_at>NOW()-INTERVAL '24 hours' AND deleted_at IS NULL`, key.ID, key.UserID, service.TemporaryAssetPurposeReference).Scan(&currentCount, &currentBytes)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "database_error", "message": "Failed to check upload quota"}})
		return
	}
	if currentCount >= maxCount || currentBytes+req.Size > maxBytes {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": gin.H{
			"code":             "temporary_asset_quota_exceeded",
			"message":          "Temporary asset 24h quota exceeded",
			"max_count_24h":    maxCount,
			"max_bytes_24h":    maxBytes,
			"retry_after_hint": "when prior uploads leave the rolling 24-hour window",
		}})
		return
	}
	if h.fileStorage != nil {
		if _, capErr := h.fileStorage.EnforceTemporaryAssetCapacity(c.Request.Context(), service.TemporaryAssetPurposeReference, req.Size); capErr != nil {
			if errors.Is(capErr, service.ErrTemporaryAssetCapacityExhausted) {
				c.JSON(http.StatusInsufficientStorage, gin.H{"error": gin.H{"code": "temporary_asset_capacity_exceeded", "message": "Temporary asset capacity is exhausted"}})
				return
			}
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "file_storage_unavailable", "message": "File storage is unavailable"}})
			return
		}
	}

	intentID := uuid.New()
	assetID := uuid.New()
	storageKey := runtime.Config.OSS.Prefix + assetID.String() + "/object"
	presigned, err := runtime.OSSStore.PresignPut(c.Request.Context(), storageKey, service.AliyunOSSPutPresignOptions{
		Accelerate:      runtime.Config.OSS.UploadAccelerate,
		Expiry:          directUploadIntentTTL,
		ContentType:     req.ContentType,
		ContentLength:   req.Size,
		ForbidOverwrite: true,
	})
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "oss_presign_failed", "message": "Failed to create direct upload URL"}})
		return
	}

	intentExpires := time.Now().UTC().Add(directUploadIntentTTL)
	_, err = h.db.ExecContext(c, `
		INSERT INTO temporary_asset_upload_intents(
			id,asset_id,user_id,api_key_id,group_id,storage_backend,storage_key,
			original_filename,media_type,mime_type,size_bytes,sha256,status,expires_at
		) VALUES($1,$2,$3,$4,$5,'oss',$6,$7,$8,$9,$10,$11,'pending',$12)
	`, intentID, assetID, key.UserID, key.ID, key.GroupID, storageKey, req.Filename, policy.kind, req.ContentType, req.Size, req.SHA256, intentExpires)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "database_error", "message": "Failed to record upload intent"}})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"hit":           false,
		"direct_upload": true,
		"backend":       "oss",
		"accelerated":   runtime.Config.OSS.UploadAccelerate,
		"upload_id":     intentID,
		"expires_at":    intentExpires,
		"upload":        presigned,
	})
}

// CommitTemporaryAssetUpload 在客户端直传 OSS 完成后执行服务端校验与可信媒体探测，
// 通过后写入 temporary_assets 并返回稳定的平台参考素材回执。
func (h *AgentHandler) CommitTemporaryAssetUpload(c *gin.Context) {
	key, ok := middleware.GetAPIKeyFromContext(c)
	if !ok || key == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": gin.H{"code": "invalid_api_key", "message": "Invalid API key"}})
		return
	}
	var req struct {
		UploadID string `json:"upload_id"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "invalid_commit_request", "message": "upload_id is required"}})
		return
	}
	uploadID, err := uuid.Parse(strings.TrimSpace(req.UploadID))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "invalid_upload_id", "message": "upload_id must be a valid UUID"}})
		return
	}

	publicBaseURL, err := h.resolvePublicBaseURL(c)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "temporary_asset_public_url_invalid", "message": err.Error()}})
		return
	}

	var intent struct {
		assetID    uuid.UUID
		backend    string
		storageKey string
		filename   string
		mediaType  string
		mimeType   string
		sizeBytes  int64
		sha256     string
		status     string
		expiresAt  time.Time
	}
	err = h.db.QueryRowContext(c, `
		SELECT asset_id,storage_backend,storage_key,original_filename,media_type,mime_type,size_bytes,sha256,status,expires_at
		FROM temporary_asset_upload_intents
		WHERE id=$1 AND api_key_id=$2 AND user_id=$3 AND group_id IS NOT DISTINCT FROM $4
	`, uploadID, key.ID, key.UserID, key.GroupID).Scan(
		&intent.assetID, &intent.backend, &intent.storageKey, &intent.filename,
		&intent.mediaType, &intent.mimeType, &intent.sizeBytes, &intent.sha256,
		&intent.status, &intent.expiresAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": gin.H{"code": "upload_intent_not_found", "message": "Upload intent not found"}})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "database_error", "message": "Failed to load upload intent"}})
		return
	}

	// 已提交的意图幂等返回资产回执，防止网络重试重复失败。
	if intent.status == "committed" {
		if existing, loadErr := h.loadTemporaryAssetResult(c, intent.assetID, publicBaseURL); loadErr == nil {
			c.JSON(http.StatusOK, existing)
			return
		}
	}
	if intent.status != "pending" || time.Now().UTC().After(intent.expiresAt) {
		c.JSON(http.StatusGone, gin.H{"error": gin.H{"code": "upload_intent_expired", "message": "Upload intent has expired; request a new upload URL"}})
		return
	}

	runtime, err := h.temporaryAssetStorageRuntime(c.Request.Context())
	if err != nil || runtime.OSSStore == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"code": "file_storage_unavailable", "message": "Aliyun OSS storage is unavailable"}})
		return
	}

	actualSize, err := runtime.OSSStore.Stat(c.Request.Context(), intent.storageKey, false)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "uploaded_object_missing", "message": "Uploaded file was not found in OSS"}})
		return
	}
	if actualSize != intent.sizeBytes {
		_ = runtime.OSSStore.Delete(context.Background(), intent.storageKey, false)
		_, _ = h.db.ExecContext(context.Background(), `UPDATE temporary_asset_upload_intents SET status='expired' WHERE id=$1 AND status='pending'`, uploadID)
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "uploaded_size_mismatch", "message": "Uploaded file size does not match declared size"}})
		return
	}

	policy, ok := mediaPolicies[intent.mimeType]
	if !ok {
		_ = runtime.OSSStore.Delete(context.Background(), intent.storageKey, false)
		c.JSON(http.StatusBadRequest, gin.H{"error": gin.H{"code": "unsupported_media", "message": "Unsupported media type"}})
		return
	}

	metadata, probeErr := h.probeOSSUploadedAsset(c.Request.Context(), runtime.OSSStore, intent.storageKey, policy, intent.mimeType, intent.sizeBytes)
	if probeErr != nil {
		_ = runtime.OSSStore.Delete(context.Background(), intent.storageKey, false)
		_, _ = h.db.ExecContext(context.Background(), `UPDATE temporary_asset_upload_intents SET status='expired' WHERE id=$1 AND status='pending'`, uploadID)
		status := http.StatusUnprocessableEntity
		code := "media_probe_failed"
		if errors.Is(probeErr, mediaprobe.ErrUnavailable) {
			status = http.StatusServiceUnavailable
			code = "media_probe_unavailable"
		}
		c.JSON(status, gin.H{"error": gin.H{"code": code, "message": probeErr.Error()}})
		return
	}
	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "media_probe_failed", "message": "Failed to serialize media metadata"}})
		return
	}

	token, err := randomToken(32)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "storage_error", "message": "Failed to generate asset token"}})
		return
	}
	now := time.Now().UTC()
	expires := now.Add(time.Duration(runtime.Config.RetentionHours) * time.Hour)
	leaseUntil := now.Add(10 * time.Minute)

	tx, err := h.db.BeginTx(c, &sql.TxOptions{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "database_error", "message": "Failed to begin commit transaction"}})
		return
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(c, `UPDATE temporary_asset_upload_intents SET status='committed', committed_at=NOW() WHERE id=$1 AND status='pending'`, uploadID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "database_error", "message": "Failed to update upload intent"}})
		return
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		_ = tx.Rollback()
		if existing, loadErr := h.loadTemporaryAssetResult(c, intent.assetID, publicBaseURL); loadErr == nil {
			c.JSON(http.StatusOK, existing)
			return
		}
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{"code": "upload_intent_conflict", "message": "Upload intent was already processed"}})
		return
	}

	_, err = tx.ExecContext(c, `
		INSERT INTO temporary_assets(
			id,user_id,api_key_id,group_id,public_token_hash,storage_backend,storage_key,
			original_filename,media_type,mime_type,size_bytes,sha256,metadata,expires_at,lease_until,purpose
		) VALUES($1,$2,$3,$4,$5,'oss',$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
	`, intent.assetID, key.UserID, key.ID, key.GroupID, hashToken(token), intent.storageKey,
		intent.filename, intent.mediaType, intent.mimeType, intent.sizeBytes, intent.sha256,
		metadataJSON, expires, leaseUntil, service.TemporaryAssetPurposeReference)
	if err != nil {
		_ = runtime.OSSStore.Delete(context.Background(), intent.storageKey, false)
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "database_error", "message": "Failed to persist uploaded asset"}})
		return
	}
	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "database_error", "message": "Failed to commit uploaded asset"}})
		return
	}

	c.JSON(http.StatusCreated, &temporaryAssetUploadResult{
		ID:          intent.assetID,
		URL:         temporaryAssetPublicURL(publicBaseURL, intent.assetID, intent.mimeType),
		ContentType: intent.mimeType,
		Size:        intent.sizeBytes,
		SHA256:      intent.sha256,
		Metadata:    metadata,
		CreatedAt:   now,
		ExpiresAt:   expires,
		LeaseUntil:  leaseUntil,
	})
}

func (h *AgentHandler) resolvePublicBaseURL(c *gin.Context) (string, error) {
	requestOrigin, err := requestPublicOrigin(c)
	if err != nil {
		return "", err
	}
	if h.fileStorage != nil {
		return h.fileStorage.EffectivePublicBaseURL(c.Request.Context(), requestOrigin)
	}
	return requestOrigin, nil
}

func (h *AgentHandler) tryReuseTemporaryAsset(c *gin.Context, key *service.APIKey, req uploadIntentRequest, publicBaseURL string) (*temporaryAssetUploadResult, error) {
	tx, err := h.db.BeginTx(c, &sql.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var (
		id          uuid.UUID
		backend     string
		storageKey  string
		createdAt   time.Time
		expiresAt   time.Time
		rawMetadata []byte
	)
	err = tx.QueryRowContext(c, `
		SELECT id,storage_backend,storage_key,created_at,expires_at,metadata
		FROM temporary_assets
		WHERE api_key_id=$1 AND user_id=$2 AND group_id IS NOT DISTINCT FROM $3
		  AND sha256=$4 AND size_bytes=$5 AND mime_type=$6
		  AND deleted_at IS NULL AND GREATEST(expires_at,lease_until)>NOW()
		ORDER BY created_at DESC,id LIMIT 1 FOR UPDATE
	`, key.ID, key.UserID, key.GroupID, req.SHA256, req.Size, req.ContentType).Scan(&id, &backend, &storageKey, &createdAt, &expiresAt, &rawMetadata)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	exists := false
	switch backend {
	case "local":
		info, statErr := os.Stat(storageKey)
		exists = statErr == nil && info.Mode().IsRegular() && info.Size() == req.Size
	case "oss":
		if h.fileStorage != nil {
			if ossStore, _, storeErr := h.fileStorage.AliyunOSSStore(c.Request.Context()); storeErr == nil {
				size, statErr := ossStore.Stat(c.Request.Context(), storageKey, false)
				exists = statErr == nil && size == req.Size
			}
		}
	case "s3":
		if store, storeErr := h.fileStorageObjectStore(c.Request.Context()); storeErr == nil && store != nil {
			if media, ok := store.(service.MediaObjectStore); ok {
				size, statErr := media.Stat(c.Request.Context(), storageKey)
				exists = statErr == nil && size == req.Size
			}
		}
	}
	if !exists {
		return nil, nil
	}

	var lease time.Time
	err = tx.QueryRowContext(c, `
		UPDATE temporary_assets
		SET lease_until=GREATEST(COALESCE(lease_until,NOW()),NOW()+make_interval(secs => $2)),
		    last_accessed_at=NOW()
		WHERE id=$1
		RETURNING lease_until
	`, id, req.LeaseSeconds).Scan(&lease)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	var metadata trustedMediaMetadata
	_ = json.Unmarshal(rawMetadata, &metadata)
	return &temporaryAssetUploadResult{
		ID:          id,
		URL:         temporaryAssetPublicURL(publicBaseURL, id, req.ContentType),
		ContentType: req.ContentType,
		Size:        req.Size,
		SHA256:      req.SHA256,
		Metadata:    metadata,
		CreatedAt:   createdAt.UTC(),
		ExpiresAt:   expiresAt.UTC(),
		LeaseUntil:  lease.UTC(),
	}, nil
}

func (h *AgentHandler) loadTemporaryAssetResult(c *gin.Context, assetID uuid.UUID, publicBaseURL string) (*temporaryAssetUploadResult, error) {
	var (
		mimeType    string
		sizeBytes   int64
		sha         string
		rawMetadata []byte
		createdAt   time.Time
		expiresAt   time.Time
		leaseUntil  sql.NullTime
	)
	err := h.db.QueryRowContext(c, `
		SELECT mime_type,size_bytes,sha256,metadata,created_at,expires_at,lease_until
		FROM temporary_assets
		WHERE id=$1 AND deleted_at IS NULL
	`, assetID).Scan(&mimeType, &sizeBytes, &sha, &rawMetadata, &createdAt, &expiresAt, &leaseUntil)
	if err != nil {
		return nil, err
	}
	var metadata trustedMediaMetadata
	_ = json.Unmarshal(rawMetadata, &metadata)
	lease := expiresAt
	if leaseUntil.Valid {
		lease = leaseUntil.Time
	}
	return &temporaryAssetUploadResult{
		ID:          assetID,
		URL:         temporaryAssetPublicURL(publicBaseURL, assetID, mimeType),
		ContentType: mimeType,
		Size:        sizeBytes,
		SHA256:      sha,
		Metadata:    metadata,
		CreatedAt:   createdAt.UTC(),
		ExpiresAt:   expiresAt.UTC(),
		LeaseUntil:  lease.UTC(),
	}, nil
}

// probeOSSUploadedAsset 对用户直传至 OSS 的素材执行服务端可信探测：
//   - 图片先只拉前 64KiB 校验真实魔数与分辨率，零全量回源；
//   - 音视频先拉前 512B 校验魔数，再优先用短时效预签名 URL 通过 ffprobe 远程 Range 探测；
//   - 如遇特殊容器头无法远程探测，则安全兜底拉取到本地临时文件探测后立即删除。
func (h *AgentHandler) probeOSSUploadedAsset(
	ctx context.Context,
	ossStore service.AliyunOSSStore,
	storageKey string,
	policy mediaPolicy,
	declaredMIME string,
	sizeBytes int64,
) (trustedMediaMetadata, error) {
	headLen := int64(512)
	if policy.kind == "image" {
		headLen = directUploadImageHeadProbeSize
	}
	if sizeBytes < headLen {
		headLen = sizeBytes
	}
	rc, err := ossStore.DownloadRange(ctx, storageKey, 0, headLen-1, false)
	if err != nil {
		return trustedMediaMetadata{}, errors.New("unable to read uploaded object header from OSS")
	}
	headBytes, readErr := io.ReadAll(io.LimitReader(rc, headLen))
	_ = rc.Close()
	if readErr != nil || len(headBytes) == 0 {
		return trustedMediaMetadata{}, errors.New("unable to read uploaded object header from OSS")
	}
	sniffLen := len(headBytes)
	if sniffLen > 512 {
		sniffLen = 512
	}
	detected := detectMediaMIME(headBytes[:sniffLen])
	if detected != declaredMIME {
		return trustedMediaMetadata{}, fmt.Errorf("uploaded file content type %q does not match declared %q", detected, declaredMIME)
	}
	if policy.kind == "image" {
		if cfg, _, decodeErr := image.DecodeConfig(bytes.NewReader(headBytes)); decodeErr == nil && cfg.Width > 0 && cfg.Height > 0 {
			return trustedMediaMetadata{Width: cfg.Width, Height: cfg.Height, Probe: "go-image"}, nil
		}
	}

	if policy.kind == "video" || policy.kind == "audio" {
		if signedURL, signErr := ossStore.PresignGet(ctx, storageKey, service.AliyunOSSPresignOptions{
			Accelerate: false,
			Expiry:     2 * time.Minute,
		}); signErr == nil && signedURL != "" {
			if meta, probeErr := probeTrustedMediaRemoteURL(ctx, signedURL, policy, declaredMIME); probeErr == nil {
				return meta, nil
			}
		}
	}

	// Fallback: download to a temporary file, run full trusted local probe, and remove immediately.
	tmpFile, err := os.CreateTemp("", "yingzo-oss-probe-*")
	if err != nil {
		return trustedMediaMetadata{}, errors.New("temporary probe storage is unavailable")
	}
	tmpPath := tmpFile.Name()
	defer func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}()
	body, err := ossStore.Download(ctx, storageKey, false)
	if err != nil {
		return trustedMediaMetadata{}, errors.New("unable to download uploaded object from OSS for probing")
	}
	_, copyErr := io.Copy(tmpFile, io.LimitReader(body, sizeBytes+1))
	_ = body.Close()
	if copyErr != nil {
		return trustedMediaMetadata{}, errors.New("unable to spool uploaded object for probing")
	}
	if err := tmpFile.Close(); err != nil {
		return trustedMediaMetadata{}, errors.New("unable to finalize probe file")
	}
	return probeTrustedMedia(ctx, tmpPath, policy, declaredMIME)
}

func probeTrustedMediaRemoteURL(ctx context.Context, signedURL string, policy mediaPolicy, contentType string) (trustedMediaMetadata, error) {
	probeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	probePath, err := mediaprobe.Ensure(probeCtx)
	if err != nil {
		return trustedMediaMetadata{}, err
	}
	command := exec.CommandContext(probeCtx, probePath,
		"-v", "error",
		"-protocol_whitelist", "file,http,https,tcp,tls,pipe",
		"-show_entries", "format=duration,format_name:stream=codec_type,codec_name,width,height,r_frame_rate,duration",
		"-of", "json",
		signedURL,
	)
	output, err := command.Output()
	if err != nil {
		return trustedMediaMetadata{}, err
	}
	return parseFFProbeMetadata(output, policy, contentType)
}

func parseFFProbeMetadata(output []byte, policy mediaPolicy, contentType string) (trustedMediaMetadata, error) {
	var probe struct {
		Streams []struct {
			CodecType string `json:"codec_type"`
			CodecName string `json:"codec_name"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
			FrameRate string `json:"r_frame_rate"`
			Duration  string `json:"duration"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
			Name     string `json:"format_name"`
		} `json:"format"`
	}
	if err := json.Unmarshal(output, &probe); err != nil {
		return trustedMediaMetadata{}, errors.New("trusted probe returned invalid metadata")
	}
	metadata := trustedMediaMetadata{Probe: "ffprobe"}
	metadata.DurationSeconds, _ = strconv.ParseFloat(probe.Format.Duration, 64)
	for _, stream := range probe.Streams {
		switch stream.CodecType {
		case "video":
			metadata.Width = stream.Width
			metadata.Height = stream.Height
			metadata.VideoCodec = normalizeProbeCodec(stream.CodecName)
			metadata.FPS = parseFrameRate(stream.FrameRate)
			if metadata.DurationSeconds <= 0 {
				metadata.DurationSeconds, _ = strconv.ParseFloat(stream.Duration, 64)
			}
		case "audio":
			metadata.AudioCodec = normalizeProbeCodec(stream.CodecName)
			metadata.Encoding = metadata.AudioCodec
			if metadata.DurationSeconds <= 0 {
				metadata.DurationSeconds, _ = strconv.ParseFloat(stream.Duration, 64)
			}
		}
	}
	switch contentType {
	case "video/mp4":
		metadata.Container = "mp4"
	case "video/quicktime":
		metadata.Container = "mov"
	default:
		metadata.Container = strings.Split(probe.Format.Name, ",")[0]
	}
	switch policy.kind {
	case "image":
		if metadata.Width <= 0 || metadata.Height <= 0 {
			return trustedMediaMetadata{}, errors.New("trusted image dimensions are unavailable")
		}
	case "video":
		if metadata.Width <= 0 || metadata.Height <= 0 || metadata.DurationSeconds <= 0 || metadata.FPS <= 0 || metadata.VideoCodec == "" {
			return trustedMediaMetadata{}, errors.New("trusted video dimensions, duration, FPS, or codec are unavailable")
		}
	case "audio":
		if metadata.DurationSeconds <= 0 || metadata.AudioCodec == "" {
			return trustedMediaMetadata{}, errors.New("trusted audio duration or codec are unavailable")
		}
	}
	return metadata, nil
}

// cleanupExpiredUploadIntents 清理过期未提交的直传意图，并顺带删除 OSS 上未提交的孤儿对象。
func (h *AgentHandler) cleanupExpiredUploadIntents(ctx context.Context, ossStore service.AliyunOSSStore) {
	rows, err := h.db.QueryContext(ctx, `
		SELECT id,storage_key
		FROM temporary_asset_upload_intents
		WHERE status='pending' AND expires_at<=NOW()
		ORDER BY expires_at ASC
		LIMIT 200
	`)
	if err != nil {
		return
	}
	type staleIntent struct {
		id  uuid.UUID
		key string
	}
	var stale []staleIntent
	for rows.Next() {
		var item staleIntent
		if scanErr := rows.Scan(&item.id, &item.key); scanErr == nil {
			stale = append(stale, item)
		}
	}
	_ = rows.Close()
	for _, item := range stale {
		if ossStore != nil && item.key != "" {
			_ = ossStore.Delete(ctx, item.key, false)
		}
		_, _ = h.db.ExecContext(ctx, `UPDATE temporary_asset_upload_intents SET status='expired' WHERE id=$1 AND status='pending'`, item.id)
	}
	_, _ = h.db.ExecContext(ctx, `DELETE FROM temporary_asset_upload_intents WHERE status IN ('committed','expired') AND created_at<NOW()-INTERVAL '7 days'`)
}
