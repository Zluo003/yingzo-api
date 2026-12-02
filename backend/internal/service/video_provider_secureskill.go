package service

import (
	"strings"
	"time"
)

// secure-skill（token.secure-skill.com）视频适配器：常量与协议逻辑自包含于本文件，
// 共享文件只保留一行式接线（videoProviderAdapterForAccount / videoProviderAdapterByName、
// supportedVideoProviders、videoAccountProvider、videoAccountDefaultDuration、
// videoProviderNeedsRequestCompatibility）。
//
// 上游文档（magi-2 视频生成 API）开放 magi-2 与 magi-2-times 两个模型，请求字段
// 完全相同。下游只公开 magi-2；账号 model_mapping 可把它指向 magi-2-times。
// 上游要求显式传入 resolution（仅 1080p）、duration（5–30 整数秒）与 ratio
// （16:9、9:16、4:3、3:4、1:1、21:9），任何一项缺省都会被拒绝而不是补默认值，
// 因此创建请求体总是写全这三项。参考素材统一放进 media 数组（图 ≤10、视频 ≤5、
// 音频 ≤5）；首尾帧走顶层 first_frame_url / last_frame_url，且不能与参考素材混用。
// 成片地址是上游图床的公开直链，回捞时不带上游密钥。
const (
	videoProviderSecureSkill = "secureskill"

	// 账号 base_url 留空时使用的文档基础地址；创建、轮询、成片共用 /v1/videos。
	videoDefaultSecureSkillBaseURL = "https://token.secure-skill.com"

	videoSecureSkillMagi2Model = "magi-2"

	// 文档建议每 10 秒轮询一次，进度可能长时间停在 0。1080p 长视频排队较久，
	// 轮询超时放宽到 30 分钟；上游偶发查不到任务或短暂 5xx 时先重试再判失败。
	videoSecureSkillPollInterval               = 10 * time.Second
	videoSecureSkillPollTimeout                = 30 * time.Minute
	videoSecureSkillPollMaxConsecutiveFailures = 12
)

type secureSkillVideoProviderAdapter struct{}

func (s secureSkillVideoProviderAdapter) Provider() string { return videoProviderSecureSkill }

func (s secureSkillVideoProviderAdapter) DefaultBaseURL() string {
	return videoDefaultSecureSkillBaseURL
}

func (s secureSkillVideoProviderAdapter) DefaultAPIPath() string { return videoDefaultAPIPath }

func (s secureSkillVideoProviderAdapter) Compatible(model, resolution string) bool {
	return strings.TrimSpace(model) == VideoModelMagi2 && IsSupportedVideoResolution(VideoModelMagi2, resolution)
}

func (s secureSkillVideoProviderAdapter) CompatibleRequest(r *normalizedVideoRequest) bool {
	if r == nil || !s.Compatible(r.Model, r.Resolution) {
		return false
	}
	spec, _ := videoSpecForModel(r.Model)
	if r.GeneratedSeconds < spec.MinSeconds || r.GeneratedSeconds > spec.MaxSeconds {
		return false
	}
	if !videoRatioInList(spec.AspectRatios, r.Ratio) {
		return false
	}
	return validateMagi2VideoContent(r.Prompt, inspectVideoContent(r.Content)) == nil
}

func (s secureSkillVideoProviderAdapter) UpstreamModel(account *Account, r *normalizedVideoRequest) string {
	if r == nil || !s.Compatible(r.Model, r.Resolution) {
		return ""
	}
	if mapped := resolvedMappedVideoModel(account, r.Model); mapped != "" {
		return mapped
	}
	return videoSecureSkillMagi2Model
}

func (s secureSkillVideoProviderAdapter) BuildCreateBody(r *normalizedVideoRequest, upstreamModel string) map[string]any {
	if r == nil {
		return nil
	}
	body := map[string]any{
		"model":      upstreamModel,
		"prompt":     r.Prompt,
		"resolution": strings.ToLower(r.Resolution),
		"duration":   r.GeneratedSeconds,
		"ratio":      r.Ratio,
	}
	media := make([]map[string]any, 0, len(r.Content))
	for _, item := range r.Content {
		var ref *VideoContentURL
		mediaType := ""
		switch item.Type {
		case "image_url":
			ref = item.ImageURL
			switch item.Role {
			case "first_frame":
				if ref != nil {
					body["first_frame_url"] = strings.TrimSpace(ref.URL)
				}
				continue
			case "last_frame":
				if ref != nil {
					body["last_frame_url"] = strings.TrimSpace(ref.URL)
				}
				continue
			}
			mediaType = "reference_image"
		case "video_url":
			ref, mediaType = item.VideoURL, "reference_video"
		case "audio_url":
			ref, mediaType = item.AudioURL, "reference_audio"
		default:
			continue
		}
		if ref == nil || strings.TrimSpace(ref.URL) == "" {
			continue
		}
		media = append(media, map[string]any{"type": mediaType, "url": strings.TrimSpace(ref.URL)})
	}
	if len(media) > 0 {
		body["media"] = media
	}
	return body
}

// ResultURL：查询响应自带 video_url / url，交给通用解析。
func (s secureSkillVideoProviderAdapter) ResultURL(string, string, map[string]any) string { return "" }

// ResultAuthorization：成片是上游图床的公开直链，不能把上游密钥发给图床主机。
func (s secureSkillVideoProviderAdapter) ResultAuthorization(*Account, string) string { return "" }

// CreateEndpoint：创建与轮询共用 /v1/videos。
func (s secureSkillVideoProviderAdapter) CreateEndpoint(endpoint, _ string) string { return endpoint }

func (s secureSkillVideoProviderAdapter) PollMaxConsecutiveFailures() int {
	return videoSecureSkillPollMaxConsecutiveFailures
}

// validateMagi2VideoContent 校验 magi-2 上游会直接拒绝的组合：提示词必填；尾帧
// 必须伴随首帧；首尾帧各一张，且不能与参考图、参考视频、参考音频混用。数量上限
// 由 videoModelSpecs 在参考生视频校验中统一执行。
func validateMagi2VideoContent(prompt string, stats videoContentStats) error {
	if strings.TrimSpace(prompt) == "" {
		return videoBadRequest("invalid_video_prompt", "magi-2 requires a prompt")
	}
	if stats.FirstFrameCount > 1 || stats.LastFrameCount > 1 {
		return videoBadRequest("invalid_video_content", "magi-2 accepts at most one first frame and one last frame")
	}
	if stats.LastFrameCount > 0 && stats.FirstFrameCount == 0 {
		return videoBadRequest("invalid_video_content", "magi-2 last frame requires a first frame")
	}
	frames := stats.FirstFrameCount + stats.LastFrameCount
	if frames > 0 && (stats.ImageCount != frames || stats.VideoCount > 0 || stats.AudioCount > 0) {
		return videoBadRequest("invalid_video_content", "magi-2 first and last frames cannot be combined with reference media")
	}
	return nil
}

// validateMagi2VideoRatio 在参数层拒绝上游不接受的画幅；auto 等哨兵值同样无效。
func validateMagi2VideoRatio(ratio string) error {
	spec, _ := videoSpecForModel(VideoModelMagi2)
	if !videoRatioInList(spec.AspectRatios, ratio) {
		return videoBadRequest("invalid_video_ratio", "Invalid magi-2 video ratio")
	}
	return nil
}

func videoRatioInList(allowed []string, ratio string) bool {
	ratio = strings.TrimSpace(ratio)
	for _, candidate := range allowed {
		if candidate == ratio {
			return true
		}
	}
	return false
}
