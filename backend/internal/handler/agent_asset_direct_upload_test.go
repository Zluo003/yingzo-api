package handler

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type stubHandlerOSSStore struct {
	objects         map[string][]byte
	presignPutAcc   []bool
	presignGetAcc   []bool
	deletedKeys     []string
}

func newStubHandlerOSSStore() *stubHandlerOSSStore {
	return &stubHandlerOSSStore{objects: map[string][]byte{}}
}

func (s *stubHandlerOSSStore) Upload(_ context.Context, key string, body io.Reader, _ string, _ bool) (int64, error) {
	b, err := io.ReadAll(body)
	if err != nil {
		return 0, err
	}
	s.objects[key] = b
	return int64(len(b)), nil
}
func (s *stubHandlerOSSStore) UploadFile(_ context.Context, key string, filePath string, _ string, _ bool) (int64, error) {
	b, err := os.ReadFile(filePath)
	if err != nil {
		return 0, err
	}
	s.objects[key] = b
	return int64(len(b)), nil
}
func (s *stubHandlerOSSStore) UploadSized(_ context.Context, key string, body io.ReadSeeker, _ string, _ int64, _ bool) (int64, error) {
	b, err := io.ReadAll(body)
	if err != nil {
		return 0, err
	}
	s.objects[key] = b
	return int64(len(b)), nil
}
func (s *stubHandlerOSSStore) Stat(_ context.Context, key string, _ bool) (int64, error) {
	b, ok := s.objects[key]
	if !ok {
		return 0, os.ErrNotExist
	}
	return int64(len(b)), nil
}
func (s *stubHandlerOSSStore) Download(_ context.Context, key string, _ bool) (io.ReadCloser, error) {
	b, ok := s.objects[key]
	if !ok {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}
func (s *stubHandlerOSSStore) DownloadRange(_ context.Context, key string, start, end int64, _ bool) (io.ReadCloser, error) {
	b, ok := s.objects[key]
	if !ok {
		return nil, os.ErrNotExist
	}
	if start < 0 {
		start = 0
	}
	if end >= int64(len(b)) {
		end = int64(len(b)) - 1
	}
	return io.NopCloser(bytes.NewReader(b[start : end+1])), nil
}
func (s *stubHandlerOSSStore) Delete(_ context.Context, key string, _ bool) error {
	delete(s.objects, key)
	s.deletedKeys = append(s.deletedKeys, key)
	return nil
}
func (s *stubHandlerOSSStore) PresignGet(_ context.Context, key string, opts service.AliyunOSSPresignOptions) (string, error) {
	s.presignGetAcc = append(s.presignGetAcc, opts.Accelerate)
	host := "bucket.oss-cn-hongkong.aliyuncs.com"
	if opts.Accelerate {
		host = "bucket.oss-accelerate.aliyuncs.com"
	}
	return "https://" + host + "/" + strings.TrimLeft(key, "/") + "?sig=get", nil
}
func (s *stubHandlerOSSStore) PresignPut(_ context.Context, key string, opts service.AliyunOSSPutPresignOptions) (*service.AliyunOSSPresignedRequest, error) {
	s.presignPutAcc = append(s.presignPutAcc, opts.Accelerate)
	host := "bucket.oss-cn-hongkong.aliyuncs.com"
	if opts.Accelerate {
		host = "bucket.oss-accelerate.aliyuncs.com"
	}
	return &service.AliyunOSSPresignedRequest{
		Method: http.MethodPut,
		URL:    "https://" + host + "/" + strings.TrimLeft(key, "/") + "?sig=put",
		Headers: map[string]string{
			"Content-Type":           opts.ContentType,
			"x-oss-forbid-overwrite": "true",
		},
		ExpiresAt: time.Now().UTC().Add(10 * time.Minute),
	}, nil
}
func (s *stubHandlerOSSStore) TestConnectivity(_ context.Context, _ bool) (*service.AliyunOSSTestResult, error) {
	return &service.AliyunOSSTestResult{OK: true, Message: "ok", Standard: service.AliyunOSSTestCheck{OK: true}}, nil
}

type handlerOSSSettingRepo struct{ values map[string]string }

func (r *handlerOSSSettingRepo) Get(_ context.Context, key string) (*service.Setting, error) {
	return &service.Setting{Key: key, Value: r.values[key]}, nil
}
func (r *handlerOSSSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	return r.values[key], nil
}
func (r *handlerOSSSettingRepo) Set(_ context.Context, key, value string) error {
	r.values[key] = value
	return nil
}
func (r *handlerOSSSettingRepo) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := map[string]string{}
	for _, k := range keys {
		out[k] = r.values[k]
	}
	return out, nil
}
func (r *handlerOSSSettingRepo) SetMultiple(_ context.Context, m map[string]string) error {
	for k, v := range m {
		r.values[k] = v
	}
	return nil
}
func (r *handlerOSSSettingRepo) GetAll(_ context.Context) (map[string]string, error) {
	out := map[string]string{}
	for k, v := range r.values {
		out[k] = v
	}
	return out, nil
}
func (r *handlerOSSSettingRepo) Delete(_ context.Context, key string) error {
	delete(r.values, key)
	return nil
}

type handlerOSSEncryptor struct{}

func (handlerOSSEncryptor) Encrypt(v string) (string, error) { return v, nil }
func (handlerOSSEncryptor) Decrypt(v string) (string, error) { return v, nil }

func setupOSSAgentHandler(t *testing.T, uploadAcc, upstreamAcc, deliveryAcc bool) (*AgentHandler, sqlmock.Sqlmock, *stubHandlerOSSStore) {
	t.Helper()
	h, mock := newAgentHandlerMock(t)
	ossStore := newStubHandlerOSSStore()
	repo := &handlerOSSSettingRepo{values: map[string]string{}}
	ossSvc := service.NewAliyunOSSService(repo, handlerOSSEncryptor{}, func(_ context.Context, _ *service.AliyunOSSConfig) (service.AliyunOSSStore, error) {
		return ossStore, nil
	})
	_, err := ossSvc.UpdateSettings(context.Background(), service.AliyunOSSConfig{
		Region:          "cn-hongkong",
		Bucket:          "bucket",
		AccessKeyID:     "ak",
		AccessKeySecret: "sk",
	})
	require.NoError(t, err)

	cfg := &config.Config{}
	cfg.Pricing.DataDir = t.TempDir()
	fsSvc := service.NewFileStorageService(nil, repo, handlerOSSEncryptor{}, nil, cfg)
	fsSvc.SetAliyunOSSService(ossSvc)
	_, err = fsSvc.UpdateSettings(context.Background(), service.FileStorageConfig{
		Backend:              "oss",
		RetentionHours:       24,
		DailyMaxCount:        100,
		DailyMaxBytes:        1 << 30,
		ResultRetentionHours: 24,
		OSS: service.FileStorageOSSConfig{
			Prefix:             "references/",
			UploadAccelerate:   uploadAcc,
			UpstreamAccelerate: upstreamAcc,
		},
		Generated: &service.GeneratedStorageConfig{
			Backend:            "oss",
			PresignExpiryHours: 24,
			OSS: service.GeneratedOSSConfig{
				Prefix:             "generated/",
				IngestAccelerate:   false,
				DeliveryAccelerate: deliveryAcc,
			},
		},
	})
	require.NoError(t, err)
	h.fileStorage = fsSvc
	return h, mock, ossStore
}

func authedDirectUploadRouter(h *AgentHandler) *gin.Engine {
	r := gin.New()
	gid := int64(3)
	r.Use(func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyAPIKey), &service.APIKey{ID: 2, UserID: 1, GroupID: &gid})
		c.Next()
	})
	r.POST("/api/v1/agent/assets/upload-intent", h.CreateTemporaryAssetUploadIntent)
	r.POST("/api/v1/agent/assets/commit", h.CommitTemporaryAssetUpload)
	r.HEAD("/media/:id/:filename", h.ServeCleanTemporaryAsset)
	r.GET("/media/:id/:filename", h.ServeCleanTemporaryAsset)
	return r
}

func TestDirectUploadIntentAndCommitOSS(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, mock, ossStore := setupOSSAgentHandler(t, true, true, false)
	png := onePixelPNG(t)
	sum := sha256.Sum256(png)
	digest := hex.EncodeToString(sum[:])

	// 1. upload-intent: 未命中现有素材 -> 返回 OSS 加速直传预签名 URL
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id,storage_backend,storage_key,created_at,expires_at,metadata").
		WithArgs(int64(2), int64(1), int64(3), digest, int64(len(png)), "image/png").
		WillReturnRows(sqlmock.NewRows([]string{"id", "storage_backend", "storage_key", "created_at", "expires_at", "metadata"}))
	mock.ExpectRollback()
	mock.ExpectQuery("SELECT COUNT\\(\\*\\),COALESCE\\(SUM\\(size_bytes\\),0\\)").
		WithArgs(int64(2), int64(1), service.TemporaryAssetPurposeReference).
		WillReturnRows(sqlmock.NewRows([]string{"count", "bytes"}).AddRow(int64(0), int64(0)))
	mock.ExpectExec("INSERT INTO temporary_asset_upload_intents").
		WillReturnResult(sqlmock.NewResult(0, 1))

	router := authedDirectUploadRouter(h)
	body, _ := json.Marshal(map[string]any{
		"sha256":       digest,
		"size":         len(png),
		"content_type": "image/png",
		"filename":     "ref.png",
	})
	req := httptest.NewRequest(http.MethodPost, "https://yingzo.art/api/v1/agent/assets/upload-intent", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)

	var intentResp struct {
		Hit          bool   `json:"hit"`
		DirectUpload bool   `json:"direct_upload"`
		Accelerated  bool   `json:"accelerated"`
		UploadID     string `json:"upload_id"`
		Upload       struct {
			Method string `json:"method"`
			URL    string `json:"url"`
		} `json:"upload"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &intentResp))
	require.False(t, intentResp.Hit)
	require.True(t, intentResp.DirectUpload)
	require.True(t, intentResp.Accelerated)
	require.Equal(t, http.MethodPut, intentResp.Upload.Method)
	require.Contains(t, intentResp.Upload.URL, "oss-accelerate.aliyuncs.com")
	require.Equal(t, []bool{true}, ossStore.presignPutAcc)

	// 2. 模拟客户端直传 PNG 字节至 OSS，然后调用 commit
	uploadID := uuid.MustParse(intentResp.UploadID)
	assetID := uuid.New()
	storageKey := "references/" + assetID.String() + "/object"
	ossStore.objects[storageKey] = png

	mock.ExpectQuery("SELECT asset_id,storage_backend,storage_key,original_filename,media_type,mime_type,size_bytes,sha256,status,expires_at").
		WithArgs(uploadID, int64(2), int64(1), int64(3)).
		WillReturnRows(sqlmock.NewRows([]string{"asset_id", "storage_backend", "storage_key", "original_filename", "media_type", "mime_type", "size_bytes", "sha256", "status", "expires_at"}).
			AddRow(assetID, "oss", storageKey, "ref.png", "image", "image/png", int64(len(png)), digest, "pending", time.Now().UTC().Add(5*time.Minute)))
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE temporary_asset_upload_intents SET status='committed'").
		WithArgs(uploadID).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO temporary_assets").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	commitBody, _ := json.Marshal(map[string]any{"upload_id": uploadID.String()})
	commitReq := httptest.NewRequest(http.MethodPost, "https://yingzo.art/api/v1/agent/assets/commit", bytes.NewReader(commitBody))
	commitReq.Header.Set("Content-Type", "application/json")
	commitW := httptest.NewRecorder()
	router.ServeHTTP(commitW, commitReq)
	require.Equal(t, http.StatusCreated, commitW.Code)
	var committed temporaryAssetUploadResult
	require.NoError(t, json.Unmarshal(commitW.Body.Bytes(), &committed))
	require.Equal(t, assetID, committed.ID)
	require.Equal(t, "https://yingzo.art/media/"+assetID.String()+"/asset.png", committed.URL)
	require.Equal(t, 1, committed.Metadata.Width)
	require.Equal(t, 1, committed.Metadata.Height)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestServeOSSMediaHeadReturns200AndGetRedirectsByPurpose(t *testing.T) {
	gin.SetMode(gin.TestMode)
	// upstreamAcc=true (参考素材加速), deliveryAcc=false (生成产物不加速)
	h, mock, ossStore := setupOSSAgentHandler(t, false, true, false)
	png := onePixelPNG(t)
	refID := uuid.New()
	refKey := "references/" + refID.String() + "/object"
	ossStore.objects[refKey] = png

	router := authedDirectUploadRouter(h)

	// HEAD 必须返回 200 而不是 307（兼容老客户端 redirect:'error'）
	mock.ExpectQuery("SELECT storage_backend,storage_key,original_filename,mime_type,size_bytes,").
		WithArgs(refID).
		WillReturnRows(sqlmock.NewRows([]string{"storage_backend", "storage_key", "original_filename", "mime_type", "size_bytes", "expires_at"}).
			AddRow("oss", refKey, "ref.png", "image/png", len(png), time.Now().Add(time.Hour)))
	mock.ExpectQuery("SELECT purpose FROM temporary_assets WHERE id=\\$1").
		WithArgs(refID).WillReturnRows(sqlmock.NewRows([]string{"purpose"}).AddRow(service.TemporaryAssetPurposeReference))
	mock.ExpectExec("UPDATE temporary_assets SET last_accessed_at").WithArgs(refID).WillReturnResult(sqlmock.NewResult(0, 1))

	headW := httptest.NewRecorder()
	router.ServeHTTP(headW, httptest.NewRequest(http.MethodHead, "/media/"+refID.String()+"/asset.png", nil))
	require.Equal(t, http.StatusOK, headW.Code)

	// GET 参考素材 -> 307 到加速域名
	mock.ExpectQuery("SELECT storage_backend,storage_key,original_filename,mime_type,size_bytes,").
		WithArgs(refID).
		WillReturnRows(sqlmock.NewRows([]string{"storage_backend", "storage_key", "original_filename", "mime_type", "size_bytes", "expires_at"}).
			AddRow("oss", refKey, "ref.png", "image/png", len(png), time.Now().Add(time.Hour)))
	mock.ExpectQuery("SELECT purpose FROM temporary_assets WHERE id=\\$1").
		WithArgs(refID).WillReturnRows(sqlmock.NewRows([]string{"purpose"}).AddRow(service.TemporaryAssetPurposeReference))
	mock.ExpectExec("UPDATE temporary_assets SET last_accessed_at").WithArgs(refID).WillReturnResult(sqlmock.NewResult(0, 1))

	getRefW := httptest.NewRecorder()
	router.ServeHTTP(getRefW, httptest.NewRequest(http.MethodGet, "/media/"+refID.String()+"/asset.png", nil))
	require.Equal(t, http.StatusTemporaryRedirect, getRefW.Code)
	require.Contains(t, getRefW.Header().Get("Location"), "oss-accelerate.aliyuncs.com")

	// GET 生成产物 -> 307 到标准域名（因 deliveryAcc=false）
	genID := uuid.New()
	genKey := "generated/" + genID.String() + "/object"
	ossStore.objects[genKey] = png
	mock.ExpectQuery("SELECT storage_backend,storage_key,original_filename,mime_type,size_bytes,").
		WithArgs(genID).
		WillReturnRows(sqlmock.NewRows([]string{"storage_backend", "storage_key", "original_filename", "mime_type", "size_bytes", "expires_at"}).
			AddRow("oss", genKey, "gen.png", "image/png", len(png), time.Now().Add(time.Hour)))
	mock.ExpectQuery("SELECT purpose FROM temporary_assets WHERE id=\\$1").
		WithArgs(genID).WillReturnRows(sqlmock.NewRows([]string{"purpose"}).AddRow(service.TemporaryAssetPurposeGenerated))
	mock.ExpectExec("UPDATE temporary_assets SET last_accessed_at").WithArgs(genID).WillReturnResult(sqlmock.NewResult(0, 1))

	getGenW := httptest.NewRecorder()
	router.ServeHTTP(getGenW, httptest.NewRequest(http.MethodGet, "/media/"+genID.String()+"/asset.png", nil))
	require.Equal(t, http.StatusTemporaryRedirect, getGenW.Code)
	require.Contains(t, getGenW.Header().Get("Location"), "oss-cn-hongkong.aliyuncs.com")
	require.NoError(t, mock.ExpectationsWereMet())
}
