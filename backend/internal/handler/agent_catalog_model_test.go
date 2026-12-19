package handler

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAgentCatalogModelPublishesRoutingCapabilities(t *testing.T) {
	model := agentCatalogModel(service.AgentModelCatalogEntry{
		ID:         "seedance-custom",
		MediaTypes: []string{service.AgentMediaTypeVideo},
		Platforms:  []string{service.PlatformVideo},
		Interfaces: []string{service.AgentInterfaceSeedanceVideos},
	}, &service.AgentModelCatalogConfig{Models: []service.AgentGroupModel{{
		ModelCode: "seedance-custom",
		MediaType: service.AgentMediaTypeVideo,
		Enabled:   true,
		Available: true,
		Prices: []service.AgentModelPrice{
			{Resolution: "720p"},
			{Resolution: "1080p", Enabled: boolPointer(false)},
			{Resolution: "4K", Enabled: boolPointer(true)},
		},
	}}})

	require.Equal(t, "gateway", model["source"])
	require.Equal(t, "advertised", model["availability"])
	require.Equal(t, "gateway", model["capability_source"])
	capabilities := capabilitiesOf(t, model)
	require.Equal(t, []string{"video"}, capabilities["output_modalities"])
	require.Equal(t, []string{"video.generate"}, capabilities["operations"])
	require.Equal(t, []string{"16:9", "4:3", "1:1", "3:4", "9:16", "21:9"}, capabilities["supported_aspect_ratios"])
	require.Equal(t, []string{"720p", "4K"}, capabilities["supported_video_resolutions"])
	require.Equal(t, true, capabilities["asynchronous"])
}

func TestAgentCatalogModelPublishesAspectRatiosForEverySupportedVideoModel(t *testing.T) {
	for _, modelID := range append(service.SupportedVideoModels(), "seedance-custom") {
		t.Run(modelID, func(t *testing.T) {
			model := agentCatalogModel(service.AgentModelCatalogEntry{
				ID:         modelID,
				MediaTypes: []string{service.AgentMediaTypeVideo},
				Platforms:  []string{service.PlatformVideo},
				Interfaces: []string{service.AgentInterfaceSeedanceVideos},
			}, nil)
			caps := capabilitiesOf(t, model)
			ratios, ok := caps["supported_aspect_ratios"].([]string)
			require.True(t, ok, "model %s must publish supported_aspect_ratios", modelID)
			require.Equal(t, service.SupportedVideoAspectRatios(modelID), ratios)
			require.NotEmpty(t, ratios)
		})
	}
}

func boolPointer(value bool) *bool { return &value }

func TestAgentCatalogViduPublishesSupportedInputsAndPricedResolutions(t *testing.T) {
	model := agentCatalogModel(service.AgentModelCatalogEntry{
		ID:         service.VideoModelViduQ4Preview,
		MediaTypes: []string{service.AgentMediaTypeVideo},
		Platforms:  []string{service.PlatformVideo},
		Interfaces: []string{service.AgentInterfaceSeedanceVideos},
	}, &service.AgentModelCatalogConfig{Models: []service.AgentGroupModel{{
		ModelCode: service.VideoModelViduQ4Preview, MediaType: service.AgentMediaTypeVideo,
		Enabled: true, Available: true,
		Prices: []service.AgentModelPrice{{Resolution: "540p"}, {Resolution: "4K"}, {Resolution: "720p", Enabled: boolPointer(false)}},
	}}})
	caps := capabilitiesOf(t, model)
	require.Equal(t, []string{"text", "image", "audio"}, caps["input_modalities"])
	require.Equal(t, []string{"540p", "4K"}, caps["supported_video_resolutions"])
	require.Equal(t, []string{"1:1", "9:16", "16:9", "3:4", "4:3"}, caps["supported_aspect_ratios"])
	require.Equal(t, false, caps["supports_audio_only_reference"])
}

func TestAgentCatalogModelPublishesPerModelVideoDurations(t *testing.T) {
	cases := []struct {
		model      string
		minSeconds int
		maxSeconds int
	}{
		{service.VideoModelSeedance20, 4, 15},
		{service.VideoModelSeedance20Fast, 4, 15},
		{service.VideoModelSeedance25, 4, 30},
		{service.VideoModelSeedance26, 4, 30},
		{service.VideoModelSeedance26Flash, 4, 30},
		{service.VideoModelViduQ4Preview, 3, 16},
		{service.VideoModelHappyWan, 2, 45},
		// 账号 model_mapping 里的自定义视频模型走 legacy 兜底窗口（4-15），
		// 但无论如何都不再是固定的 4/8/15 三档。
		{"seedance-custom", 4, 15},
	}
	for _, tc := range cases {
		t.Run(tc.model, func(t *testing.T) {
			model := agentCatalogModel(service.AgentModelCatalogEntry{
				ID:         tc.model,
				MediaTypes: []string{service.AgentMediaTypeVideo},
				Platforms:  []string{service.PlatformVideo},
				Interfaces: []string{service.AgentInterfaceSeedanceVideos},
			}, nil)

			capabilities := capabilitiesOf(t, model)
			durations, ok := capabilities["supported_video_durations_sec"].([]int)
			require.True(t, ok)
			require.Len(t, durations, tc.maxSeconds-tc.minSeconds+1)
			require.Equal(t, tc.minSeconds, durations[0])
			require.Equal(t, tc.maxSeconds, durations[len(durations)-1])
			require.NotEqual(t, []int{4, 8, 15}, durations)
		})
	}
}

func TestAgentCatalogModelPublishesAudioOnlyReferenceCapability(t *testing.T) {
	cases := []struct {
		model string
		want  bool
	}{
		{service.VideoModelSeedance20, false},
		{service.VideoModelSeedance20Fast, false},
		// 2.5 与 2.0 系列同规则：纯参考音频不允许，字段必须显式声明（而不是省略）。
		{service.VideoModelSeedance25, false},
		{service.VideoModelSeedance26, false},
		{service.VideoModelSeedance26Flash, false},
		{service.VideoModelHappyWan, false},
		{"seedance-custom", false},
	}
	for _, tc := range cases {
		t.Run(tc.model, func(t *testing.T) {
			model := agentCatalogModel(service.AgentModelCatalogEntry{
				ID:         tc.model,
				MediaTypes: []string{service.AgentMediaTypeVideo},
				Platforms:  []string{service.PlatformVideo},
				Interfaces: []string{service.AgentInterfaceSeedanceVideos},
			}, nil)

			capabilities := capabilitiesOf(t, model)
			declared, present := capabilities["supports_audio_only_reference"]
			require.True(t, present, "每个视频模型都要声明该能力")
			require.Equal(t, tc.want, declared)
		})
	}
}

func TestAgentCatalogModelPublishesHappyWanCapabilities(t *testing.T) {
	model := agentCatalogModel(service.AgentModelCatalogEntry{
		ID:         service.VideoModelHappyWan,
		MediaTypes: []string{service.AgentMediaTypeVideo},
		Platforms:  []string{service.PlatformVideo},
		Interfaces: []string{service.AgentInterfaceSeedanceVideos},
	}, nil)

	capabilities := capabilitiesOf(t, model)
	require.NotContains(t, capabilities, "reference_modes", "支持 newtoken_official 后不再锁死仅限 reference 模式")
	require.Equal(t, []string{"16:9", "9:16", "4:3", "3:4", "1:1", "21:9"}, capabilities["supported_aspect_ratios"])
}

func TestAgentCatalogModelUnionsTextAndImageRoutes(t *testing.T) {
	model := agentCatalogModel(service.AgentModelCatalogEntry{
		ID:         "gpt-image-alias",
		MediaTypes: []string{service.AgentMediaTypeText, service.AgentMediaTypeImage},
		Platforms:  []string{service.PlatformOpenAI},
		Interfaces: []string{service.AgentInterfaceOpenAIResponses, service.AgentInterfaceOpenAIImages},
	}, nil)

	capabilities := capabilitiesOf(t, model)
	require.Equal(t, []string{"text", "image"}, capabilities["input_modalities"])
	require.Equal(t, []string{"text", "image"}, capabilities["output_modalities"])
	require.Equal(t, []string{"text.generate", "image.generate", "image.edit"}, capabilities["operations"])
	require.Equal(t, false, capabilities["streaming"])
}

// capabilitiesOf 取目录条目的能力表。用 comma-ok 断言，errcheck 的
// check-type-assertions 不接受 `model["capabilities"].(gin.H)` 这种写法。
func capabilitiesOf(t *testing.T, model gin.H) gin.H {
	t.Helper()
	capabilities, ok := model["capabilities"].(gin.H)
	require.True(t, ok, "model catalog entry must carry a capabilities object")
	return capabilities
}

// 桌面内核把 operations 当字符串数组路由词表解析；一旦发布成其它类型
// （如操作 API 文档表），内核会拒绝整个目录，用户无法保存任何连接。
func TestAgentCatalogSunoPublishesStringArrayOperations(t *testing.T) {
	model := agentCatalogModel(service.AgentModelCatalogEntry{
		ID:         service.SunoModel,
		MediaTypes: []string{service.AgentMediaTypeAudio},
		Platforms:  []string{service.PlatformOpenAI},
		Interfaces: []string{service.AgentInterfaceMusic},
	}, &service.AgentModelCatalogConfig{Models: []service.AgentGroupModel{{
		ModelCode: service.SunoModel,
		MediaType: service.AgentMediaTypeAudio,
		Enabled:   true,
		Available: true,
		Prices:    []service.AgentModelPrice{{Resolution: "song"}},
	}}})

	capabilities := capabilitiesOf(t, model)
	require.Equal(t, []string{"audio.generate"}, capabilities["operations"])
	// 结构字段必须在 capabilities 里自洽，不能只留在条目顶层。
	require.Equal(t, []string{service.AgentMediaTypeAudio}, capabilities["media_types"])
	require.Equal(t, []string{service.PlatformOpenAI}, capabilities["platforms"])
	require.Equal(t, []string{service.AgentInterfaceMusic}, capabilities["interfaces"])
	require.Equal(t, false, capabilities["streaming"])
	require.Equal(t, true, capabilities["asynchronous"])
	// 非结构的运营扩展原样保留。
	require.Equal(t, []string{"song"}, capabilities["supported_modes"])
	require.Equal(t, []string{"v6"}, capabilities["versions"])
}

func TestAgentCatalogMidjourneyOnlyConfiguredOperations(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		model := agentCatalogModel(service.AgentModelCatalogEntry{ID: service.MidjourneyModel, MediaTypes: []string{service.AgentMediaTypeImage}, Platforms: []string{service.PlatformOpenAI}, Interfaces: []string{service.AgentInterfaceMidjourney}}, &service.AgentModelCatalogConfig{Models: []service.AgentGroupModel{{ModelCode: service.MidjourneyModel, MediaType: service.AgentMediaTypeImage, Enabled: true, Available: true, Prices: []service.AgentModelPrice{{Resolution: "generation", Enabled: &enabled}, {Resolution: "upscale"}, {Resolution: "imagine_turbo"}}}}})
		expected := []string{}
		if enabled {
			expected = append(expected, "fast")
		}
		require.Equal(t, gin.H{"supported_speeds": expected}, capabilitiesOf(t, model))
		require.Equal(t, []string{service.AgentInterfaceMidjourney}, model["interfaces"])
	}
}

func TestMiMoSpeechCatalogCapabilities(t *testing.T) {
	for _, id := range []string{service.MiMoTTSModel, service.MiMoVoiceDesignModel} {
		entry := service.AgentModelCatalogEntry{ID: id, MediaTypes: []string{service.AgentMediaTypeAudio}, Platforms: []string{service.PlatformOpenAI}, Interfaces: []string{service.AgentInterfaceOpenAIChatCompletions}}
		caps := capabilitiesOf(t, agentCatalogModel(entry, nil))
		require.Equal(t, []string{"text"}, caps["input_modalities"])
		require.Equal(t, []string{"audio"}, caps["output_modalities"])
		require.Equal(t, []string{"audio.generate"}, caps["operations"])
		require.Equal(t, false, caps["asynchronous"])
		require.Equal(t, true, caps["streaming"])
		require.Equal(t, id == service.MiMoTTSModel, caps["realtime_streaming"])
		require.Equal(t, id == service.MiMoVoiceDesignModel, caps["supports_voice_design"])
		require.Equal(t, []string{"pcm16"}, caps["streaming_output_formats"])
	}
}

func TestAgentCatalogGPTImage26AnimationCapabilities(t *testing.T) {
	for _, id := range []string{"gpt-image-2.6-flare", "gpt-image-2.6-sunburst"} {
		model := agentCatalogModel(service.AgentModelCatalogEntry{ID: id,
			MediaTypes: []string{service.AgentMediaTypeImage}, Platforms: []string{service.PlatformOpenAI},
			Interfaces: []string{service.AgentInterfaceOpenAIImages}}, nil)
		caps := capabilitiesOf(t, model)
		require.Equal(t, []string{"image.generate", "image.edit"}, caps["operations"])
		require.Equal(t, []string{"png", "jpeg", "webp", "gif"}, caps["supported_output_formats"])
		require.Equal(t, []string{"auto", "low", "medium", "high", "xhigh", "max"}, caps["supported_image_qualities"])
		require.Equal(t, true, caps["supports_animation"])
		require.Equal(t, false, caps["supports_svg"])
		require.Equal(t, "high", caps["default_complexity"])
		require.NotContains(t, caps, "supported_complexities")
		animation, ok := caps["animation"].(gin.H)
		require.True(t, ok)
		require.Equal(t, gin.H{"min": 2, "max": 16, "default": 9}, animation["frame_count"])
	}
}
