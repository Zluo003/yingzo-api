package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"sync"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	settingKeyAliyunOSSConfig             = "aliyun_oss_config"
	aliyunOSSConfigSchemaVersion          = 1
	defaultAliyunOSSAccelerateEndpoint    = "https://oss-accelerate.aliyuncs.com"
	overseasAliyunOSSAccelerateEndpoint   = "https://oss-accelerate-overseas.aliyuncs.com"
	defaultAliyunOSSPresignExpiryMinutes  = 60
	maxAliyunOSSPresignExpiryMinutes      = 1440
	minAliyunOSSPresignExpiryMinutes      = 5
)

// AliyunOSSConfig 是全局统一的阿里云 OSS 配置，被参考素材、生成产物缓存和
// 桌面客户端软件升级共用同一个 Bucket，通过各业务模块的前缀与加速开关区分。
type AliyunOSSConfig struct {
	SchemaVersion        int    `json:"schema_version"`
	Region               string `json:"region"`
	Bucket               string `json:"bucket"`
	AccessKeyID          string `json:"access_key_id"`
	AccessKeySecret      string `json:"access_key_secret,omitempty"`
	Endpoint             string `json:"endpoint"`
	AccelerateEndpoint   string `json:"accelerate_endpoint"`
	PresignExpiryMinutes int    `json:"presign_expiry_minutes"`
}

// IsConfigured 判断统一阿里云 OSS 配置是否具备最基本的连接信息。
func (c AliyunOSSConfig) IsConfigured() bool {
	return strings.TrimSpace(c.Region) != "" &&
		strings.TrimSpace(c.Bucket) != "" &&
		strings.TrimSpace(c.AccessKeyID) != "" &&
		strings.TrimSpace(c.AccessKeySecret) != ""
}

// EffectiveEndpoint 返回实际使用的标准公网 Endpoint。
func (c AliyunOSSConfig) EffectiveEndpoint() string {
	if ep := strings.TrimSpace(c.Endpoint); ep != "" {
		return ep
	}
	region := normalizeAliyunOSSRegion(c.Region)
	if region == "" {
		return ""
	}
	return fmt.Sprintf("https://oss-%s.aliyuncs.com", region)
}

// EffectiveAccelerateEndpoint 返回实际使用的传输加速 Endpoint。
func (c AliyunOSSConfig) EffectiveAccelerateEndpoint() string {
	if ep := strings.TrimSpace(c.AccelerateEndpoint); ep != "" {
		return ep
	}
	return defaultAliyunOSSAccelerateEndpoint
}

// PresignExpiry 返回用于下载/分发预签名 URL 的有效时长。
func (c AliyunOSSConfig) PresignExpiry() time.Duration {
	minutes := c.PresignExpiryMinutes
	if minutes < minAliyunOSSPresignExpiryMinutes {
		minutes = defaultAliyunOSSPresignExpiryMinutes
	}
	return time.Duration(minutes) * time.Minute
}

// AliyunOSSSettingsView 返回给管理后台的视图（永远不回传明文 AccessKeySecret）。
type AliyunOSSSettingsView struct {
	AliyunOSSConfig
	Configured                  bool   `json:"configured"`
	AccessKeySecretConfigured   bool   `json:"access_key_secret_configured"`
	EffectiveEndpoint           string `json:"effective_endpoint"`
	EffectiveAccelerateEndpoint string `json:"effective_accelerate_endpoint"`
}

// AliyunOSSTestInput 供管理后台测试连通性使用。
type AliyunOSSTestInput struct {
	AliyunOSSConfig
	TestAccelerate bool `json:"test_accelerate"`
}

// AliyunOSSTestCheck 单条链路（标准或传输加速）的测试结果。
type AliyunOSSTestCheck struct {
	OK        bool   `json:"ok"`
	Endpoint  string `json:"endpoint"`
	LatencyMs int64  `json:"latency_ms"`
	Message   string `json:"message"`
}

// AliyunOSSTestResult 是阿里云 OSS 连通性测试的完整返回结果。
type AliyunOSSTestResult struct {
	OK                          bool                `json:"ok"`
	Message                     string              `json:"message"`
	Standard                    AliyunOSSTestCheck  `json:"standard"`
	Accelerate                  *AliyunOSSTestCheck `json:"accelerate,omitempty"`
	TransferAccelerationEnabled *bool               `json:"transfer_acceleration_enabled,omitempty"`
}

// AliyunOSSPresignOptions 控制签发 OSS 下载预签名 URL 的参数。
type AliyunOSSPresignOptions struct {
	Accelerate         bool
	Expiry             time.Duration
	ContentType        string
	ContentDisposition string
}

// AliyunOSSPutPresignOptions 控制签发 OSS 直传 PUT 预签名 URL 的参数。
type AliyunOSSPutPresignOptions struct {
	Accelerate      bool
	Expiry          time.Duration
	ContentType     string
	ContentLength   int64
	ForbidOverwrite bool
}

// AliyunOSSPresignedRequest 返回给客户端的直传预签名信息。
type AliyunOSSPresignedRequest struct {
	Method    string            `json:"method"`
	URL       string            `json:"url"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expires_at"`
}

// AliyunOSSStore 是基于阿里云官方 OSS SDK v2 的原生对象存储接口，
// 支持按单次调用粒度动态切换标准公网 Endpoint 与传输加速 Endpoint。
type AliyunOSSStore interface {
	Upload(ctx context.Context, key string, body io.Reader, contentType string, accelerate bool) (int64, error)
	UploadFile(ctx context.Context, key string, filePath string, contentType string, accelerate bool) (int64, error)
	UploadSized(ctx context.Context, key string, body io.ReadSeeker, contentType string, size int64, accelerate bool) (int64, error)
	Stat(ctx context.Context, key string, accelerate bool) (int64, error)
	Download(ctx context.Context, key string, accelerate bool) (io.ReadCloser, error)
	DownloadRange(ctx context.Context, key string, start, end int64, accelerate bool) (io.ReadCloser, error)
	Delete(ctx context.Context, key string, accelerate bool) error
	PresignGet(ctx context.Context, key string, opts AliyunOSSPresignOptions) (string, error)
	PresignPut(ctx context.Context, key string, opts AliyunOSSPutPresignOptions) (*AliyunOSSPresignedRequest, error)
	TestConnectivity(ctx context.Context, testAccelerate bool) (*AliyunOSSTestResult, error)
}

// AliyunOSSStoreFactory 根据统一 OSS 配置构造原生 OSS 客户端。
type AliyunOSSStoreFactory func(ctx context.Context, cfg *AliyunOSSConfig) (AliyunOSSStore, error)

// AliyunOSSService 管理全局唯一的阿里云 OSS 配置及其实例缓存。
type AliyunOSSService struct {
	settingRepo  SettingRepository
	encryptor    SecretEncryptor
	storeFactory AliyunOSSStoreFactory

	storeMu          sync.Mutex
	storeFingerprint string
	store            AliyunOSSStore
}

// NewAliyunOSSService 创建统一阿里云 OSS 配置服务。
func NewAliyunOSSService(
	settingRepo SettingRepository,
	encryptor SecretEncryptor,
	storeFactory AliyunOSSStoreFactory,
) *AliyunOSSService {
	return &AliyunOSSService{
		settingRepo:  settingRepo,
		encryptor:    encryptor,
		storeFactory: storeFactory,
	}
}

// DefaultAliyunOSSConfig 返回带合理默认值的空配置。
func DefaultAliyunOSSConfig() AliyunOSSConfig {
	return AliyunOSSConfig{
		SchemaVersion:        aliyunOSSConfigSchemaVersion,
		AccelerateEndpoint:   defaultAliyunOSSAccelerateEndpoint,
		PresignExpiryMinutes: defaultAliyunOSSPresignExpiryMinutes,
	}
}

// GetSettings 返回管理后台所需的统一 OSS 配置视图（不含明文密钥）。
func (s *AliyunOSSService) GetSettings(ctx context.Context) (*AliyunOSSSettingsView, error) {
	cfg, err := s.LoadConfig(ctx)
	if err != nil {
		return nil, err
	}
	return buildAliyunOSSSettingsView(cfg), nil
}

// UpdateSettings 校验并加密持久化统一阿里云 OSS 配置。
func (s *AliyunOSSService) UpdateSettings(ctx context.Context, input AliyunOSSConfig) (*AliyunOSSSettingsView, error) {
	current, _ := s.LoadConfig(ctx)
	if strings.TrimSpace(input.AccessKeySecret) == "" {
		input.AccessKeySecret = current.AccessKeySecret
	}
	normalized, err := normalizeAliyunOSSConfig(input, true)
	if err != nil {
		return nil, infraerrors.BadRequest("ALIYUN_OSS_CONFIG_INVALID", err.Error())
	}
	stored := normalized
	if stored.AccessKeySecret != "" {
		if s.encryptor == nil {
			return nil, errors.New("aliyun OSS secret encryptor is unavailable")
		}
		stored.AccessKeySecret, err = s.encryptor.Encrypt(stored.AccessKeySecret)
		if err != nil {
			return nil, fmt.Errorf("encrypt aliyun OSS access key secret: %w", err)
		}
	}
	payload, err := json.Marshal(stored)
	if err != nil {
		return nil, fmt.Errorf("marshal aliyun OSS config: %w", err)
	}
	if s.settingRepo == nil {
		return nil, errors.New("aliyun OSS setting repository is unavailable")
	}
	if err := s.settingRepo.Set(ctx, settingKeyAliyunOSSConfig, string(payload)); err != nil {
		return nil, fmt.Errorf("save aliyun OSS config: %w", err)
	}
	s.invalidateStore()
	return buildAliyunOSSSettingsView(normalized), nil
}

// TestSettings 对传入配置（密钥留空时沿用已保存密钥）执行实时连通性探针，不落库。
func (s *AliyunOSSService) TestSettings(ctx context.Context, input AliyunOSSTestInput) (*AliyunOSSTestResult, error) {
	current, _ := s.LoadConfig(ctx)
	cfg := input.AliyunOSSConfig
	if strings.TrimSpace(cfg.AccessKeySecret) == "" {
		cfg.AccessKeySecret = current.AccessKeySecret
	}
	normalized, err := normalizeAliyunOSSConfig(cfg, true)
	if err != nil {
		return &AliyunOSSTestResult{
			OK:      false,
			Message: err.Error(),
		}, nil
	}
	if s.storeFactory == nil {
		return nil, errors.New("aliyun OSS store factory is unavailable")
	}
	store, err := s.storeFactory(ctx, &normalized)
	if err != nil {
		return &AliyunOSSTestResult{
			OK:      false,
			Message: fmt.Sprintf("初始化阿里云 OSS 客户端失败: %v", err),
		}, nil
	}
	return store.TestConnectivity(ctx, input.TestAccelerate)
}

// LoadConfig 加载解密后的当前统一阿里云 OSS 配置。未配置时返回默认值。
func (s *AliyunOSSService) LoadConfig(ctx context.Context) (AliyunOSSConfig, error) {
	cfg := DefaultAliyunOSSConfig()
	if s == nil || s.settingRepo == nil {
		return cfg, nil
	}
	raw, err := s.settingRepo.GetValue(ctx, settingKeyAliyunOSSConfig)
	if err != nil || strings.TrimSpace(raw) == "" {
		return cfg, nil
	}
	var stored AliyunOSSConfig
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return cfg, fmt.Errorf("decode aliyun OSS config: %w", err)
	}
	if stored.AccessKeySecret != "" {
		if s.encryptor == nil {
			return cfg, errors.New("aliyun OSS secret encryptor is unavailable")
		}
		stored.AccessKeySecret, err = s.encryptor.Decrypt(stored.AccessKeySecret)
		if err != nil {
			return cfg, fmt.Errorf("decrypt aliyun OSS access key secret: %w", err)
		}
	}
	normalized, err := normalizeAliyunOSSConfig(stored, false)
	if err != nil {
		return cfg, fmt.Errorf("stored aliyun OSS config is invalid: %w", err)
	}
	return normalized, nil
}

// Store 返回当前配置对应的原生阿里云 OSS 存储实例与配置副本（按配置指纹缓存）。
func (s *AliyunOSSService) Store(ctx context.Context) (AliyunOSSStore, AliyunOSSConfig, error) {
	if s == nil {
		return nil, AliyunOSSConfig{}, errors.New("阿里云 OSS 服务未初始化")
	}
	cfg, err := s.LoadConfig(ctx)
	if err != nil {
		return nil, AliyunOSSConfig{}, err
	}
	if !cfg.IsConfigured() {
		return nil, cfg, errors.New("请先在「阿里云 OSS 统一配置」中填写 Region、Bucket、AccessKey ID 与 AccessKey Secret")
	}
	if s.storeFactory == nil {
		return nil, cfg, errors.New("阿里云 OSS 客户端工厂未初始化")
	}
	fpPayload, _ := json.Marshal(cfg)
	sum := sha256.Sum256(fpPayload)
	fp := hex.EncodeToString(sum[:])

	s.storeMu.Lock()
	defer s.storeMu.Unlock()
	if s.store != nil && s.storeFingerprint == fp {
		return s.store, cfg, nil
	}
	store, err := s.storeFactory(ctx, &cfg)
	if err != nil {
		return nil, cfg, fmt.Errorf("初始化阿里云 OSS 客户端失败: %w", err)
	}
	s.store = store
	s.storeFingerprint = fp
	return store, cfg, nil
}

// TestActiveConnection 对当前已保存的统一 OSS 配置执行连通性校验（用于业务模块保存/测试）。
func (s *AliyunOSSService) TestActiveConnection(ctx context.Context, requireAccelerate bool) (*AliyunOSSTestResult, error) {
	store, _, err := s.Store(ctx)
	if err != nil {
		return nil, err
	}
	res, err := store.TestConnectivity(ctx, requireAccelerate)
	if err != nil {
		return nil, err
	}
	if !res.OK {
		return res, errors.New(res.Message)
	}
	if requireAccelerate && res.Accelerate != nil && !res.Accelerate.OK {
		return res, errors.New(res.Accelerate.Message)
	}
	return res, nil
}

func (s *AliyunOSSService) invalidateStore() {
	s.storeMu.Lock()
	s.store = nil
	s.storeFingerprint = ""
	s.storeMu.Unlock()
}

func buildAliyunOSSSettingsView(cfg AliyunOSSConfig) *AliyunOSSSettingsView {
	secretConfigured := strings.TrimSpace(cfg.AccessKeySecret) != ""
	configured := cfg.IsConfigured()
	sanitized := cfg
	sanitized.AccessKeySecret = ""
	return &AliyunOSSSettingsView{
		AliyunOSSConfig:             sanitized,
		Configured:                  configured,
		AccessKeySecretConfigured:   secretConfigured,
		EffectiveEndpoint:           cfg.EffectiveEndpoint(),
		EffectiveAccelerateEndpoint: cfg.EffectiveAccelerateEndpoint(),
	}
}

func normalizeAliyunOSSRegion(raw string) string {
	region := strings.ToLower(strings.TrimSpace(raw))
	region = strings.TrimPrefix(region, "oss-")
	return region
}

func normalizeAliyunOSSEndpoint(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "https://" + trimmed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return "", errors.New("Endpoint 必须是有效的 HTTP(S) 域名地址（不包含路径或查询参数）")
	}
	if parsed.Scheme != "https" {
		return "", errors.New("阿里云 OSS Endpoint 必须使用 HTTPS")
	}
	return strings.TrimRight(parsed.Scheme+"://"+parsed.Host, "/"), nil
}

func normalizeAliyunOSSConfig(input AliyunOSSConfig, requireCredentials bool) (AliyunOSSConfig, error) {
	if input.SchemaVersion == 0 {
		input.SchemaVersion = aliyunOSSConfigSchemaVersion
	}
	if input.SchemaVersion != aliyunOSSConfigSchemaVersion {
		return AliyunOSSConfig{}, fmt.Errorf("不支持的阿里云 OSS 配置版本: %d", input.SchemaVersion)
	}
	input.Region = normalizeAliyunOSSRegion(input.Region)
	input.Bucket = strings.TrimSpace(input.Bucket)
	input.AccessKeyID = strings.TrimSpace(input.AccessKeyID)
	input.AccessKeySecret = strings.TrimSpace(input.AccessKeySecret)

	var err error
	input.Endpoint, err = normalizeAliyunOSSEndpoint(input.Endpoint)
	if err != nil {
		return AliyunOSSConfig{}, fmt.Errorf("标准 Endpoint 无效: %w", err)
	}
	input.AccelerateEndpoint, err = normalizeAliyunOSSEndpoint(input.AccelerateEndpoint)
	if err != nil {
		return AliyunOSSConfig{}, fmt.Errorf("传输加速 Endpoint 无效: %w", err)
	}
	if input.AccelerateEndpoint == "" {
		input.AccelerateEndpoint = defaultAliyunOSSAccelerateEndpoint
	}
	if input.PresignExpiryMinutes == 0 {
		input.PresignExpiryMinutes = defaultAliyunOSSPresignExpiryMinutes
	}
	if input.PresignExpiryMinutes < minAliyunOSSPresignExpiryMinutes || input.PresignExpiryMinutes > maxAliyunOSSPresignExpiryMinutes {
		return AliyunOSSConfig{}, fmt.Errorf("预签名有效期必须在 %d 到 %d 分钟之间", minAliyunOSSPresignExpiryMinutes, maxAliyunOSSPresignExpiryMinutes)
	}
	if requireCredentials {
		if input.Region == "" {
			return AliyunOSSConfig{}, errors.New("请填写阿里云 OSS Region（例如 cn-hongkong、cn-hangzhou）")
		}
		if input.Bucket == "" {
			return AliyunOSSConfig{}, errors.New("请填写阿里云 OSS Bucket 名称")
		}
		if input.AccessKeyID == "" || input.AccessKeySecret == "" {
			return AliyunOSSConfig{}, errors.New("请填写阿里云 OSS AccessKey ID 和 AccessKey Secret")
		}
	}
	return input, nil
}

// normalizeAliyunOSSPrefix 归一化各业务模块的 OSS 对象前缀，确保无危险路径段。
func normalizeAliyunOSSPrefix(raw, fallback string, trailingSlash bool) (string, error) {
	trimmed := strings.Trim(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		trimmed = strings.Trim(strings.TrimSpace(fallback), "/")
	}
	if trimmed == "" {
		return "", nil
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", errors.New("OSS 对象前缀包含非法路径段")
		}
	}
	if trailingSlash {
		return trimmed + "/", nil
	}
	return trimmed, nil
}
