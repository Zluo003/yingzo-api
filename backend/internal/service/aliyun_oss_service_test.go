package service

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type memoryAliyunOSSStore struct {
	objects         map[string][]byte
	uploadAccFlags  []bool
	presignGetFlags []bool
	presignPutFlags []bool
	deletedKeys     []string
	testResult      *AliyunOSSTestResult
}

func newMemoryAliyunOSSStore() *memoryAliyunOSSStore {
	return &memoryAliyunOSSStore{objects: make(map[string][]byte)}
}

func (m *memoryAliyunOSSStore) Upload(_ context.Context, key string, body io.Reader, _ string, accelerate bool) (int64, error) {
	data, err := io.ReadAll(body)
	if err != nil {
		return 0, err
	}
	m.objects[key] = data
	m.uploadAccFlags = append(m.uploadAccFlags, accelerate)
	return int64(len(data)), nil
}

func (m *memoryAliyunOSSStore) UploadFile(_ context.Context, key string, filePath string, _ string, accelerate bool) (int64, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return 0, err
	}
	m.objects[key] = data
	m.uploadAccFlags = append(m.uploadAccFlags, accelerate)
	return int64(len(data)), nil
}

func (m *memoryAliyunOSSStore) UploadSized(_ context.Context, key string, body io.ReadSeeker, _ string, _ int64, accelerate bool) (int64, error) {
	data, err := io.ReadAll(body)
	if err != nil {
		return 0, err
	}
	m.objects[key] = data
	m.uploadAccFlags = append(m.uploadAccFlags, accelerate)
	return int64(len(data)), nil
}

func (m *memoryAliyunOSSStore) Stat(_ context.Context, key string, _ bool) (int64, error) {
	data, ok := m.objects[key]
	if !ok {
		return 0, os.ErrNotExist
	}
	return int64(len(data)), nil
}

func (m *memoryAliyunOSSStore) Download(_ context.Context, key string, _ bool) (io.ReadCloser, error) {
	data, ok := m.objects[key]
	if !ok {
		return nil, os.ErrNotExist
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (m *memoryAliyunOSSStore) DownloadRange(_ context.Context, key string, start, end int64, _ bool) (io.ReadCloser, error) {
	data, ok := m.objects[key]
	if !ok {
		return nil, os.ErrNotExist
	}
	if start < 0 {
		start = 0
	}
	if end >= int64(len(data)) {
		end = int64(len(data)) - 1
	}
	return io.NopCloser(bytes.NewReader(data[start : end+1])), nil
}

func (m *memoryAliyunOSSStore) Delete(_ context.Context, key string, _ bool) error {
	delete(m.objects, key)
	m.deletedKeys = append(m.deletedKeys, key)
	return nil
}

func (m *memoryAliyunOSSStore) PresignGet(_ context.Context, key string, opts AliyunOSSPresignOptions) (string, error) {
	m.presignGetFlags = append(m.presignGetFlags, opts.Accelerate)
	host := "yingzo-bucket.oss-cn-hongkong.aliyuncs.com"
	if opts.Accelerate {
		host = "yingzo-bucket.oss-accelerate.aliyuncs.com"
	}
	return "https://" + host + "/" + strings.TrimLeft(key, "/") + "?x-oss-signature=test", nil
}

func (m *memoryAliyunOSSStore) PresignPut(_ context.Context, key string, opts AliyunOSSPutPresignOptions) (*AliyunOSSPresignedRequest, error) {
	m.presignPutFlags = append(m.presignPutFlags, opts.Accelerate)
	host := "yingzo-bucket.oss-cn-hongkong.aliyuncs.com"
	if opts.Accelerate {
		host = "yingzo-bucket.oss-accelerate.aliyuncs.com"
	}
	return &AliyunOSSPresignedRequest{
		Method: "PUT",
		URL:    "https://" + host + "/" + strings.TrimLeft(key, "/") + "?x-oss-signature=put",
		Headers: map[string]string{
			"Content-Type":            opts.ContentType,
			"x-oss-forbid-overwrite":  "true",
		},
		ExpiresAt: time.Now().UTC().Add(10 * time.Minute),
	}, nil
}

func (m *memoryAliyunOSSStore) TestConnectivity(_ context.Context, testAccelerate bool) (*AliyunOSSTestResult, error) {
	if m.testResult != nil {
		res := *m.testResult
		if testAccelerate && res.Accelerate != nil && !res.Accelerate.OK {
			res.OK = false
			res.Message = "传输加速 Endpoint 连通性测试失败: " + res.Accelerate.Message
		}
		return &res, nil
	}
	enabled := true
	return &AliyunOSSTestResult{
		OK:      true,
		Message: "ok",
		Standard: AliyunOSSTestCheck{
			OK:        true,
			Endpoint:  "https://oss-cn-hongkong.aliyuncs.com",
			LatencyMs: 25,
			Message:   "ok",
		},
		Accelerate: &AliyunOSSTestCheck{
			OK:        true,
			Endpoint:  "https://oss-accelerate.aliyuncs.com",
			LatencyMs: 18,
			Message:   "ok",
		},
		TransferAccelerationEnabled: &enabled,
	}, nil
}

type ossTestSettingRepo struct {
	values map[string]string
}

func (r *ossTestSettingRepo) Get(_ context.Context, key string) (*Setting, error) {
	return &Setting{Key: key, Value: r.values[key]}, nil
}
func (r *ossTestSettingRepo) GetValue(_ context.Context, key string) (string, error) {
	return r.values[key], nil
}
func (r *ossTestSettingRepo) Set(_ context.Context, key, value string) error {
	r.values[key] = value
	return nil
}
func (r *ossTestSettingRepo) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		out[k] = r.values[k]
	}
	return out, nil
}
func (r *ossTestSettingRepo) SetMultiple(_ context.Context, settings map[string]string) error {
	for k, v := range settings {
		r.values[k] = v
	}
	return nil
}
func (r *ossTestSettingRepo) GetAll(_ context.Context) (map[string]string, error) {
	out := make(map[string]string, len(r.values))
	for k, v := range r.values {
		out[k] = v
	}
	return out, nil
}
func (r *ossTestSettingRepo) Delete(_ context.Context, key string) error {
	delete(r.values, key)
	return nil
}

type ossTestEncryptor struct{}

func (ossTestEncryptor) Encrypt(plaintext string) (string, error)  { return "enc:" + plaintext, nil }
func (ossTestEncryptor) Decrypt(ciphertext string) (string, error) { return strings.TrimPrefix(ciphertext, "enc:"), nil }

func TestAliyunOSSServiceUpdateLoadAndTest(t *testing.T) {
	repo := &ossTestSettingRepo{values: map[string]string{}}
	store := newMemoryAliyunOSSStore()
	svc := NewAliyunOSSService(repo, ossTestEncryptor{}, func(_ context.Context, _ *AliyunOSSConfig) (AliyunOSSStore, error) {
		return store, nil
	})

	view, err := svc.UpdateSettings(context.Background(), AliyunOSSConfig{
		Region:          "oss-cn-hongkong",
		Bucket:          "yingzo-bucket",
		AccessKeyID:     "LTAI-test",
		AccessKeySecret: "secret-123",
	})
	require.NoError(t, err)
	require.True(t, view.Configured)
	require.True(t, view.AccessKeySecretConfigured)
	require.Empty(t, view.AccessKeySecret)
	require.Equal(t, "cn-hongkong", view.Region)
	require.Equal(t, "https://oss-cn-hongkong.aliyuncs.com", view.EffectiveEndpoint)
	require.Equal(t, "https://oss-accelerate.aliyuncs.com", view.EffectiveAccelerateEndpoint)
	require.Contains(t, repo.values[settingKeyAliyunOSSConfig], "enc:secret-123")

	// 留空 Secret 更新其他字段应沿用已保存密钥
	view2, err := svc.UpdateSettings(context.Background(), AliyunOSSConfig{
		Region:               "cn-hongkong",
		Bucket:               "yingzo-bucket",
		AccessKeyID:          "LTAI-test",
		PresignExpiryMinutes: 120,
	})
	require.NoError(t, err)
	require.Equal(t, 120, view2.PresignExpiryMinutes)
	loaded, err := svc.LoadConfig(context.Background())
	require.NoError(t, err)
	require.Equal(t, "secret-123", loaded.AccessKeySecret)

	// 测试连通性：传输加速未开启时，非强制模式标准仍通过；强制测试加速时返回失败
	disabled := false
	store.testResult = &AliyunOSSTestResult{
		OK:      true,
		Message: "standard ok",
		Standard: AliyunOSSTestCheck{
			OK: true, Endpoint: "https://oss-cn-hongkong.aliyuncs.com", LatencyMs: 20, Message: "ok",
		},
		Accelerate: &AliyunOSSTestCheck{
			OK: false, Endpoint: "https://oss-accelerate.aliyuncs.com", LatencyMs: 40, Message: "not enabled",
		},
		TransferAccelerationEnabled: &disabled,
	}
	res1, err := svc.TestSettings(context.Background(), AliyunOSSTestInput{
		AliyunOSSConfig: AliyunOSSConfig{Region: "cn-hongkong", Bucket: "yingzo-bucket", AccessKeyID: "LTAI-test"},
		TestAccelerate:  false,
	})
	require.NoError(t, err)
	require.True(t, res1.OK)
	require.NotNil(t, res1.Accelerate)
	require.False(t, res1.Accelerate.OK)

	res2, err := svc.TestSettings(context.Background(), AliyunOSSTestInput{
		AliyunOSSConfig: AliyunOSSConfig{Region: "cn-hongkong", Bucket: "yingzo-bucket", AccessKeyID: "LTAI-test"},
		TestAccelerate:  true,
	})
	require.NoError(t, err)
	require.False(t, res2.OK)
	require.Contains(t, res2.Message, "传输加速")
}

func TestFileStorageAndGeneratedOSSAccelerateToggles(t *testing.T) {
	repo := &ossTestSettingRepo{values: map[string]string{}}
	store := newMemoryAliyunOSSStore()
	ossSvc := NewAliyunOSSService(repo, ossTestEncryptor{}, func(_ context.Context, _ *AliyunOSSConfig) (AliyunOSSStore, error) {
		return store, nil
	})
	_, err := ossSvc.UpdateSettings(context.Background(), AliyunOSSConfig{
		Region:          "cn-hongkong",
		Bucket:          "yingzo-bucket",
		AccessKeyID:     "LTAI-test",
		AccessKeySecret: "secret-123",
	})
	require.NoError(t, err)

	cfg := &config.Config{}
	cfg.Pricing.DataDir = t.TempDir()
	fsSvc := NewFileStorageService(nil, repo, ossTestEncryptor{}, nil, cfg)
	fsSvc.SetAliyunOSSService(ossSvc)

	updated, err := fsSvc.UpdateSettings(context.Background(), FileStorageConfig{
		Backend:              "oss",
		RetentionHours:       12,
		DailyMaxCount:        100,
		DailyMaxBytes:        1 << 30,
		ResultRetentionHours: 48,
		OSS: FileStorageOSSConfig{
			Prefix:             "refs",
			UploadAccelerate:   true,
			UpstreamAccelerate: true,
		},
		Generated: &GeneratedStorageConfig{
			Backend:            "oss",
			PresignExpiryHours: 12,
			OSS: GeneratedOSSConfig{
				Prefix:             "outputs",
				IngestAccelerate:   false,
				DeliveryAccelerate: true,
			},
		},
	})
	require.NoError(t, err)
	require.Equal(t, "oss", updated.Backend)
	require.Equal(t, "refs/", updated.OSS.Prefix)
	require.True(t, updated.OSS.UploadAccelerate)
	require.True(t, updated.OSS.UpstreamAccelerate)
	require.NotNil(t, updated.Generated)
	require.Equal(t, "oss", updated.Generated.Backend)
	require.Equal(t, "outputs/", updated.Generated.OSS.Prefix)
	require.False(t, updated.Generated.OSS.IngestAccelerate)
	require.True(t, updated.Generated.OSS.DeliveryAccelerate)

	// 验证生成产物写入使用 IngestAccelerate=false
	tmpFile := filepath.Join(t.TempDir(), "video.mp4")
	require.NoError(t, os.WriteFile(tmpFile, []byte("fake-video"), 0o600))
	backend, key, err := fsSvc.storeGeneratedFile(context.Background(), updated.Generated, "asset-1", tmpFile, "video/mp4")
	require.NoError(t, err)
	require.Equal(t, "oss", backend)
	require.Equal(t, "outputs/asset-1/object", key)
	require.Equal(t, []bool{false}, store.uploadAccFlags)

	// 验证发给下游使用 DeliveryAccelerate=true，发给上游参考素材使用 UpstreamAccelerate=true
	genURL, err := fsSvc.PresignOSSObjectURL(context.Background(), key, TemporaryAssetPurposeGenerated, "video/mp4")
	require.NoError(t, err)
	require.Contains(t, genURL, "oss-accelerate.aliyuncs.com")

	refURL, err := fsSvc.PresignOSSObjectURL(context.Background(), "refs/r1/object", TemporaryAssetPurposeReference, "image/jpeg")
	require.NoError(t, err)
	require.Contains(t, refURL, "oss-accelerate.aliyuncs.com")
	require.Equal(t, []bool{true, true}, store.presignGetFlags)
}

func TestDesktopUpdateOSSUploadAndDynamicDownloadAccelerate(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	repo := &ossTestSettingRepo{values: map[string]string{}}
	store := newMemoryAliyunOSSStore()
	ossSvc := NewAliyunOSSService(repo, ossTestEncryptor{}, func(_ context.Context, _ *AliyunOSSConfig) (AliyunOSSStore, error) {
		return store, nil
	})
	_, err = ossSvc.UpdateSettings(context.Background(), AliyunOSSConfig{
		Region:          "cn-hongkong",
		Bucket:          "yingzo-bucket",
		AccessKeyID:     "LTAI-test",
		AccessKeySecret: "secret-123",
	})
	require.NoError(t, err)

	cfg := &config.Config{}
	cfg.Pricing.DataDir = t.TempDir()
	svc := NewDesktopUpdateService(db, repo, ossTestEncryptor{}, nil, cfg)
	svc.SetAliyunOSSService(ossSvc)

	view, err := svc.UpdateStorage(context.Background(), DesktopUpdateStorageConfig{
		Backend: "oss",
		OSS: DesktopUpdateOSSConfig{
			Prefix:             "releases",
			UploadAccelerate:   true,
			DownloadAccelerate: false,
		},
	})
	require.NoError(t, err)
	require.Equal(t, "oss", view.Backend)
	require.True(t, view.OSSConfigured)
	require.Equal(t, "releases", view.OSS.Prefix)

	// 测试 RedirectURL 动态读取当前 DownloadAccelerate 开关：先关闭（标准域名），再开启（加速域名）
	releaseID := "11111111-1111-1111-1111-111111111111"
	cols := []string{"id", "version", "platform", "arch", "status", "package_filename", "storage_backend", "storage_key", "metadata_key", "package_size_bytes", "sha256", "sha512", "release_notes", "download_url", "metadata_url", "installer_filename", "installer_storage_key", "installer_size_bytes", "installer_sha256", "installer_sha512", "installer_download_url", "created_at", "published_at"}
	now := time.Now().UTC()

	mock.ExpectQuery("SELECT id, version, platform").WillReturnRows(sqlmock.NewRows(cols).AddRow(
		releaseID, "0.2.40", "darwin", "arm64", "published", "yingzo.zip", "oss", "releases/0.2.40/darwin/arm64/id/yingzo.zip", "releases/meta.yml", int64(100), "abc", "def", "", "", "", "yingzo.dmg", "releases/0.2.40/darwin/arm64/id/installer/yingzo.dmg", int64(200), "abc", "def", "", now, now,
	))
	urlStandard, err := svc.RedirectURL(context.Background(), releaseID, "installer")
	require.NoError(t, err)
	require.Contains(t, urlStandard, "oss-cn-hongkong.aliyuncs.com")

	_, err = svc.UpdateStorage(context.Background(), DesktopUpdateStorageConfig{
		Backend: "oss",
		OSS: DesktopUpdateOSSConfig{
			Prefix:             "releases",
			UploadAccelerate:   true,
			DownloadAccelerate: true,
		},
	})
	require.NoError(t, err)

	mock.ExpectQuery("SELECT id, version, platform").WillReturnRows(sqlmock.NewRows(cols).AddRow(
		releaseID, "0.2.40", "darwin", "arm64", "published", "yingzo.zip", "oss", "releases/0.2.40/darwin/arm64/id/yingzo.zip", "releases/meta.yml", int64(100), "abc", "def", "", "", "", "yingzo.dmg", "releases/0.2.40/darwin/arm64/id/installer/yingzo.dmg", int64(200), "abc", "def", "", now, now,
	))
	urlAcc, err := svc.RedirectURL(context.Background(), releaseID, "installer")
	require.NoError(t, err)
	require.Contains(t, urlAcc, "oss-accelerate.aliyuncs.com")
	require.NoError(t, mock.ExpectationsWereMet())
}
