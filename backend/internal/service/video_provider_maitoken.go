package service

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

// maitoken（api.mai-token.com）视频适配器：接入阿里百炼 HappyWan 与 Seedance 2.0 / 2.5 / 2.6 全系视频协议。
// 共享文件只保留一行式接线（videoProviderAdapterForAccount / videoProviderAdapterByName、
// supportedVideoProviders、videoAccountProvider、videoAccountDefaultDuration、
// videoProviderNeedsRequestCompatibility、videoFlashUpstreamModel、videoProtocolRequest）。
//
// 上游文档（MaiToken 视频生成 API）：
//   - 统一异步接口：POST /v1/videos 创建，GET /v1/videos/{task_id} 轮询，Authorization: Bearer；
//   - 仅接受公网 HTTP/HTTPS 素材 URL，拒绝 asset:// 引用；
//   - 默认公开模型名（均可由账号 model_mapping 覆写）：
//   - happywan → happywan（480p/720p/1080p，4–45s，支持 adaptive[有参视] 与 omni auto/reference/edit/extend）
//   - seedance-2.0 → sdj-2.0（480p/720p/1080p/4k，4–15s，支持 adaptive/auto，不支持 omni/draft）
//   - seedance-2.0-fast → sdj-2.0-fast（480p/720p，4–15s，支持 adaptive/auto，不支持 omni/draft）
//   - seedance-2.0-mini → sdj-2.0-mini（480p/720p，4–15s 且含参考视频须 5–15s，支持 adaptive/auto，不支持 omni/draft）
//   - seedance-2.5 → sdj-2.5（480p/720p/1080p/4k，4–30s，支持 adaptive/auto、omni auto/reference/edit/extend 与 draft/draft_task/draft_task_id）
//   - seedance-2.5-flash → sdj-2.5-flash（480p/720p，4–30s，支持 adaptive/auto、omni auto/reference/edit，不支持 extend 与 draft）
//   - seedance-2.6 → sdj-2.6（720p/1080p/4k，4–30s 整数秒禁 -1，仅 6 种固定画幅禁 adaptive/auto，支持 omni reference/edit/extend，不支持 draft）
//   - seedance-2.6-flash → sdj-2.6-flash（720p/1080p，4–30s 整数秒禁 -1，仅 6 种固定画幅禁 adaptive/auto，支持 omni reference/edit/extend，不支持 draft）
//   - 成片地址位于顶层 video_url（镜像于 metadata.url），避开短效 jm_video_url；回捞不附带上游 Key。
const (
	videoProviderMaitoken = "maitoken"

	videoDefaultMaitokenBaseURL = "https://api.mai-token.com"

	videoMaitokenHappyWanModel        = "happywan"
	videoMaitokenSeedance20Model      = "sdj-2.0"
	videoMaitokenSeedance20FastModel  = "sdj-2.0-fast"
	videoMaitokenSeedance20MiniModel  = "sdj-2.0-mini"
	videoMaitokenSeedance25Model      = "sdj-2.5"
	videoMaitokenSeedance25FlashModel = "sdj-2.5-flash"
	videoMaitokenSeedance26Model      = "sdj-2.6"
	videoMaitokenSeedance26FlashModel = "sdj-2.6-flash"

	videoMaitokenMinDurationSeconds            = 4
	videoMaitokenMaxDurationSeconds            = 45
	videoMaitokenSeedance20MiniRefVideoMinSecs = 5
	videoMaitokenMaxPromptRunes                = 20000

	videoMaitokenPollInterval               = 5 * time.Second
	videoMaitokenPollMaxConsecutiveFailures = 12
)

var maitokenDefaultModels = map[string]string{
	VideoModelHappyWan:        videoMaitokenHappyWanModel,
	VideoModelSeedance20:      videoMaitokenSeedance20Model,
	VideoModelSeedance20Fast:  videoMaitokenSeedance20FastModel,
	VideoModelSeedance20Mini:  videoMaitokenSeedance20MiniModel,
	VideoModelSeedance25:      videoMaitokenSeedance25Model,
	VideoModelSeedance25Flash: videoMaitokenSeedance25FlashModel,
	VideoModelSeedance26:      videoMaitokenSeedance26Model,
	VideoModelSeedance26Flash: videoMaitokenSeedance26FlashModel,
}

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
	model = strings.TrimSpace(model)
	return maitokenDefaultModels[model] != "" && IsSupportedVideoResolution(model, resolution)
}

func (m maitokenVideoProviderAdapter) CompatibleRequest(r *normalizedVideoRequest) bool {
	if r == nil || !m.Compatible(r.Model, r.Resolution) {
		return false
	}
	if strings.TrimSpace(r.Model) == VideoModelHappyWan {
		return maitokenHappyWanRequestCompatible(r)
	}
	return maitokenSeedanceRequestCompatible(r)
}

func maitokenHappyWanRequestCompatible(r *normalizedVideoRequest) bool {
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
	if !maitokenContentWithinLimits(stats, spec) {
		return false
	}
	if r.RatioProvided {
		ratio := strings.ToLower(strings.TrimSpace(r.Ratio))
		adaptiveAllowed := ratio == "adaptive" && stats.VideoCount > 0
		if !videoRatioInList(spec.AspectRatios, ratio) && !adaptiveAllowed {
			return false
		}
	}
	if !maitokenValidateMediaContent(r.Content, false) {
		return false
	}
	for _, unsupported := range []string{"draft", "draft_task_id", "return_last_frame", "tools"} {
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

func maitokenSeedanceRequestCompatible(r *normalizedVideoRequest) bool {
	model := strings.TrimSpace(r.Model)
	spec, known := videoSpecForModel(model)
	if !known {
		return false
	}
	if !maitokenValidateMediaContent(r.Content, model == VideoModelSeedance25) {
		return false
	}
	if !maitokenValidateSeedanceOptionTypes(r.Raw) {
		return false
	}

	isDraft, draftTaskIDTop, draftTaskIDContent, draftTaskCount, ok := maitokenInspectSeedanceDraft(model, r.Content, r.Raw)
	if !ok {
		return false
	}
	hasOmniMode, omniMode, ok := maitokenInspectOmniMode(r.Raw)
	if !ok {
		return false
	}
	stats := inspectVideoContent(r.Content)

	// 样片升级分支（仅 seedance-2.5）：支持顶层 draft_task_id 或 content[].draft_task，
	// 仅升级 1080p / 4K，允许无 prompt，禁止混传 draft:true、omni_reference_task_type 或其他媒体素材。
	if draftTaskCount > 0 || draftTaskIDTop != "" {
		return maitokenValidateDraftUpgrade(model, r.Resolution, isDraft, hasOmniMode, draftTaskIDTop, draftTaskIDContent, draftTaskCount, stats)
	}

	// 样片生成模式（仅 seedance-2.5）：draft:true 必须配 480p。
	if isDraft && r.Resolution != VideoResolution480P {
		return false
	}

	// 非样片升级请求至少提供文本提示词或媒体输入（首帧/首尾帧/参考允许无 prompt）。
	if strings.TrimSpace(r.Prompt) == "" && stats.ImageCount == 0 && stats.VideoCount == 0 && stats.AudioCount == 0 {
		return false
	}
	if !maitokenContentWithinLimits(stats, spec) {
		return false
	}
	if !maitokenSeedanceDurationAllowed(model, spec, r, stats, omniMode) {
		return false
	}
	if !maitokenSeedanceRatioAllowed(model, r) {
		return false
	}
	if hasOmniMode && !maitokenSeedanceOmniModeAllowed(model, omniMode, stats) {
		return false
	}
	return true
}

func maitokenContentWithinLimits(stats videoContentStats, spec videoModelSpec) bool {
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
	if spec.AudioNeedsVisual && stats.AudioCount > 0 && stats.ImageCount+stats.VideoCount == 0 {
		return false
	}
	return true
}

func maitokenValidateMediaContent(content []VideoContent, allowDraftTask bool) bool {
	for _, item := range content {
		switch item.Type {
		case "text":
		case "draft_task":
			if !allowDraftTask || strings.TrimSpace(stringFromMap(item.DraftTask, "id")) == "" {
				return false
			}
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
	return true
}

func maitokenValidateSeedanceOptionTypes(raw map[string]any) bool {
	for _, field := range []string{"seed", "priority", "execution_expires_after"} {
		if value, exists := raw[field]; exists && !isValidVideoIntegerOption(value) {
			return false
		}
	}
	for _, field := range []string{"watermark", "return_last_frame", "camera_fixed", "prompt_extend"} {
		if value, exists := raw[field]; exists {
			if _, ok := value.(bool); !ok {
				return false
			}
		}
	}
	if value, exists := raw["tools"]; exists {
		if _, ok := value.([]any); !ok {
			return false
		}
	}
	for _, field := range []string{"output_format", "service_tier"} {
		if value, exists := raw[field]; exists {
			str, ok := value.(string)
			if !ok || strings.TrimSpace(str) == "" {
				return false
			}
		}
	}
	return true
}

func maitokenInspectSeedanceDraft(model string, content []VideoContent, raw map[string]any) (isDraft bool, topID string, contentID string, contentCount int, ok bool) {
	if rawDraft, exists := raw["draft"]; exists {
		v, valid := rawDraft.(bool)
		if !valid || model != VideoModelSeedance25 {
			return false, "", "", 0, false
		}
		isDraft = v
	}
	if rawID, exists := raw["draft_task_id"]; exists {
		id, valid := rawID.(string)
		if !valid || model != VideoModelSeedance25 || strings.TrimSpace(id) == "" {
			return false, "", "", 0, false
		}
		topID = strings.TrimSpace(id)
	}
	for _, item := range content {
		if item.Type == "draft_task" {
			id := strings.TrimSpace(stringFromMap(item.DraftTask, "id"))
			if model != VideoModelSeedance25 || id == "" {
				return false, "", "", 0, false
			}
			contentCount++
			contentID = id
		}
	}
	return isDraft, topID, contentID, contentCount, true
}

func maitokenInspectOmniMode(raw map[string]any) (hasMode bool, mode string, ok bool) {
	rawMode, exists := raw["omni_reference_task_type"]
	if !exists {
		return false, "", true
	}
	v, valid := rawMode.(string)
	if !valid {
		return true, "", false
	}
	return true, strings.TrimSpace(v), true
}

func maitokenValidateDraftUpgrade(
	model, resolution string,
	isDraft, hasOmniMode bool,
	topID, contentID string,
	contentCount int,
	stats videoContentStats,
) bool {
	if model != VideoModelSeedance25 || isDraft || hasOmniMode || contentCount > 1 {
		return false
	}
	if topID != "" && contentID != "" && topID != contentID {
		return false
	}
	if resolution != VideoResolution1080P && resolution != VideoResolution4K {
		return false
	}
	return stats.ImageCount == 0 && stats.VideoCount == 0 && stats.AudioCount == 0
}

func maitokenSeedanceDurationAllowed(model string, spec videoModelSpec, r *normalizedVideoRequest, stats videoContentStats, omniMode string) bool {
	if r.RequestedDuration == -1 {
		// 2.6 系列不支持 -1；2.0/2.5 系列仅携带参考视频且非 extend 时支持 -1。
		if isSeedance26Family(model) || stats.VideoCount == 0 || omniMode == "extend" {
			return false
		}
		return true
	}
	if r.GeneratedSeconds < spec.MinSeconds || r.GeneratedSeconds > spec.MaxSeconds {
		return false
	}
	if model == VideoModelSeedance20Mini && stats.VideoCount > 0 && r.GeneratedSeconds < videoMaitokenSeedance20MiniRefVideoMinSecs {
		return false
	}
	return true
}

func maitokenSeedanceRatioAllowed(model string, r *normalizedVideoRequest) bool {
	if !r.RatioProvided {
		return true
	}
	ratio := strings.ToLower(strings.TrimSpace(r.Ratio))
	if isSeedanceAspectRatio(ratio) {
		return true
	}
	if isSeedance26Family(model) {
		return false
	}
	return ratio == "adaptive" || ratio == "auto"
}

func maitokenSeedanceOmniModeAllowed(model, mode string, stats videoContentStats) bool {
	if stats.FirstFrameCount > 0 || stats.LastFrameCount > 0 {
		return false
	}
	switch model {
	case VideoModelSeedance25:
		switch mode {
		case "auto", "reference":
			return true
		case "edit", "extend":
			return stats.VideoCount > 0
		default:
			return false
		}
	case VideoModelSeedance25Flash:
		switch mode {
		case "auto", "reference":
			return true
		case "edit":
			return stats.VideoCount > 0
		default:
			// sdj-2.5-flash 不支持 extend（传即 400）。
			return false
		}
	case VideoModelSeedance26, VideoModelSeedance26Flash:
		switch mode {
		case "reference":
			return stats.ReferenceImageCount+stats.ReferenceVideoCount+stats.ReferenceAudioCount > 0
		case "edit", "extend":
			return stats.VideoCount > 0
		default:
			return false
		}
	default:
		// Seedance 2.0 / 2.0-fast / 2.0-mini 不支持 omni_reference_task_type（传即 400）。
		return false
	}
}

func maitokenSupportsOmniReferenceTaskType(model string) bool {
	switch strings.TrimSpace(model) {
	case VideoModelHappyWan, VideoModelSeedance25, VideoModelSeedance25Flash, VideoModelSeedance26, VideoModelSeedance26Flash:
		return true
	default:
		return false
	}
}

func (m maitokenVideoProviderAdapter) UpstreamModel(account *Account, r *normalizedVideoRequest) string {
	if r == nil || !m.Compatible(r.Model, r.Resolution) {
		return ""
	}
	if mapped := resolvedMappedVideoModel(account, r.Model); mapped != "" {
		return mapped
	}
	return maitokenDefaultModels[strings.TrimSpace(r.Model)]
}

func (m maitokenVideoProviderAdapter) BuildCreateBody(r *normalizedVideoRequest, upstreamModel string) map[string]any {
	if r == nil {
		return nil
	}
	if hasSeedanceDraftUpgrade(r.Model, r.Content, r.Raw) {
		return maitokenBuildDraftUpgradeBody(r, upstreamModel)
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
		if prompt := strings.TrimSpace(r.Prompt); prompt != "" {
			content = append([]map[string]any{{"type": "text", "text": prompt}}, content...)
		}
	}
	duration := r.GeneratedSeconds
	if r.RequestedDuration == -1 && IsSeedanceModel(r.Model) && !isSeedance26Family(r.Model) {
		duration = -1
	}
	body := map[string]any{
		"model":      upstreamModel,
		"content":    content,
		"resolution": strings.ToLower(strings.TrimSpace(r.Resolution)),
		"duration":   duration,
	}
	if r.RatioProvided {
		ratio := strings.ToLower(strings.TrimSpace(r.Ratio))
		if ratio == "auto" {
			ratio = "adaptive"
		}
		body["ratio"] = ratio
	}
	if r.GenerateAudio != nil {
		body["generate_audio"] = *r.GenerateAudio
	}
	if maitokenSupportsOmniReferenceTaskType(r.Model) {
		if mode, ok := r.Raw["omni_reference_task_type"].(string); ok {
			if trimmed := strings.TrimSpace(mode); trimmed != "" {
				body["omni_reference_task_type"] = trimmed
			}
		}
	}
	if r.Model == VideoModelSeedance25 {
		if draft, ok := r.Raw["draft"].(bool); ok {
			body["draft"] = draft
		}
	}
	for _, field := range []string{"seed", "watermark"} {
		if value, provided := r.Raw[field]; provided {
			body[field] = value
		}
	}
	if IsSeedanceModel(r.Model) {
		for _, field := range []string{"return_last_frame", "camera_fixed"} {
			if value, provided := r.Raw[field]; provided {
				body[field] = value
			}
		}
		for _, field := range []string{"output_format", "service_tier"} {
			if value, ok := r.Raw[field].(string); ok {
				if trimmed := strings.TrimSpace(value); trimmed != "" {
					body[field] = trimmed
				}
			}
		}
	}
	return body
}

// maitokenBuildDraftUpgradeBody 构造 sdj-2.5 样片升级请求体：
// 按 MaiToken 文档只传 model、draft_task_id（或 content[].draft_task）、resolution 与允许透传字段，
// 不混传 text、duration、ratio、generate_audio、draft、omni_reference_task_type 或 callback_url。
func maitokenBuildDraftUpgradeBody(r *normalizedVideoRequest, upstreamModel string) map[string]any {
	body := map[string]any{
		"model":      upstreamModel,
		"resolution": strings.ToLower(strings.TrimSpace(r.Resolution)),
	}
	if draftTaskID := strings.TrimSpace(stringFromMap(r.Raw, "draft_task_id")); draftTaskID != "" {
		body["draft_task_id"] = draftTaskID
	} else {
		draftContent := make([]map[string]any, 0, 1)
		for _, item := range r.Content {
			if item.Type == "draft_task" && item.DraftTask != nil {
				draftContent = append(draftContent, map[string]any{
					"type":       "draft_task",
					"draft_task": cloneMap(item.DraftTask),
				})
			}
		}
		body["content"] = draftContent
	}
	for _, field := range []string{"return_last_frame", "watermark"} {
		if value, provided := r.Raw[field]; provided {
			body[field] = value
		}
	}
	for _, field := range []string{"output_format", "service_tier"} {
		if value, ok := r.Raw[field].(string); ok {
			if trimmed := strings.TrimSpace(value); trimmed != "" {
				body[field] = trimmed
			}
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

// isMaitokenOfficialFeatureCompatible 判断包含官方协议特性（omni_reference_task_type、
// draft、draft_task、draft_task_id、asset://）的请求是否可路由到 maitoken 适配器：
// 明确拒绝任何 asset:// 引用；draft / draft_task / draft_task_id 仅限 seedance-2.5；
// omni_reference_task_type 仅限 happywan 与 Seedance 2.5/2.6 系列。
func isMaitokenOfficialFeatureCompatible(r *normalizedVideoRequest) bool {
	if r == nil {
		return false
	}
	model := strings.TrimSpace(r.Model)
	hasDraft := false
	if _, exists := r.Raw["draft"]; exists {
		hasDraft = true
	}
	if _, exists := r.Raw["draft_task_id"]; exists {
		hasDraft = true
	}
	for _, item := range r.Content {
		if item.Type == "draft_task" {
			hasDraft = true
		}
		for _, ref := range []*VideoContentURL{item.ImageURL, item.VideoURL, item.AudioURL} {
			if ref != nil && IsSeedanceAssetReference(strings.TrimSpace(ref.URL)) {
				return false
			}
		}
	}
	if hasDraft && model != VideoModelSeedance25 {
		return false
	}
	if _, hasMode := r.Raw["omni_reference_task_type"]; hasMode && !maitokenSupportsOmniReferenceTaskType(model) {
		return false
	}
	return true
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
