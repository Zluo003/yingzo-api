package service

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

// maitoken（api.mai-token.com）视频适配器：接入阿里百炼 HappyWan 视频生成协议。
// 共享文件只保留一行式接线（videoProviderAdapterForAccount / videoProviderAdapterByName、
// supportedVideoProviders、videoAccountProvider、videoAccountDefaultDuration、
// videoProviderNeedsRequestCompatibility）。
//
// 上游文档（MaiToken 视频生成 API - happywan）：
//   - 统一异步接口：POST /v1/videos 创建，GET /v1/videos/{task_id} 轮询；
//   - 默认公开模型名：happywan（可通过账号 model_mapping 覆写）；
//   - 参数约束：resolution 支持 480p / 720p / 1080p；duration 为 4–45 整数秒
//     （不支持 -1 自动时长）；ratio 支持 21:9 / 16:9 / 4:3 / 1:1 / 3:4 / 9:16，
//     携带参考视频时额外支持 adaptive；
//   - 推荐 content 数组格式：text（必填，≤20,000 字符）、image_url（first_frame /
//     last_frame / reference_image，首尾帧不可与参考素材混传，参考图 ≤50）、
//     video_url（reference_video，≤10）、audio_url（reference_audio，≤10，必须搭配图或视频）；
//   - 支持扩展参数 omni_reference_task_type（auto / reference / edit / extend；
//     edit/extend 需携带参考视频且 duration 仍传 4–45 整数）、generate_audio、seed、watermark；
//   - 不支持 draft / draft_task / return_last_frame / tools；
//   - 成片地址位于顶层 video_url（镜像于 metadata.url），为平台 CDN 公开直链，回捞不附带上游 Key。
const (
	videoProviderMaitoken = "maitoken"

	videoDefaultMaitokenBaseURL = "https://api.mai-token.com"

	videoMaitokenHappyWanModel = "happywan"

	videoMaitokenMinDurationSeconds = 4
	videoMaitokenMaxDurationSeconds = 45
	videoMaitokenMaxPromptRunes     = 20000

	videoMaitokenPollInterval               = 5 * time.Second
	videoMaitokenPollMaxConsecutiveFailures = 12
)

type maitokenVideoProviderAdapter struct{}

func (m maitokenVideoProviderAdapter) Provider() string {
	return videoProviderMaitoken
}

func (m maitokenVideoProviderAdapter) DefaultBaseURL() string {
	return videoDefaultMaitokenBaseURL
}

func (m maitokenVideoProviderAdapter) DefaultAPIPath() string {
	return videoDefaultAPIPath
}

func (m maitokenVideoProviderAdapter) Compatible(model, resolution string) bool {
	return strings.TrimSpace(model) == VideoModelHappyWan &&
		IsSupportedVideoResolution(VideoModelHappyWan, resolution)
}

func (m maitokenVideoProviderAdapter) CompatibleRequest(r *normalizedVideoRequest) bool {
	if r == nil || !m.Compatible(r.Model, r.Resolution) {
		return false
	}
	prompt := strings.TrimSpace(r.Prompt)
	if prompt == "" || utf8.RuneCountInString(prompt) > videoMaitokenMaxPromptRunes {
		return false
	}
	if r.RequestedDuration == -1 ||
		r.GeneratedSeconds < videoMaitokenMinDurationSeconds ||
		r.GeneratedSeconds > videoMaitokenMaxDurationSeconds {
		return false
	}
	stats := inspectVideoContent(r.Content)
	spec, _ := videoSpecForModel(VideoModelHappyWan)
	if stats.ImageCount > spec.MaxRefImages ||
		stats.VideoCount > spec.MaxRefVideos ||
		stats.AudioCount > spec.MaxRefAudios ||
		(spec.MaxRefTotal > 0 && stats.ImageCount+stats.VideoCount+stats.AudioCount > spec.MaxRefTotal) {
		return false
	}
	if stats.FirstFrameCount > 1 || stats.LastFrameCount > 1 ||
		(stats.LastFrameCount > 0 && stats.FirstFrameCount == 0) {
		return false
	}
	frames := stats.FirstFrameCount + stats.LastFrameCount
	if frames > 0 && (stats.ImageCount != frames || stats.VideoCount > 0 || stats.AudioCount > 0) {
		return false
	}
	if stats.AudioCount > 0 && stats.ImageCount+stats.VideoCount == 0 {
		return false
	}
	if r.RatioProvided {
		ratio := strings.ToLower(strings.TrimSpace(r.Ratio))
		adaptiveAllowed := ratio == "adaptive" && stats.VideoCount > 0
		if !videoRatioInList(spec.AspectRatios, ratio) && !adaptiveAllowed {
			return false
		}
	}
	for _, item := range r.Content {
		switch item.Type {
		case "text":
		case "image_url":
			if item.ImageURL == nil {
				return false
			}
			u := strings.TrimSpace(item.ImageURL.URL)
			if u == "" || IsSeedanceAssetReference(u) {
				return false
			}
			switch item.Role {
			case "first_frame", "last_frame", "reference_image":
			default:
				return false
			}
		case "video_url":
			if item.VideoURL == nil {
				return false
			}
			u := strings.TrimSpace(item.VideoURL.URL)
			if u == "" || IsSeedanceAssetReference(u) {
				return false
			}
			if item.Role != "" && item.Role != "reference_video" {
				return false
			}
		case "audio_url":
			if item.AudioURL == nil {
				return false
			}
			u := strings.TrimSpace(item.AudioURL.URL)
			if u == "" || IsSeedanceAssetReference(u) {
				return false
			}
			if item.Role != "" && item.Role != "reference_audio" {
				return false
			}
		default:
			return false
		}
	}
	for _, unsupported := range []string{"draft", "return_last_frame", "tools"} {
		if _, exists := r.Raw[unsupported]; exists {
			return false
		}
	}
	if value, exists := r.Raw["omni_reference_task_type"]; exists {
		mode, ok := value.(string)
		if !ok {
			return false
		}
		switch strings.TrimSpace(mode) {
		case "auto", "reference":
		case "edit", "extend":
			if stats.VideoCount == 0 {
				return false
			}
		default:
			return false
		}
	}
	if value, exists := r.Raw["seed"]; exists && !isValidVideoIntegerOption(value) {
		return false
	}
	if value, exists := r.Raw["watermark"]; exists {
		if _, ok := value.(bool); !ok {
			return false
		}
	}
	return true
}

func (m maitokenVideoProviderAdapter) UpstreamModel(account *Account, r *normalizedVideoRequest) string {
	if r == nil || !m.Compatible(r.Model, r.Resolution) {
		return ""
	}
	if mapped := resolvedMappedVideoModel(account, r.Model); mapped != "" {
		return mapped
	}
	return videoMaitokenHappyWanModel
}

func (m maitokenVideoProviderAdapter) BuildCreateBody(r *normalizedVideoRequest, upstreamModel string) map[string]any {
	if r == nil {
		return nil
	}
	content := make([]map[string]any, 0, len(r.Content)+1)
	hasText := false
	for _, item := range r.Content {
		switch item.Type {
		case "text":
			if strings.TrimSpace(item.Text) == "" {
				continue
			}
			content = append(content, map[string]any{
				"type": "text",
				"text": strings.TrimSpace(item.Text),
			})
			hasText = true
		case "image_url":
			if item.ImageURL == nil || strings.TrimSpace(item.ImageURL.URL) == "" {
				continue
			}
			content = append(content, map[string]any{
				"type":      "image_url",
				"role":      item.Role,
				"image_url": map[string]any{"url": strings.TrimSpace(item.ImageURL.URL)},
			})
		case "video_url":
			if item.VideoURL == nil || strings.TrimSpace(item.VideoURL.URL) == "" {
				continue
			}
			role := item.Role
			if role == "" {
				role = "reference_video"
			}
			content = append(content, map[string]any{
				"type":      "video_url",
				"role":      role,
				"video_url": map[string]any{"url": strings.TrimSpace(item.VideoURL.URL)},
			})
		case "audio_url":
			if item.AudioURL == nil || strings.TrimSpace(item.AudioURL.URL) == "" {
				continue
			}
			role := item.Role
			if role == "" {
				role = "reference_audio"
			}
			content = append(content, map[string]any{
				"type":      "audio_url",
				"role":      role,
				"audio_url": map[string]any{"url": strings.TrimSpace(item.AudioURL.URL)},
			})
		}
	}
	if !hasText {
		content = append([]map[string]any{{"type": "text", "text": r.Prompt}}, content...)
	}
	body := map[string]any{
		"model":      upstreamModel,
		"content":    content,
		"resolution": strings.ToLower(strings.TrimSpace(r.Resolution)),
		"duration":   r.GeneratedSeconds,
	}
	if r.RatioProvided {
		body["ratio"] = strings.ToLower(strings.TrimSpace(r.Ratio))
	}
	if r.GenerateAudio != nil {
		body["generate_audio"] = *r.GenerateAudio
	}
	if mode, ok := r.Raw["omni_reference_task_type"].(string); ok {
		if trimmed := strings.TrimSpace(mode); trimmed != "" {
			body["omni_reference_task_type"] = trimmed
		}
	}
	for _, field := range []string{"seed", "watermark"} {
		if value, provided := r.Raw[field]; provided {
			body[field] = value
		}
	}
	return body
}

// ResultURL 优先读取 MaiToken 持久 CDN 链接（顶层 video_url 或 metadata.url），
// 避免误读短效原始链接 jm_video_url；缺失时回落通用解析。
func (m maitokenVideoProviderAdapter) ResultURL(_ string, _ string, payload map[string]any) string {
	if videoURL := strings.TrimSpace(stringFromMap(payload, "video_url")); videoURL != "" {
		return videoURL
	}
	if metadata, ok := mapFromAny(payload["metadata"]); ok {
		if metadataURL := strings.TrimSpace(stringFromMap(metadata, "url")); metadataURL != "" {
			return metadataURL
		}
	}
	return ""
}

// ResultAuthorization 返回空串：MaiToken 成片位于全球加速 CDN 公开直链，不得附带上游 API Key。
func (m maitokenVideoProviderAdapter) ResultAuthorization(*Account, string) string {
	return ""
}

// CreateEndpoint 保持默认 /v1/videos 端点不变。
func (m maitokenVideoProviderAdapter) CreateEndpoint(endpoint, _ string) string {
	return endpoint
}

func (m maitokenVideoProviderAdapter) PollMaxConsecutiveFailures() int {
	return videoMaitokenPollMaxConsecutiveFailures
}

// isMaitokenHappyWanOmniReference 判断请求是否仅为 HappyWan 携带了
// omni_reference_task_type（不含 Seedance 专属的 draft / draft_task / asset://），
// 允许调度器将其路由到 maitoken 适配器。
func isMaitokenHappyWanOmniReference(r *normalizedVideoRequest) bool {
	if r == nil || r.Model != VideoModelHappyWan {
		return false
	}
	if _, hasDraft := r.Raw["draft"]; hasDraft {
		return false
	}
	for _, item := range r.Content {
		if item.Type == "draft_task" {
			return false
		}
		for _, ref := range []*VideoContentURL{item.ImageURL, item.VideoURL, item.AudioURL} {
			if ref != nil && IsSeedanceAssetReference(strings.TrimSpace(ref.URL)) {
				return false
			}
		}
	}
	_, hasMode := r.Raw["omni_reference_task_type"]
	return hasMode
}

// validateHappyWanVideoOptions 校验 HappyWan 扩展选项（seed / watermark / omni_reference_task_type）
// 的字段类型与模式约束。
func validateHappyWanVideoOptions(req *VideoCreateRequest) error {
	if req == nil || strings.TrimSpace(req.Model) != VideoModelHappyWan || req.Raw == nil {
		return nil
	}
	bad := func(msg string) error {
		return videoBadRequest("invalid_video_options", msg)
	}
	if value, ok := req.Raw["seed"]; ok && !isValidVideoIntegerOption(value) {
		return bad("Invalid happywan seed option")
	}
	if value, ok := req.Raw["watermark"]; ok {
		if _, valid := value.(bool); !valid {
			return bad("Invalid happywan watermark option")
		}
	}
	if value, ok := req.Raw["omni_reference_task_type"]; ok {
		mode, valid := value.(string)
		if !valid {
			return bad("Invalid happywan omni_reference_task_type option")
		}
		switch strings.TrimSpace(mode) {
		case "auto", "reference":
		case "edit", "extend":
			if inspectVideoContent(normalizeVideoContent(req.Content)).VideoCount == 0 {
				return bad("happywan edit/extend requires a reference video")
			}
		default:
			return bad("Invalid happywan omni_reference_task_type option")
		}
	}
	return nil
}

func isValidVideoIntegerOption(value any) bool {
	switch v := value.(type) {
	case float64:
		return !math.IsNaN(v) && !math.IsInf(v, 0) && math.Trunc(v) == v
	case int, int64:
		return true
	default:
		return false
	}
}
