package service

import (
	"context"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	VideoModelMinimaxH3       = "minimax-h3"
	VideoModelMinimaxH3Max    = "minimax-h3-max"
	VideoModelSeedance20      = "seedance-2.0"
	VideoModelSeedance20Fast  = "seedance-2.0-fast"
	VideoModelSeedance20Mini  = "seedance-2.0-mini"
	VideoModelSeedance25      = "seedance-2.5"
	VideoModelSeedance25Flash = "seedance-2.5-flash"
	VideoModelSeedance26      = "seedance-2.6"
	VideoModelSeedance26Flash = "seedance-2.6-flash"

	// 经 mikuapi 渠道提供的 Grok Imagine 与可灵视频。下游暴露的是网关自定义名
	// （Grok 去掉 -preview 后缀、可灵省略 video- 前缀），与上游模型名的映射由
	// mikuapi 适配器负责；两者与 Seedance 是三套完全独立的接口（端点、字段、
	// 状态值、成片机制都不同），渠道侧的分支见 mikuapi 适配器。
	VideoModelGrokImagineVideo15 = "grok-imagine-video-1.5"
	VideoModelKlingV3Omni        = "kling-v3-omni"
	VideoModelKlingV4            = "kling-v4"
	VideoModelViduQ4Preview      = "vidu-q4-preview"
	// magi-2 经 secure-skill 渠道提供；上游 magi-2-times 由账号 model_mapping 选择。
	VideoModelMagi2 = "magi-2"
	// happywan（阿里百炼全能参考视频生成模型）支持经 newtoken_official（NewToken 官方协议）、
	// xingguang（xingapi.top）与 maitoken（api.mai-token.com）渠道提供；优速版 happywan-prime 等上游名由账号 model_mapping 覆写。
	VideoModelHappyWan = "happywan"

	VideoResolution480P  = "480p"
	VideoResolution540P  = "540p"
	VideoResolution720P  = "720p"
	VideoResolution768P  = "768p"
	VideoResolution1080P = "1080p"
	VideoResolution2K    = "2K"
	VideoResolution4K    = "4K"

	VideoTaskStatusQueued     = "queued"
	VideoTaskStatusProcessing = "processing"
	VideoTaskStatusCompleted  = "completed"
	VideoTaskStatusFailed     = "failed"
	VideoTaskStatusCancelled  = "cancelled"

	VideoRefundStatusNotApplicable = "not-applicable"
	VideoRefundStatusPending       = "pending"
	VideoRefundStatusRefunded      = "refunded"
)

// videoModelSpec collects the downstream limits of one video model. The
// upstream clamps out-of-range parameters to the nearest allowed value instead
// of rejecting them, so anything we let through silently produces a video that
// differs from the one we billed for. Every limit therefore has to be enforced
// here, not left to the provider.
type videoModelSpec struct {
	Resolutions       []string
	AspectRatios      []string
	DefaultResolution string
	// AutoDurationSeconds is the duration substituted for the "auto" sentinel
	// (-1). Zero means the model has no auto duration and rejects the sentinel.
	AutoDurationSeconds int
	MinSeconds          int
	MaxSeconds          int
	MaxRefImages        int
	MaxRefVideos        int
	MaxRefAudios        int
	// MaxRefTotal caps images+videos+audios together. Zero means no aggregate
	// cap beyond the per-kind ones.
	MaxRefTotal int
	// MinRefVideoSeconds defaults to 2; MaxRefVideoSeconds caps each clip,
	// MaxRefVideoTotalSeconds caps their measured sum. MaxRefVideoBytes defaults
	// to 200 MiB when the model does not specify a file size limit.
	MinRefVideoSeconds      int
	MaxRefVideoBytes        int64
	MaxRefVideoSeconds      int
	MaxRefVideoTotalSeconds int
	// AudioNeedsVisual rejects reference sets whose only media is audio.
	AudioNeedsVisual bool
}

var (
	videoSeedanceAspectRatios = []string{"16:9", "4:3", "1:1", "3:4", "9:16", "21:9"}
	videoViduAspectRatios     = []string{"1:1", "9:16", "16:9", "3:4", "4:3"}
	videoGrokAspectRatios     = []string{"1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3"}
	videoKlingV3AspectRatios  = []string{"16:9", "9:16", "1:1"}
	videoKlingV4AspectRatios  = []string{"16:9", "9:16", "1:1", "21:9"}
	videoMagi2AspectRatios    = []string{"16:9", "9:16", "4:3", "3:4", "1:1", "21:9"}
	videoHappyWanAspectRatios = []string{"16:9", "9:16", "4:3", "3:4", "1:1", "21:9"}
)

// videoModelSpecs is the single source of truth for per-model video limits.
// Models absent from the table are only reachable through agent groups, where
// the catalog comes from each account's model_mapping; those fall back to
// videoDefaultModelSpec.
var videoModelSpecs = map[string]videoModelSpec{
	// happywan（阿里百炼全能参考视频生成，经 newtoken_official / xingguang / maitoken 接入）：480p/720p/1080p、
	// 2–45 整数秒、六种固定画幅；参考图 ≤50、视频 ≤10、音频 ≤10（合计 ≤70），
	// 参考视频单段 2–45 秒且合计 ≤45 秒（单文件 ≤200 MiB）。
	VideoModelHappyWan: {
		Resolutions:             []string{VideoResolution480P, VideoResolution720P, VideoResolution1080P},
		AspectRatios:            videoHappyWanAspectRatios,
		DefaultResolution:       VideoResolution720P,
		MinSeconds:              2,
		MaxSeconds:              45,
		MaxRefImages:            50,
		MaxRefVideos:            10,
		MaxRefAudios:            10,
		MaxRefTotal:             70,
		MinRefVideoSeconds:      2,
		MaxRefVideoSeconds:      45,
		MaxRefVideoTotalSeconds: 45,
		AudioNeedsVisual:        true,
	},
	// magi-2（secure-skill）：上游只接受 1080p、5–30 秒与六种画幅，三者都必须显式
	// 传入。参考图 ≤10、视频 ≤5、音频 ≤5（合计 20）。文档未给参考视频时长上限，
	// 沿用同规格 Seedance 2.5 Flash 的单段与合计 30 秒。
	VideoModelMagi2: {
		Resolutions: []string{VideoResolution1080P}, AspectRatios: videoMagi2AspectRatios, DefaultResolution: VideoResolution1080P,
		MinSeconds: 5, MaxSeconds: 30,
		MaxRefImages: 10, MaxRefVideos: 5, MaxRefAudios: 5, MaxRefTotal: 20,
		MaxRefVideoSeconds: 30, MaxRefVideoTotalSeconds: 30, AudioNeedsVisual: true,
	},
	VideoModelViduQ4Preview: {
		Resolutions:       []string{VideoResolution540P, VideoResolution720P, VideoResolution1080P, VideoResolution2K, VideoResolution4K},
		AspectRatios:      videoViduAspectRatios,
		DefaultResolution: VideoResolution720P,
		MinSeconds:        3, MaxSeconds: 16, MaxRefImages: 15, MaxRefAudios: 3, AudioNeedsVisual: true,
	},
	VideoModelMinimaxH3Max: {Resolutions: []string{VideoResolution480P, VideoResolution768P, VideoResolution1080P}, AspectRatios: videoSeedanceAspectRatios, DefaultResolution: VideoResolution768P, MinSeconds: 5, MaxSeconds: 15, MaxRefImages: 9, MaxRefVideos: 3, MaxRefAudios: 3, MaxRefVideoSeconds: 15, MaxRefVideoTotalSeconds: 15, AudioNeedsVisual: true},
	VideoModelMinimaxH3:    {Resolutions: []string{VideoResolution768P, VideoResolution2K}, AspectRatios: videoSeedanceAspectRatios, DefaultResolution: VideoResolution2K, MinSeconds: 4, MaxSeconds: 15, MaxRefImages: 9, MaxRefVideos: 3, MaxRefAudios: 3, MaxRefVideoSeconds: 15, MaxRefVideoTotalSeconds: 15, AudioNeedsVisual: true},
	VideoModelSeedance20: {
		Resolutions:             []string{VideoResolution480P, VideoResolution720P, VideoResolution1080P, VideoResolution4K},
		AspectRatios:            videoSeedanceAspectRatios,
		DefaultResolution:       VideoResolution720P,
		MinSeconds:              videoMinDurationSeconds,
		MaxSeconds:              videoMaxDurationSeconds,
		MaxRefImages:            9,
		MaxRefVideos:            3,
		MaxRefAudios:            3,
		MaxRefVideoSeconds:      videoMaxDurationSeconds,
		MaxRefVideoTotalSeconds: videoMaxReferenceVideoTotal,
		AudioNeedsVisual:        true,
	},
	VideoModelSeedance20Fast: {
		Resolutions:             []string{VideoResolution480P, VideoResolution720P},
		AspectRatios:            videoSeedanceAspectRatios,
		DefaultResolution:       VideoResolution720P,
		MinSeconds:              videoMinDurationSeconds,
		MaxSeconds:              videoMaxDurationSeconds,
		MaxRefImages:            9,
		MaxRefVideos:            3,
		MaxRefAudios:            3,
		MaxRefVideoSeconds:      videoMaxDurationSeconds,
		MaxRefVideoTotalSeconds: videoMaxReferenceVideoTotal,
		AudioNeedsVisual:        true,
	},
	// The Mini documentation does not list separate duration/reference limits;
	// use the 2.0 family limits, with optional narrower account restrictions.
	VideoModelSeedance20Mini: {
		Resolutions:             []string{VideoResolution480P, VideoResolution720P},
		AspectRatios:            videoSeedanceAspectRatios,
		DefaultResolution:       VideoResolution720P,
		MinSeconds:              videoMinDurationSeconds,
		MaxSeconds:              videoMaxDurationSeconds,
		MaxRefImages:            9,
		MaxRefVideos:            3,
		MaxRefAudios:            3,
		MaxRefVideoSeconds:      videoMaxDurationSeconds,
		MaxRefVideoTotalSeconds: videoMaxReferenceVideoTotal,
		AudioNeedsVisual:        true,
	},
	VideoModelSeedance25: {
		Resolutions:             []string{VideoResolution480P, VideoResolution720P, VideoResolution1080P, VideoResolution4K},
		AspectRatios:            videoSeedanceAspectRatios,
		DefaultResolution:       VideoResolution720P,
		AutoDurationSeconds:     5,
		MinSeconds:              videoMinDurationSeconds,
		MaxSeconds:              videoSeedance25MaxDuration,
		MaxRefImages:            30,
		MaxRefVideos:            10,
		MaxRefAudios:            10,
		MaxRefTotal:             videoSeedance25MaxReferences,
		MaxRefVideoSeconds:      videoSeedance25MaxDuration,
		MaxRefVideoTotalSeconds: videoSeedance25MaxDuration,
		// 2.5 与 2.0 系列同规则：参考音频必须搭配至少一张图或一段视频。
		AudioNeedsVisual: true,
	},
	VideoModelSeedance25Flash: {
		Resolutions: []string{VideoResolution480P, VideoResolution720P}, AspectRatios: videoSeedanceAspectRatios, DefaultResolution: VideoResolution720P,
		MinSeconds: videoMinDurationSeconds, MaxSeconds: videoSeedance25MaxDuration, AutoDurationSeconds: 5,
		MaxRefImages: 10, MaxRefVideos: 5, MaxRefAudios: 5, MaxRefTotal: 20,
		MaxRefVideoSeconds: videoSeedance25MaxDuration, MaxRefVideoTotalSeconds: videoSeedance25MaxDuration,
	},
	// seedance-2.6（经 maitoken 接入，上游默认 sdj-2.6）：720p/1080p/4K、4–30 整数秒
	// （不支持 -1）、六种固定画幅（不支持 adaptive/auto）；参考图 ≤30、视频 ≤10、
	// 音频 ≤10（合计 ≤50），参考视频单段 2–30 秒且总时长 ≤30 秒，音频须搭配视觉素材。
	VideoModelSeedance26: {
		Resolutions:             []string{VideoResolution720P, VideoResolution1080P, VideoResolution4K},
		AspectRatios:            videoSeedanceAspectRatios,
		DefaultResolution:       VideoResolution720P,
		AutoDurationSeconds:     0,
		MinSeconds:              videoMinDurationSeconds,
		MaxSeconds:              videoSeedance25MaxDuration,
		MaxRefImages:            30,
		MaxRefVideos:            10,
		MaxRefAudios:            10,
		MaxRefTotal:             videoSeedance25MaxReferences,
		MinRefVideoSeconds:      2,
		MaxRefVideoSeconds:      videoSeedance25MaxDuration,
		MaxRefVideoTotalSeconds: videoSeedance25MaxDuration,
		AudioNeedsVisual:        true,
	},
	// seedance-2.6-flash（经 maitoken 接入，上游默认 sdj-2.6-flash）：720p/1080p、
	// 4–30 整数秒（不支持 -1）、六种固定画幅（不支持 adaptive/auto）；参考图 ≤10、
	// 视频 ≤5、音频 ≤5（合计 ≤20），参考视频单段 2–30 秒且总时长 ≤30 秒，音频须搭配视觉素材。
	VideoModelSeedance26Flash: {
		Resolutions:             []string{VideoResolution720P, VideoResolution1080P},
		AspectRatios:            videoSeedanceAspectRatios,
		DefaultResolution:       VideoResolution720P,
		AutoDurationSeconds:     0,
		MinSeconds:              videoMinDurationSeconds,
		MaxSeconds:              videoSeedance25MaxDuration,
		MaxRefImages:            10,
		MaxRefVideos:            5,
		MaxRefAudios:            5,
		MaxRefTotal:             20,
		MinRefVideoSeconds:      2,
		MaxRefVideoSeconds:      videoSeedance25MaxDuration,
		MaxRefVideoTotalSeconds: videoSeedance25MaxDuration,
		AudioNeedsVisual:        true,
	},
	// grok-imagine-video-1.5（mikuapi，上游名 grok-imagine-video-1.5-preview）：时长 1-15 秒，清晰度 480p/720p/
	// 1080p；参考素材只有图片（参考图模式实测 7 张），没有尾帧语义。上游差异
	// （创建端点、首帧模式互斥、画幅拉伸等）全部由 mikuapi 适配器吸收，下游
	// 协议不变。
	VideoModelGrokImagineVideo15: {
		Resolutions:       []string{VideoResolution480P, VideoResolution720P, VideoResolution1080P},
		AspectRatios:      videoGrokAspectRatios,
		DefaultResolution: VideoResolution720P,
		MinSeconds:        1,
		MaxSeconds:        videoMaxDurationSeconds,
		MaxRefImages:      7,
		AudioNeedsVisual:  true,
	},
	// kling-v3-omni（mikuapi 可灵，上游名 kling-video-v3-omni）：时长 3-15 秒，清晰度 720p/1080p/4K，
	// 参考图至多 7 张，没有尾帧语义（首尾帧插值是 kling-video-v3 的能力，omni
	// 只做参考图）。画幅只有 16:9/9:16/1:1，由 mikuapi 适配器的渠道闸门收紧。
	VideoModelKlingV3Omni: {
		Resolutions:       []string{VideoResolution720P, VideoResolution1080P, VideoResolution4K},
		AspectRatios:      videoKlingV3AspectRatios,
		DefaultResolution: VideoResolution720P,
		MinSeconds:        3,
		MaxSeconds:        videoMaxDurationSeconds,
		MaxRefImages:      7,
		AudioNeedsVisual:  true,
	},
	VideoModelKlingV4: {
		Resolutions:             []string{VideoResolution720P, VideoResolution1080P},
		AspectRatios:            videoKlingV4AspectRatios,
		DefaultResolution:       VideoResolution720P,
		MinSeconds:              3,
		MaxSeconds:              30,
		MaxRefImages:            10,
		MaxRefVideos:            5,
		MaxRefAudios:            3,
		MaxRefTotal:             15,
		MinRefVideoSeconds:      3,
		MaxRefVideoSeconds:      30,
		MaxRefVideoTotalSeconds: 30,
		MaxRefVideoBytes:        300_000_000,
		AudioNeedsVisual:        true,
	},
}

// videoDefaultModelSpec mirrors the limits that applied to every non-2.5 model
// before videoModelSpecs existed. It keeps agent groups, whose model catalog is
// account-defined, on exactly the validation they had before.
var videoDefaultModelSpec = videoModelSpec{
	AspectRatios:            videoSeedanceAspectRatios,
	DefaultResolution:       VideoResolution720P,
	MinSeconds:              videoMinDurationSeconds,
	MaxSeconds:              videoMaxDurationSeconds,
	MaxRefImages:            9,
	MaxRefVideos:            3,
	MaxRefAudios:            3,
	MaxRefVideoSeconds:      videoMaxDurationSeconds,
	MaxRefVideoTotalSeconds: videoMaxReferenceVideoTotal,
	AudioNeedsVisual:        true,
}

// videoSpecForModel returns the model's row, or the legacy defaults for models
// the gateway does not know about. The bool reports whether the model is one of
// the built-in ones.
func videoSpecForModel(model string) (videoModelSpec, bool) {
	spec, ok := videoModelSpecs[strings.TrimSpace(model)]
	if !ok {
		return videoDefaultModelSpec, false
	}
	return spec, true
}

// VideoReferenceMaxBytes is the model's per-reference-video download/upload limit.
func VideoReferenceMaxBytes(model string) int64 {
	spec, _ := videoSpecForModel(model)
	if spec.MaxRefVideoBytes > 0 {
		return spec.MaxRefVideoBytes
	}
	return 200 << 20
}

func IsSupportedVideoModel(model string) bool {
	_, ok := videoModelSpecs[strings.TrimSpace(model)]
	return ok
}

// SupportedVideoModels 是本仓库对外提供的视频模型清单：Seedance 2.0/2.5/2.6 全系 +
// Grok Imagine / 可灵 / MiniMax H3 / Vidu / Magi-2 / HappyWan。
// 新增可对外提供的模型时必须同时改这里和 videoModelSpecs，否则分组候选模型不会包含它。
func SupportedVideoModels() []string {
	return []string{
		VideoModelSeedance20,
		VideoModelSeedance20Fast,
		VideoModelSeedance20Mini,
		VideoModelSeedance25,
		VideoModelSeedance25Flash,
		VideoModelSeedance26,
		VideoModelSeedance26Flash,
		VideoModelGrokImagineVideo15,
		VideoModelKlingV3Omni,
		VideoModelKlingV4,
		VideoModelMinimaxH3,
		VideoModelMinimaxH3Max,
		VideoModelViduQ4Preview,
		VideoModelMagi2,
		VideoModelHappyWan,
	}
}

// SupportedVideoResolutions returns a copy of the model's allow-list so callers
// cannot mutate the shared spec table.
func SupportedVideoResolutions(model string) []string {
	spec, ok := videoSpecForModel(model)
	if !ok {
		return nil
	}
	return append([]string(nil), spec.Resolutions...)
}

// SupportedVideoAspectRatios returns a copy of the concrete composition ratios
// supported by the model, falling back to the default ratio set for custom
// account-mapped video models.
func SupportedVideoAspectRatios(model string) []string {
	spec, _ := videoSpecForModel(model)
	return append([]string(nil), spec.AspectRatios...)
}

// SupportedVideoDurations returns every integer duration (seconds) the model
// accepts. The bounds come from the same spec that validates create requests,
// so the advertised catalog can never drift from what the gateway enforces:
// the seedance-2.0 family accepts 4-15s, seedance-2.5 accepts 4-30s.
func SupportedVideoDurations(model string) []int {
	spec, _ := videoSpecForModel(model)
	if spec.MaxSeconds < spec.MinSeconds {
		return nil
	}
	durations := make([]int, 0, spec.MaxSeconds-spec.MinSeconds+1)
	for seconds := spec.MinSeconds; seconds <= spec.MaxSeconds; seconds++ {
		durations = append(durations, seconds)
	}
	return durations
}

// SupportsAudioOnlyReference reports whether a reference-to-video request may
// consist solely of reference audio. Audio on its own has nothing to animate,
// so every current model sets AudioNeedsVisual and rejects it; the catalog still
// declares the verdict explicitly for each model instead of leaving clients to
// infer it from an absent field.
func SupportsAudioOnlyReference(model string) bool {
	spec, _ := videoSpecForModel(model)
	return !spec.AudioNeedsVisual
}

func IsSupportedVideoResolution(model, resolution string) bool {
	spec, ok := videoSpecForModel(model)
	if !ok {
		return false
	}
	resolution = strings.TrimSpace(resolution)
	for _, allowed := range spec.Resolutions {
		if allowed == resolution {
			return true
		}
	}
	return false
}

var (
	ErrVideoTaskNotFound        = infraerrors.NotFound("VIDEO_TASK_NOT_FOUND", "Video task not found")
	ErrVideoPricingRuleNotFound = infraerrors.BadRequest("video_pricing_rule_not_found", "Video pricing rule is not configured")
	ErrVideoInvalidRequest      = infraerrors.BadRequest("invalid_video_request", "Invalid video request")
	ErrVideoAccountNotFound     = infraerrors.ServiceUnavailable("video_service_unavailable", "Video service is temporarily unavailable. Please retry later.")
)

type VideoGroupPricingRule struct {
	VideoChannelID           string    `json:"video_channel_id"`
	BillingUnit              string    `json:"billing_unit"`
	CreditsPerRequest        float64   `json:"credits_per_request"`
	FreeInputImages          *int      `json:"free_input_images,omitempty"`
	CreditsPerInputImage     float64   `json:"credits_per_input_image"`
	ID                       int64     `json:"id"`
	GroupID                  int64     `json:"group_id"`
	ModelCode                string    `json:"model_code"`
	Resolution               string    `json:"resolution"`
	CreditsPerSecond         float64   `json:"credits_per_second"`
	ReferenceVideoMultiplier float64   `json:"reference_video_multiplier"`
	Enabled                  bool      `json:"enabled"`
	CreatedAt                time.Time `json:"created_at"`
	UpdatedAt                time.Time `json:"updated_at"`
}

type VideoTask struct {
	VideoChannelID           string  `json:"video_channel_id"`
	BillingUnit              string  `json:"billing_unit"`
	UnitPrice                float64 `json:"unit_price"`
	ID                       int64
	PublicID                 string
	RequestID                *string
	UserID                   int64
	APIKeyID                 int64
	GroupID                  int64
	AccountID                int64
	Model                    string
	UpstreamModel            string
	Resolution               string
	DurationSeconds          int
	ReferenceDurationSeconds int
	BillableSeconds          int
	CostPerSecond            float64
	TotalCost                float64
	ActualCost               float64
	Status                   string
	UpstreamTaskID           *string
	RequestJSON              map[string]any
	UpstreamResponseJSON     map[string]any
	ErrorJSON                map[string]any
	ResultVideoURL           *string
	CreatedAt                time.Time
	UpdatedAt                time.Time
	CompletedAt              *time.Time
	BilledAt                 *time.Time
	RefundedAt               *time.Time
}

type VideoClientError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type VideoCreateRequest struct {
	ExpectedUnitPrice   *float64       `json:"expected_unit_price,omitempty"`
	ExpectedBillingUnit string         `json:"expected_billing_unit,omitempty"`
	VideoChannelID      string         `json:"video_channel_id"`
	Model               string         `json:"model"`
	Prompt              string         `json:"prompt"`
	Content             []VideoContent `json:"content"`
	Ratio               string         `json:"ratio"`
	AspectRatio         string         `json:"aspect_ratio"`
	AspectRatioCamel    string         `json:"aspectRatio"`
	Duration            float64        `json:"duration"`
	Resolution          string         `json:"resolution"`
	GenerateAudio       *bool          `json:"generate_audio"`
	SafetyIdentifier    string         `json:"safety_identifier"`
	AbilityCode         string         `json:"ability_code"`
	Raw                 map[string]any `json:"-"`
}

type VideoContent struct {
	DraftTask map[string]any   `json:"draft_task,omitempty"`
	Type      string           `json:"type"`
	Text      string           `json:"text"`
	ImageURL  *VideoContentURL `json:"image_url"`
	VideoURL  *VideoContentURL `json:"video_url"`
	AudioURL  *VideoContentURL `json:"audio_url"`
	Role      string           `json:"role"`
	// SubjectType 目前由网关强制覆盖（参考图/视频统一声明 person），不跟随下游。
	SubjectType string `json:"subject_type,omitempty"`
	// DurationSeconds 是平台用 ffprobe 探测出的参考视频时长，参与参考时长计费。
	// 下游传进来的同名字段会在素材转存阶段被丢弃，不会被采信。
	DurationSeconds *float64       `json:"duration_seconds,omitempty"`
	Extra           map[string]any `json:"-"`
}

type VideoContentURL struct {
	URL string `json:"url"`
}

type VideoCreateInput struct {
	APIKey              *APIKey
	Subscription        *UserSubscription
	Request             *VideoCreateRequest
	RawBody             []byte
	IdempotencyKey      string
	IdempotencyReplayed bool
	RequestID           string
	RequestPayloadHash  string
	UserAgent           string
	IPAddress           string
	InboundEndpoint     string
	UpstreamEndpoint    string
	ResultPublicBaseURL string
}

type VideoResponse struct {
	VideoChannelID string            `json:"video_channel_id"`
	ID             string            `json:"id"`
	Object         string            `json:"object"`
	Model          string            `json:"model"`
	Status         string            `json:"status"`
	VideoURL       *string           `json:"video_url,omitempty"`
	Error          *VideoClientError `json:"error,omitempty"`
	RefundStatus   string            `json:"refund_status"`
	CreatedAt      int64             `json:"created_at"`
	CompletedAt    *int64            `json:"completed_at,omitempty"`
}

type VideoCostEstimate struct {
	VideoChannelID           string    `json:"video_channel_id"`
	BillingUnit              string    `json:"billing_unit"`
	UnitPrice                float64   `json:"unit_price"`
	InputImages              int       `json:"input_images"`
	BillableInputImages      int       `json:"billable_input_images"`
	FreeInputImages          int       `json:"free_input_images"`
	CreditsPerInputImage     float64   `json:"credits_per_input_image"`
	InputImageCost           float64   `json:"input_image_cost"`
	Model                    string    `json:"model"`
	Resolution               string    `json:"resolution"`
	AbilityCode              string    `json:"ability_code"`
	Count                    int       `json:"count"`
	GeneratedSeconds         int       `json:"generated_seconds"`
	ReferenceVideoSeconds    int       `json:"reference_video_seconds"`
	BillableSeconds          int       `json:"billable_seconds"`
	CreditsPerSecond         float64   `json:"credits_per_second"`
	ReferenceVideoMultiplier float64   `json:"reference_video_multiplier"`
	RateMultiplier           float64   `json:"rate_multiplier"`
	TotalCost                float64   `json:"total_cost"`
	ActualCost               float64   `json:"actual_cost"`
	PricingRuleUpdatedAt     time.Time `json:"pricing_rule_updated_at"`
}

type VideoTaskUpdateInput struct {
	PublicID string
	Status   string
	Error    *VideoClientError
}

type VideoTaskLifecycleInput struct {
	MediaAuditInput     MediaAuditInput
	MediaAuditPassed    bool
	PublicID            string
	Account             *Account
	APIKey              *APIKey
	Subscription        *UserSubscription
	UpstreamBody        map[string]any
	RequestPayloadHash  string
	UserAgent           string
	IPAddress           string
	InboundEndpoint     string
	UpstreamEndpoint    string
	ResultPublicBaseURL string
	// 媒体故障转移用：创建或生成失败时按这些信息排除已失败账号重选下一个
	// 满足能力要求的上游。Normalized 为 nil 时（如测试直构的 input）不切换。
	GroupID    int64
	AgentGroup bool
	Normalized *normalizedVideoRequest
}

type VideoTaskCreateInput struct {
	VideoChannelID           string  `json:"video_channel_id"`
	BillingUnit              string  `json:"billing_unit"`
	UnitPrice                float64 `json:"unit_price"`
	PublicID                 string
	RequestID                *string
	UserID                   int64
	APIKeyID                 int64
	GroupID                  int64
	AccountID                int64
	Model                    string
	UpstreamModel            string
	Resolution               string
	DurationSeconds          int
	ReferenceDurationSeconds int
	BillableSeconds          int
	CostPerSecond            float64
	TotalCost                float64
	ActualCost               float64
	Status                   string
	UpstreamTaskID           *string
}

type VideoTaskUpdate struct {
	UpstreamResponseJSON map[string]any
	Status               *string
	UpstreamTaskID       *string
	ErrorJSON            map[string]any
	ResultVideoURL       *string
	CompletedAt          *time.Time
	BilledAt             *time.Time
	RefundedAt           *time.Time
	// 媒体故障转移切换上游时修正任务归属。
	AccountID     *int64
	UpstreamModel *string
}

type VideoTaskRepository interface {
	Create(ctx context.Context, input *VideoTaskCreateInput) (*VideoTask, error)
	GetByPublicID(ctx context.Context, publicID string) (*VideoTask, error)
	UpdateByPublicID(ctx context.Context, publicID string, update VideoTaskUpdate) (*VideoTask, error)
	MarkProcessingByPublicID(ctx context.Context, publicID string, upstreamTaskID string) (*VideoTask, bool, error)
	TransitionTerminalByPublicID(ctx context.Context, publicID string, update VideoTaskUpdate) (*VideoTask, bool, error)
	MarkBilled(ctx context.Context, publicID string, billedAt time.Time) (bool, error)
	MarkRefunded(ctx context.Context, publicID string, refundedAt time.Time) (bool, error)
}

type VideoGroupPricingRuleRepository interface {
	ListByGroupID(ctx context.Context, groupID int64) ([]VideoGroupPricingRule, error)
	ReplaceForGroup(ctx context.Context, groupID int64, rules []VideoGroupPricingRule) error
	GetEnabledRule(ctx context.Context, groupID int64, modelCode string, resolution string) (*VideoGroupPricingRule, error)
}

type VideoAccountRepository interface {
	GetByID(ctx context.Context, id int64) (*Account, error)
	ListSchedulableByGroupIDAndPlatform(ctx context.Context, groupID int64, platform string) ([]Account, error)
	SetError(ctx context.Context, id int64, errorMsg string) error
	SetRateLimited(ctx context.Context, id int64, resetAt time.Time) error
	SetTempUnschedulable(ctx context.Context, id int64, until time.Time, reason string) error
	IncrementQuotaUsed(ctx context.Context, id int64, amount float64) error
	// UpdateLastUsed 记录账号最近一次被选中。selectAccountForRequest 的"同优先级
	// 轮转"完全依赖 last_used_at：缺了这个写入，所有候选的时间戳都是空的，排序会
	// 一路落到 id 升序，同优先级的其他账号永远分不到流量。
	UpdateLastUsed(ctx context.Context, id int64) error
}
