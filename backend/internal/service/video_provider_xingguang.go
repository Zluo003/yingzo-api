package service

import (
	"strings"
	"time"
)

// xingguang（xingapi.top）视频适配器：全部常量与逻辑自包含于本文件，共享文件
// 只保留一行式接线（videoProviderAdapterForAccount / videoProviderAdapterByName、
// supportedVideoProviders、videoAccountProvider、videoAccountDefaultDuration、
// videoProviderNeedsRequestCompatibility）。
//
// 上游文档（XingAPI 视频模型对接文档）使用统一 /v1/videos/generations 接口，
// 上游模型名不带分辨率后缀（清晰度走请求体 resolution 字段，与 mikuapi 同形态）：
//   - Seedance 2.0 → seedance2.0-933（另有 seedance2.0-933-2，由账号 model_mapping
//     显式指定，运营可用它给 2.0 建第二条上游）；
//   - Seedance 2.5 → seedance2.5；
//   - HappyWan → happywan（若星光模型广场公开名不同，如优速版 happywan-prime 等，
//     由账号 model_mapping 显式指定）。
//
// seedance-2.0-fast 上游没有对应模型，不接（Compatible 返回 false）。
//
// 接入文生与参考生视频，具体上游模型能力由账号映射决定。Seedance 2.0/2.5 的参考素材
// 是公网图片（至多 10 张，数组顺序对应 @Image1、@Image2）、参考音频（至多 3 条，且必须
// 伴随参考图或参考视频）与参考视频，分辨率暂接 480p/720p。HappyWan 按阿里百炼官方
// 规格放行 480p/720p/1080p、2–45 秒以及图 ≤50 / 视频 ≤10 / 音频 ≤10（合计 ≤70），
// 并透传显式 generate_audio 开关。参考视频不在适配器里写死：账号级
// video_model_capabilities 的 max_reference_videos 可按需收敛（未开放时配 0，开放后
// 调大即可）。画幅按通用六种固定枚举透传，文档中的“常用 16:9、9:16”不是完整白名单。
const (
	videoProviderXingguang = "xingguang"

	// 账号 base_url 留空时使用的文档基础地址。
	videoDefaultXingguangBaseURL = "https://xingapi.top"

	videoXingguangSeedance20Model = "seedance2.0-933"
	videoXingguangSeedance25Model = "seedance2.5"
	videoXingguangHappyWanModel   = "happywan"

	// 创建端点是 /v1/videos/generations（文档公共路径族是 /v1/videos：轮询
	// GET /v1/videos/{id}、成片 GET /v1/videos/{id}/content），因此账号 api_path
	// 必须保持默认 /v1/videos，创建路径在这里追加后缀。
	xingguangCreatePathSuffix  = "/generations"
	xingguangContentPathSuffix = "/content"

	xingguangMaxReferenceImages = 10
	xingguangMaxReferenceAudios = 3

	// 轮询容错与 mikuapi 同窗口：上游异步任务偶发查不到（404）或短暂 5xx，一次
	// 判失败会让已扣费的任务拿不到成片；按 5 秒一轮，12 次约 1 分钟抖动窗口。
	videoXingguangPollInterval               = 5 * time.Second
	videoXingguangPollMaxConsecutiveFailures = 12
)

type xingguangVideoProviderAdapter struct{}

func (x xingguangVideoProviderAdapter) Provider() string {
	return videoProviderXingguang
}

func (x xingguangVideoProviderAdapter) DefaultBaseURL() string {
	return videoDefaultXingguangBaseURL
}

func (x xingguangVideoProviderAdapter) DefaultAPIPath() string {
	return videoDefaultAPIPath
}

// Compatible 接 seedance-2.0、seedance-2.5 与 happywan：
//   - Seedance 2.0 / 2.5 按文档只开放 480p/720p（1080p/4K 交由别的上游）；
//   - HappyWan 按阿里百炼官方规格开放 480p/720p/1080p（账号可经
//     video_model_resolutions 进一步收敛）。
func (x xingguangVideoProviderAdapter) Compatible(model, resolution string) bool {
	resolution = strings.TrimSpace(resolution)
	switch strings.TrimSpace(model) {
	case VideoModelSeedance20, VideoModelSeedance25:
		return strings.EqualFold(resolution, VideoResolution480P) ||
			strings.EqualFold(resolution, VideoResolution720P)
	case VideoModelHappyWan:
		return strings.EqualFold(resolution, VideoResolution480P) ||
			strings.EqualFold(resolution, VideoResolution720P) ||
			strings.EqualFold(resolution, VideoResolution1080P)
	default:
		return false
	}
}

// CompatibleRequest 是 xingguang 的渠道闸门：
//   - 文生与参考生视频；图生（首帧）/ 首尾帧无独立协议字段，不经本适配器伪造；
//   - 时长按模型区分：2.0 系列 4-15 秒、2.5 为 4-30 秒、happywan 为 2-45 秒（与共享
//     规格表一致，上游对超范围时长可能静默夹取导致按 A 时长计费交付 B 时长）；
//   - 画幅按六种固定比例透传（不包含 auto 哨兵）；
//   - 参考素材是图片、音频与视频；音频必须伴随参考图或参考视频。Seedance 上限为图 ≤10 /
//     音频 ≤3；HappyWan 按官方规格放行图 ≤50 / 视频 ≤10 / 音频 ≤10（合计 ≤70），更窄的
//     账号限制由 video_model_capabilities 在调度阶段收敛。
func (x xingguangVideoProviderAdapter) CompatibleRequest(normalized *normalizedVideoRequest) bool {
	if normalized == nil || !x.Compatible(normalized.Model, normalized.Resolution) {
		return false
	}
	minSeconds, maxSeconds := videoMinDurationSeconds, videoMaxDurationSeconds
	switch normalized.Model {
	case VideoModelSeedance25:
		maxSeconds = videoSeedance25MaxDuration
	case VideoModelHappyWan:
		spec, _ := videoSpecForModel(VideoModelHappyWan)
		minSeconds, maxSeconds = spec.MinSeconds, spec.MaxSeconds
	}
	if normalized.GeneratedSeconds < minSeconds || normalized.GeneratedSeconds > maxSeconds {
		return false
	}
	if normalized.RatioProvided && !isXingguangAspectRatio(normalized.Ratio) {
		return false
	}
	stats := inspectVideoContent(normalized.Content)
	if normalized.AbilityCode == videoAbilityTextToVideo {
		return strings.TrimSpace(normalized.Prompt) != "" && stats.ImageCount+stats.VideoCount+stats.AudioCount == 0
	}
	if normalized.AbilityCode != videoAbilityReferenceToVideo {
		return false
	}
	if normalized.Model == VideoModelHappyWan {
		if strings.TrimSpace(normalized.Prompt) == "" {
			return false
		}
		spec, _ := videoSpecForModel(VideoModelHappyWan)
		total := stats.ImageCount + stats.VideoCount + stats.AudioCount
		if stats.ImageCount > spec.MaxRefImages || stats.VideoCount > spec.MaxRefVideos ||
			stats.AudioCount > spec.MaxRefAudios || (spec.MaxRefTotal > 0 && total > spec.MaxRefTotal) {
			return false
		}
	} else if stats.ImageCount > xingguangMaxReferenceImages || stats.AudioCount > xingguangMaxReferenceAudios {
		return false
	}
	// 至少 1 个参考素材，且参考音频必须伴随参考图或参考视频。
	if stats.ImageCount+stats.VideoCount == 0 {
		return false
	}
	return true
}

func (x xingguangVideoProviderAdapter) UpstreamModel(account *Account, normalized *normalizedVideoRequest) string {
	if normalized == nil {
		return ""
	}
	// 账号级模型映射优先（运营显式指定什么就发什么，例如把 seedance-2.0 指到
	// seedance2.0-933-2）。
	if mappedModel := resolvedMappedVideoModel(account, normalized.Model); mappedModel != "" {
		return mappedModel
	}
	if !x.Compatible(normalized.Model, normalized.Resolution) {
		return ""
	}
	return videoXingguangUpstreamModel(normalized.Model)
}

// videoXingguangUpstreamModel 是 xingguang 上游模型名的单一来源：不带分辨率
// 后缀，未接入的模型（seedance-2.0-fast 等）返回空串。
func videoXingguangUpstreamModel(model string) string {
	switch strings.TrimSpace(model) {
	case VideoModelSeedance20:
		return videoXingguangSeedance20Model
	case VideoModelSeedance25:
		return videoXingguangSeedance25Model
	case VideoModelHappyWan:
		return videoXingguangHappyWanModel
	default:
		return ""
	}
}

// BuildCreateBody 组装 xingguang 请求体：只发文档列出的公共字段
// （model / prompt / duration / ratio / resolution / images / videos / audios）。
// videos 字段仅在请求带参考视频时出现：上游当前未开放参考视频，由账号级
// max_reference_videos 收敛为 0，上游开放后调大配置即可，无需改这里。
func (x xingguangVideoProviderAdapter) BuildCreateBody(normalized *normalizedVideoRequest, upstreamModel string) map[string]any {
	if normalized == nil {
		return nil
	}
	body := map[string]any{
		"model":      upstreamModel,
		"prompt":     normalized.Prompt,
		"duration":   normalized.GeneratedSeconds,
		"resolution": strings.ToLower(normalized.Resolution),
	}
	if normalized.RatioProvided {
		body["ratio"] = normalized.Ratio
	}
	if images := xingguangReferenceImages(normalized.Content); len(images) > 0 {
		body["images"] = images
	}
	if videos := xingguangReferenceVideos(normalized.Content); len(videos) > 0 {
		body["videos"] = videos
	}
	if audios := xingguangReferenceAudios(normalized.Content); len(audios) > 0 {
		body["audios"] = audios
	}
	// 文档要求仅在模型明确支持时才发送声音开关：HappyWan 支持原生音视频同出，
	// 下游显式传入 generate_audio 时透传；Seedance 保持不发该字段。
	if normalized.Model == VideoModelHappyWan && normalized.GenerateAudio != nil {
		body["generate_audio"] = *normalized.GenerateAudio
	}
	return body
}

// xingguangReferenceImages 收集参考图公网直链（数组顺序对应上游的 @Image1、
// @Image2）。首尾帧角色不属于参考生视频（渠道闸门已拒绝），能走到这里的图片
// 一律按参考图下发。
func xingguangReferenceImages(content []VideoContent) []string {
	var urls []string
	for _, item := range content {
		if item.Type != "image_url" || item.ImageURL == nil {
			continue
		}
		if rawURL := strings.TrimSpace(item.ImageURL.URL); rawURL != "" {
			urls = append(urls, rawURL)
		}
	}
	return urls
}

// xingguangReferenceVideos 收集参考视频公网直链。上游当前未开放参考视频，数量
// 由账号级 max_reference_videos 在调度阶段收敛；上游开放后该字段随请求透传。
func xingguangReferenceVideos(content []VideoContent) []string {
	var urls []string
	for _, item := range content {
		if item.Type != "video_url" || item.VideoURL == nil {
			continue
		}
		if rawURL := strings.TrimSpace(item.VideoURL.URL); rawURL != "" {
			urls = append(urls, rawURL)
		}
	}
	return urls
}

// xingguangReferenceAudios 收集参考音频公网直链。
func xingguangReferenceAudios(content []VideoContent) []string {
	var urls []string
	for _, item := range content {
		if item.Type != "audio_url" || item.AudioURL == nil {
			continue
		}
		if rawURL := strings.TrimSpace(item.AudioURL.URL); rawURL != "" {
			urls = append(urls, rawURL)
		}
	}
	return urls
}

// ResultURL：文档写明成片只能从受保护的 GET /v1/videos/{id}/content 下载；状态
// 响应里即使出现地址字段也未保证可公开访问（实测无鉴权直链 401），一律按任务
// id 拼受保护端点，忽略响应内的地址。
func (x xingguangVideoProviderAdapter) ResultURL(endpoint, taskID string, _ map[string]any) string {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return ""
	}
	return strings.TrimRight(endpoint, "/") + "/" + taskID + xingguangContentPathSuffix
}

// ResultAuthorization：/content 受保护，回捞必须带上游 key（Bearer）。
func (x xingguangVideoProviderAdapter) ResultAuthorization(account *Account, _ string) string {
	if account == nil {
		return ""
	}
	apiKey := strings.TrimSpace(account.GetCredential("api_key"))
	if apiKey == "" {
		return ""
	}
	return "Bearer " + apiKey
}

// CreateEndpoint：创建必须 POST 到 /v1/videos/generations（对 /v1/videos 创建
// 会 404）。幂等：已带后缀的端点原样返回，账号级映射改写不影响判定。
func (x xingguangVideoProviderAdapter) CreateEndpoint(endpoint, _ string) string {
	endpoint = strings.TrimRight(endpoint, "/")
	if strings.HasSuffix(endpoint, xingguangCreatePathSuffix) {
		return endpoint
	}
	return endpoint + xingguangCreatePathSuffix
}

// PollMaxConsecutiveFailures：xingguang 上游不稳定，连"查不到任务"这类不可重试
// 错误也先容忍若干次，只有连续失败到上限才判任务失败。
func (x xingguangVideoProviderAdapter) PollMaxConsecutiveFailures() int {
	return videoXingguangPollMaxConsecutiveFailures
}

// validateHappyWanVideoContent 校验 happywan 所有模式必填 prompt，并防止
// 无效的帧组合在归一化后才落入渠道失败。
func validateHappyWanVideoContent(prompt string) error {
	if strings.TrimSpace(prompt) == "" {
		return videoBadRequest("invalid_video_prompt", "happywan requires a prompt")
	}
	return nil
}

// validateHappyWanVideoRatio 在参数层拒绝上游不接受的画幅；auto 哨兵值无效，
// adaptive 仅在携带参考视频时允许（由 maitoken 渠道承接）。
func validateHappyWanVideoRatio(ratio string, hasReferenceVideo bool) error {
	spec, _ := videoSpecForModel(VideoModelHappyWan)
	if hasReferenceVideo && strings.EqualFold(strings.TrimSpace(ratio), "adaptive") {
		return nil
	}
	if !videoRatioInList(spec.AspectRatios, ratio) {
		return videoBadRequest("invalid_video_ratio", "Invalid happywan video ratio")
	}
	return nil
}

// isXingguangAspectRatio validates the common fixed Seedance ratios. Xingguang's
// documentation lists examples, not an exhaustive allow-list; a live 2.0 request
// with 21:9 completed successfully. Keep the caller's ratio intact for upstream.
func isXingguangAspectRatio(ratio string) bool {
	return isSeedanceAspectRatio(ratio)
}
