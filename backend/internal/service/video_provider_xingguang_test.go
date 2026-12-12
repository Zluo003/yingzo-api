package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// xingguang 的上游模型名是文档固定的两档且不带分辨率后缀（清晰度走 resolution
// 字段）。逐条锁住映射；seedance-2.0-fast 上游没有对应模型，不接。
func TestXingguangProviderModelAndEndpoint(t *testing.T) {
	a := videoProviderAdapterByName(videoProviderXingguang)
	require.Equal(t, videoProviderXingguang, a.Provider())
	require.Equal(t, "https://xingapi.top", a.DefaultBaseURL())
	require.Equal(t, "/v1/videos", a.DefaultAPIPath())

	require.Equal(t, videoXingguangSeedance20Model,
		a.UpstreamModel(nil, &normalizedVideoRequest{Model: VideoModelSeedance20, Resolution: VideoResolution720P}))
	require.Equal(t, videoXingguangSeedance25Model,
		a.UpstreamModel(nil, &normalizedVideoRequest{Model: VideoModelSeedance25, Resolution: VideoResolution480P}))

	// 未接入的模型必须没有上游名（不能用兜底拼出一个名字），fast 与未知模型不可服务。
	require.Empty(t, videoXingguangUpstreamModel(VideoModelSeedance20Fast))
	require.Empty(t, videoXingguangUpstreamModel("seedance-2-mini"))
	require.False(t, a.Compatible(VideoModelSeedance20Fast, VideoResolution720P))
	require.False(t, a.Compatible("seedance-2-mini", VideoResolution720P))
}

// 账号级 model_mapping 优先于目录映射：运营把 seedance-2.0 显式指到
// seedance2.0-933-2（第二条上游）时必须原样生效。
func TestXingguangAccountModelMappingWins(t *testing.T) {
	account := &Account{Platform: PlatformVideo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":       "sk-xing",
			"model_mapping": map[string]any{VideoModelSeedance20: "seedance2.0-933-2"},
		}}
	a := videoProviderAdapterByName(videoProviderXingguang)
	require.Equal(t, "seedance2.0-933-2",
		a.UpstreamModel(account, &normalizedVideoRequest{Model: VideoModelSeedance20, Resolution: VideoResolution720P}))
	// 未映射的模型仍走目录默认值。
	require.Equal(t, videoXingguangSeedance25Model,
		a.UpstreamModel(account, &normalizedVideoRequest{Model: VideoModelSeedance25, Resolution: VideoResolution720P}))
}

// 分辨率暂接 480p/720p，画幅使用 Seedance 固定比例枚举。
func TestXingguangResolutionAndAspectRatioValidation(t *testing.T) {
	a := videoProviderAdapterByName(videoProviderXingguang)

	require.True(t, a.Compatible(VideoModelSeedance20, VideoResolution480P))
	require.True(t, a.Compatible(VideoModelSeedance20, VideoResolution720P))
	require.False(t, a.Compatible(VideoModelSeedance20, VideoResolution1080P),
		"xingguang 文档只开放 480p/720p，1080p 必须交给别的上游")
	require.False(t, a.Compatible(VideoModelSeedance20, VideoResolution4K))
	require.True(t, a.Compatible(VideoModelSeedance25, VideoResolution720P))
	require.False(t, a.Compatible(VideoModelSeedance25, VideoResolution1080P))

	request := func(model string, ratio string, provided bool) *normalizedVideoRequest {
		return &normalizedVideoRequest{
			Model: model, Resolution: VideoResolution720P, GeneratedSeconds: 8,
			AbilityCode: videoAbilityReferenceToVideo,
			Content: []VideoContent{
				{Type: "image_url", Role: "reference_image", ImageURL: &VideoContentURL{URL: "https://cdn/a.png"}},
			},
			Ratio: ratio, RatioProvided: provided,
		}
	}
	require.True(t, a.CompatibleRequest(request(VideoModelSeedance20, "16:9", true)))
	require.True(t, a.CompatibleRequest(request(VideoModelSeedance25, "9:16", true)))
	require.True(t, a.CompatibleRequest(request(VideoModelSeedance25, "21:9", true)))
	require.False(t, a.CompatibleRequest(request(VideoModelSeedance25, "16:10", true)))
	require.False(t, a.CompatibleRequest(request(VideoModelSeedance25, "auto", true)))
	// 未提供画幅时不校验（上游按默认 16:9 处理）。
	require.True(t, a.CompatibleRequest(request(VideoModelSeedance20, "", false)))
}

// xingguang 接入文生与参考生视频；图生（首帧）/ 首尾帧仍不接；参考
// 素材是图片（图至多 10 张）、音频（至多 3 条）与视频。参考视频不在适配器写死：
// 由账号级 max_reference_videos 在调度阶段收敛（上游未开放期间配 0），适配器
// 只负责透传；音频必须伴随参考图或参考视频。
func TestXingguangReferenceConstraintsAndUnsupportedFrameModes(t *testing.T) {
	a := videoProviderAdapterByName(videoProviderXingguang)
	normalized := func(ability string, content []VideoContent) *normalizedVideoRequest {
		return &normalizedVideoRequest{
			Model: VideoModelSeedance20, Resolution: VideoResolution720P,
			GeneratedSeconds: 8, AbilityCode: ability, Content: content,
		}
	}
	referenceImage := VideoContent{Type: "image_url", Role: "reference_image", ImageURL: &VideoContentURL{URL: "https://cdn/a.png"}}
	secondImage := VideoContent{Type: "image_url", Role: "reference_image", ImageURL: &VideoContentURL{URL: "https://cdn/b.png"}}
	referenceAudio := VideoContent{Type: "audio_url", Role: "reference_audio", AudioURL: &VideoContentURL{URL: "https://cdn/a.mp3"}}
	referenceVideo := VideoContent{Type: "video_url", Role: "reference_video", VideoURL: &VideoContentURL{URL: "https://cdn/a.mp4"}}
	firstFrame := VideoContent{Type: "image_url", Role: "first_frame", ImageURL: &VideoContentURL{URL: "https://cdn/first.png"}}

	// 参考生视频：图、图+音频、图+视频均可服务。
	require.True(t, a.CompatibleRequest(normalized(videoAbilityReferenceToVideo, []VideoContent{referenceImage})))
	require.True(t, a.CompatibleRequest(normalized(videoAbilityReferenceToVideo, []VideoContent{referenceImage, referenceAudio})))
	require.True(t, a.CompatibleRequest(normalized(videoAbilityReferenceToVideo, []VideoContent{referenceImage, referenceVideo})),
		"参考视频不写死：是否放行由账号级 max_reference_videos 收敛")
	require.True(t, a.CompatibleRequest(normalized(videoAbilityReferenceToVideo, []VideoContent{referenceVideo, referenceAudio})),
		"音频伴随参考视频（无参考图）同样通过渠道闸门")

	// 首帧和首尾帧能力交给别的上游。
	require.False(t, a.CompatibleRequest(normalized(videoAbilityImageToVideo, []VideoContent{firstFrame})), "图生视频（首帧）不支持")
	require.False(t, a.CompatibleRequest(normalized(videoAbilityStartEndToVideo, []VideoContent{
		firstFrame,
		{Type: "image_url", Role: "last_frame", ImageURL: &VideoContentURL{URL: "https://cdn/last.png"}},
	})), "首尾帧不支持")

	// 参考素材约束：音频不能单独出现；图至多 10 张、音频至多 3 条（数量上限是
	// 渠道文档写死的，参考视频数量交由账号配置）。
	require.False(t, a.CompatibleRequest(normalized(videoAbilityReferenceToVideo, []VideoContent{referenceAudio})),
		"音频必须伴随参考图或参考视频")
	maxImages := make([]VideoContent, 0, xingguangMaxReferenceImages+1)
	for i := 0; i <= xingguangMaxReferenceImages; i++ {
		maxImages = append(maxImages, VideoContent{
			Type: "image_url", Role: "reference_image",
			ImageURL: &VideoContentURL{URL: "https://cdn/img" + string(rune('a'+i)) + ".png"},
		})
	}
	require.True(t, a.CompatibleRequest(normalized(videoAbilityReferenceToVideo, maxImages[:xingguangMaxReferenceImages])))
	require.False(t, a.CompatibleRequest(normalized(videoAbilityReferenceToVideo, maxImages)),
		"第 11 张参考图必须被渠道拒绝")
	maxAudios := []VideoContent{referenceImage, referenceAudio,
		{Type: "audio_url", Role: "reference_audio", AudioURL: &VideoContentURL{URL: "https://cdn/b.mp3"}},
		{Type: "audio_url", Role: "reference_audio", AudioURL: &VideoContentURL{URL: "https://cdn/c.mp3"}},
		{Type: "audio_url", Role: "reference_audio", AudioURL: &VideoContentURL{URL: "https://cdn/d.mp3"}},
	}
	require.True(t, a.CompatibleRequest(normalized(videoAbilityReferenceToVideo, maxAudios[:4])))
	require.False(t, a.CompatibleRequest(normalized(videoAbilityReferenceToVideo, maxAudios)),
		"第 4 条参考音频必须被渠道拒绝")

	// 时长按模型区分：2.0 系列 4-15 秒、2.5 为 4-30 秒。
	duration := func(model string, seconds int) *normalizedVideoRequest {
		request := normalized(videoAbilityReferenceToVideo, []VideoContent{referenceImage, secondImage})
		request.Model = model
		request.GeneratedSeconds = seconds
		return request
	}
	require.True(t, a.CompatibleRequest(duration(VideoModelSeedance20, 15)))
	require.False(t, a.CompatibleRequest(duration(VideoModelSeedance20, 16)))
	require.True(t, a.CompatibleRequest(duration(VideoModelSeedance25, 30)))
	require.False(t, a.CompatibleRequest(duration(VideoModelSeedance25, 31)))
	require.False(t, a.CompatibleRequest(duration(VideoModelSeedance25, 3)))
}

// YingZo uses the same public schema for text and reference generation, including
// the model's common aspect ratios. The documentation's examples are not a
// provider allow-list: rejecting these before dispatch caused a generic 503.
func TestXingguangCommonSeedanceRatiosReachUpstream(t *testing.T) {
	a := videoProviderAdapterByName(videoProviderXingguang)
	for _, model := range []string{VideoModelSeedance20, VideoModelSeedance25} {
		for _, ability := range []string{videoAbilityTextToVideo, videoAbilityReferenceToVideo} {
			for _, ratio := range []string{"16:9", "9:16", "21:9", "1:1", "4:3", "3:4"} {
				t.Run(model+"/"+ability+"/"+ratio, func(t *testing.T) {
					content := []VideoContent{{Type: "text", Text: "海边日出"}}
					if ability == videoAbilityReferenceToVideo {
						for range 6 {
							content = append(content, VideoContent{
								Type: "image_url", Role: "reference_image",
								ImageURL: &VideoContentURL{URL: "https://cdn.example.com/reference.png"},
							})
						}
					}
					req, err := normalizeVideoCreateRequest(&VideoCreateRequest{
						Model: model, Prompt: "海边日出", AbilityCode: ability, Content: content,
						Duration: 5, Resolution: VideoResolution720P, AspectRatio: ratio,
					})
					require.NoError(t, err)
					account := &Account{Platform: PlatformVideo, Type: AccountTypeAPIKey,
						Credentials: map[string]any{"api_key": "test-key", "model_mapping": map[string]any{model: "configured-upstream"}},
						Extra:       map[string]any{VideoProviderExtraKey: videoProviderXingguang}}
					require.True(t, isVideoAccountCompatibleForRequest(account, req), "common ratios must reach the adapter instead of exhausting all eligible accounts")
					body := a.BuildCreateBody(req, a.UpstreamModel(account, req))
					require.Equal(t, ratio, body["ratio"], "preserve the requested composition")
					require.NotContains(t, body, "aspect_ratio")
					if ability == videoAbilityReferenceToVideo {
						require.Len(t, body["images"], 6)
					} else {
						require.NotContains(t, body, "images")
					}
				})
			}
		}
	}
}

func TestXingguangTextToVideoForSeedance20And25(t *testing.T) {
	a := videoProviderAdapterByName(videoProviderXingguang)
	for _, model := range []string{VideoModelSeedance20, VideoModelSeedance25} {
		t.Run(model, func(t *testing.T) {
			req, err := normalizeVideoCreateRequest(&VideoCreateRequest{
				Model: model, Prompt: "海边日出，镜头缓慢推进", AbilityCode: videoAbilityTextToVideo,
				Duration: 5, Resolution: VideoResolution720P, AspectRatio: "16:9",
			})
			require.NoError(t, err)
			require.True(t, a.CompatibleRequest(req))
			account := &Account{Platform: PlatformVideo, Type: AccountTypeAPIKey,
				Credentials: map[string]any{"api_key": "test-key", "model_mapping": map[string]any{model: "configured-upstream"}},
				Extra:       map[string]any{VideoProviderExtraKey: videoProviderXingguang}}
			require.True(t, isVideoAccountCompatibleForRequest(account, req))
			body := a.BuildCreateBody(req, a.UpstreamModel(account, req))
			require.Equal(t, map[string]any{
				"model": "configured-upstream", "prompt": req.Prompt, "duration": 5,
				"resolution": "720p", "ratio": "16:9",
			}, body, "纯文生请求不能携带参考素材或额外的能力字段")

			req.Prompt = " "
			require.False(t, a.CompatibleRequest(req))
			req.Prompt = "海边日出"
			for _, media := range []VideoContent{
				{Type: "image_url", ImageURL: &VideoContentURL{URL: "https://cdn/ref.png"}},
				{Type: "video_url", VideoURL: &VideoContentURL{URL: "https://cdn/ref.mp4"}},
				{Type: "audio_url", AudioURL: &VideoContentURL{URL: "https://cdn/ref.mp3"}},
			} {
				req.Content = []VideoContent{media}
				require.False(t, a.CompatibleRequest(req), "文生视频不能混入素材")
			}
			req.Content = nil
			req.Resolution = VideoResolution1080P
			require.False(t, a.CompatibleRequest(req))
			req.Resolution = VideoResolution720P
			req.GeneratedSeconds = 31
			require.False(t, a.CompatibleRequest(req))
			req.GeneratedSeconds = 5
			req.Ratio = "16:10"
			require.False(t, a.CompatibleRequest(req))
		})
	}
}

// 请求体字段名按 xingguang 文档：duration / ratio / resolution，参考素材是
// images / videos / audios 字符串数组；videos 仅在请求带参考视频时出现。
func TestXingguangBuildCreateBodyUsesDocumentedFields(t *testing.T) {
	a := videoProviderAdapterByName(videoProviderXingguang)
	normalized := &normalizedVideoRequest{
		Model:            VideoModelSeedance25,
		Prompt:           "以 @Image1 为人物参考，向镜头自然走来",
		Resolution:       "720P",
		GeneratedSeconds: 8,
		Ratio:            "9:16",
		RatioProvided:    true,
		AbilityCode:      videoAbilityReferenceToVideo,
		Content: []VideoContent{
			{Type: "image_url", Role: "reference_image", ImageURL: &VideoContentURL{URL: "https://cdn/a.png"}},
			{Type: "image_url", Role: "reference_image", ImageURL: &VideoContentURL{URL: "https://cdn/b.png"}},
			{Type: "video_url", Role: "reference_video", VideoURL: &VideoContentURL{URL: "https://cdn/a.mp4"}},
			{Type: "audio_url", Role: "reference_audio", AudioURL: &VideoContentURL{URL: "https://cdn/a.mp3"}},
		},
	}
	body := a.BuildCreateBody(normalized, videoXingguangSeedance25Model)

	require.Equal(t, videoXingguangSeedance25Model, body["model"])
	require.Equal(t, "以 @Image1 为人物参考，向镜头自然走来", body["prompt"])
	require.Equal(t, 8, body["duration"])
	require.Equal(t, "9:16", body["ratio"])
	require.Equal(t, "720p", body["resolution"], "分辨率走 resolution 字段，统一小写")
	require.Equal(t, []string{"https://cdn/a.png", "https://cdn/b.png"}, body["images"])
	require.Equal(t, []string{"https://cdn/a.mp4"}, body["videos"],
		"参考视频随请求透传，是否放行由账号级配置决定")
	require.Equal(t, []string{"https://cdn/a.mp3"}, body["audios"])
	// 文档之外的字段一个都不能出现。
	for _, forbidden := range []string{"seconds", "aspect_ratio", "images_url", "reference_images", "stream", "n", "response_format", "webhook_url"} {
		require.NotContains(t, body, forbidden, "xingguang 不接受字段 %s", forbidden)
	}

	// 未提供画幅时不发 ratio；没有对应参考素材的字段不发键。
	plain := &normalizedVideoRequest{
		Model: VideoModelSeedance20, Prompt: "x", Resolution: VideoResolution720P,
		GeneratedSeconds: 5, AbilityCode: videoAbilityReferenceToVideo,
		Content: []VideoContent{{
			Type: "image_url", Role: "reference_image", ImageURL: &VideoContentURL{URL: "https://cdn/a.png"},
		}},
	}
	plainBody := a.BuildCreateBody(plain, videoXingguangSeedance20Model)
	require.NotContains(t, plainBody, "ratio")
	require.NotContains(t, plainBody, "videos")
	require.NotContains(t, plainBody, "audios")
}

// 成片只能从受保护的 /v1/videos/{id}/content 下载：状态响应里即使出现地址字段
// 也未经文档保证可公开访问（实测无鉴权直链 401），一律忽略、按任务 id 拼端点，
// 回捞必须带上游 key。
func TestXingguangResultURLAlwaysUsesProtectedContentEndpoint(t *testing.T) {
	a := videoProviderAdapterByName(videoProviderXingguang)
	endpoint := "https://xingapi.top/v1/videos"

	require.Equal(t, endpoint+"/task-1"+xingguangContentPathSuffix,
		a.ResultURL(endpoint, "task-1", map[string]any{"status": "completed"}))
	// 响应内地址不可信：即使带 video_url 也按受保护端点回捞。
	require.Equal(t, endpoint+"/task-1"+xingguangContentPathSuffix,
		a.ResultURL(endpoint, "task-1", map[string]any{"video_url": "https://cdn/out.mp4"}))

	account := &Account{Platform: PlatformVideo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "sk-xing"}}
	require.Equal(t, "Bearer sk-xing", a.ResultAuthorization(account, videoXingguangSeedance20Model))
	require.Empty(t, a.ResultAuthorization(&Account{Platform: PlatformVideo, Type: AccountTypeAPIKey}, videoXingguangSeedance20Model),
		"没有 key 时返回空，交由调用方裸取失败")

	// 其它上游保持既有行为：地址交给通用解析、不带额外授权头。
	for _, provider := range []string{videoProviderAigod, videoProviderNewtoken} {
		other := videoProviderAdapterByName(provider)
		require.Empty(t, other.ResultURL(endpoint, "task-1", map[string]any{}), "%s 交给通用解析", provider)
		require.Empty(t, other.ResultAuthorization(account, "sd2.0-720p"), "%s 不需要额外授权头", provider)
	}
}

// 创建端点必须 POST 到 /v1/videos/generations（对 /v1/videos 创建会 404），
// 且追加是幂等的。
func TestXingguangCreateEndpointAppendsGenerations(t *testing.T) {
	a := videoProviderAdapterByName(videoProviderXingguang)
	require.Equal(t, "https://xingapi.top/v1/videos/generations",
		a.CreateEndpoint("https://xingapi.top/v1/videos", videoXingguangSeedance20Model))
	require.Equal(t, "https://xingapi.top/v1/videos/generations",
		a.CreateEndpoint("https://xingapi.top/v1/videos/generations", videoXingguangSeedance20Model),
		"已带后缀的端点原样返回")
}

// 轮询容错与 mikuapi 同窗口：上游偶发查不到任务（404）或短暂 5xx，一次判失败
// 会让已扣费的任务拿不到成片。
func TestXingguangPollToleranceRetriesTransientFailures(t *testing.T) {
	a := videoProviderAdapterByName(videoProviderXingguang)
	require.Equal(t, videoXingguangPollMaxConsecutiveFailures, a.PollMaxConsecutiveFailures())
	require.Greater(t, a.PollMaxConsecutiveFailures(), 1)

	account := &Account{Platform: PlatformVideo, Type: AccountTypeAPIKey,
		Extra: map[string]any{VideoProviderExtraKey: videoProviderXingguang}}
	require.Equal(t, videoXingguangPollMaxConsecutiveFailures, videoPollFailureTolerance(account))
	require.Equal(t, videoXingguangPollInterval, videoAccountDefaultDuration(account, "poll_interval_ms"))
	require.Equal(t, 15*time.Minute, videoAccountDefaultDuration(account, "poll_timeout_ms"))
}

// 账号 extra 的 video_provider 必须接受 xingguang（大小写/空白归一化，未知取值
// 依旧拒绝），默认 base_url 与轮询间隔来自适配器声明。
func TestNormalizeVideoProviderExtraAcceptsXingguang(t *testing.T) {
	for _, provider := range []string{"xingguang", "Xingguang", " xingguang "} {
		normalized, err := NormalizeVideoProviderExtra(PlatformVideo, map[string]any{VideoProviderExtraKey: provider})
		require.NoError(t, err, "provider=%q 应被接受", provider)
		require.Equal(t, videoProviderXingguang, normalized[VideoProviderExtraKey])
	}
	_, err := NormalizeVideoProviderExtra(PlatformVideo, map[string]any{VideoProviderExtraKey: "xingguang "})
	require.NoError(t, err)

	require.True(t, videoProviderNeedsRequestCompatibility(videoProviderXingguang),
		"xingguang 收紧了画幅/参考素材/能力，agent 分组调度必须执行请求能力闸门")

	account := &Account{Platform: PlatformVideo, Type: AccountTypeAPIKey,
		Extra: map[string]any{VideoProviderExtraKey: videoProviderXingguang}}
	require.Equal(t, "https://xingapi.top", videoDefaultBaseURLForProvider(videoAccountProvider(account)))
	require.Equal(t, "/v1/videos", videoDefaultAPIPathForProvider(videoAccountProvider(account)))
}

type xingguangPollTaskRepoStub struct {
	VideoTaskRepository
	task     *VideoTask
	statuses []string
}

func (r *xingguangPollTaskRepoStub) UpdateByPublicID(_ context.Context, _ string, update VideoTaskUpdate) (*VideoTask, error) {
	if update.Status != nil {
		r.statuses = append(r.statuses, *update.Status)
		r.task.Status = *update.Status
	}
	if update.UpstreamTaskID != nil {
		r.task.UpstreamTaskID = update.UpstreamTaskID
	}
	if update.ResultVideoURL != nil {
		r.task.ResultVideoURL = update.ResultVideoURL
	}
	if update.CompletedAt != nil {
		r.task.CompletedAt = update.CompletedAt
	}
	if update.ErrorJSON != nil {
		r.task.ErrorJSON = update.ErrorJSON
	}
	return r.task, nil
}

func (r *xingguangPollTaskRepoStub) GetByPublicID(context.Context, string) (*VideoTask, error) {
	return r.task, nil
}

type xingguangResultPublisherStub struct {
	urls  []string
	auths []string
}

func (p *xingguangResultPublisherStub) PublishGeneratedVideo(_ context.Context, _ TemporaryAssetOwner, _, upstreamURL string) (string, error) {
	p.urls = append(p.urls, upstreamURL)
	return "https://local.example/out.mp4", nil
}

func (p *xingguangResultPublisherStub) PublishGeneratedVideoWithAuth(_ context.Context, _ TemporaryAssetOwner, _, upstreamURL, authorization string) (string, error) {
	p.urls = append(p.urls, upstreamURL)
	p.auths = append(p.auths, authorization)
	return "https://local.example/out.mp4", nil
}

func newXingguangPollTestService(taskRepo VideoTaskRepository, publisher VideoResultPublisher) *VideoService {
	svc := NewVideoService(nil, taskRepo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	svc.SetVideoResultPublisher(publisher)
	return svc
}

func xingguangPollTestInput(account *Account) VideoTaskLifecycleInput {
	groupID := int64(5)
	return VideoTaskLifecycleInput{
		PublicID: "video_xing_poll",
		Account:  account,
		APIKey: &APIKey{
			ID: 9, GroupID: &groupID, Group: &Group{ID: groupID},
			User: &User{ID: 3},
		},
	}
}

// 轮询全链路：状态响应里即使带 video_url（未验证可公开访问的地址）也必须从
// 受保护的 /content 回捞，并带上游 key——防止"直接用响应地址裸取"的回归。
func TestXingguangPollLifecycleCompletesFromContentEndpoint(t *testing.T) {
	var statusCalls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/videos/xg-task-1" {
			http.NotFound(w, r)
			return
		}
		require.Equal(t, "Bearer sk-xing-test", r.Header.Get("Authorization"))
		if atomic.AddInt32(&statusCalls, 1) == 1 {
			_, _ = w.Write([]byte(`{"id":"xg-task-1","status":"queued","progress":0}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"xg-task-1","status":"completed","progress":100,"video_url":"https://cdn/unauthed.mp4"}`))
	}))
	t.Cleanup(server.Close)

	account := &Account{ID: 47, Platform: PlatformVideo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "sk-xing-test"},
		Extra: map[string]any{
			VideoProviderExtraKey: videoProviderXingguang,
			"base_url":            server.URL,
			"api_path":            videoDefaultAPIPath,
			"poll_interval_ms":    1,
		}}
	taskRepo := &xingguangPollTaskRepoStub{task: &VideoTask{PublicID: "video_xing_poll", Status: VideoTaskStatusProcessing}}
	publisher := &xingguangResultPublisherStub{}
	svc := newXingguangPollTestService(taskRepo, publisher)

	input := xingguangPollTestInput(account)
	input.UpstreamBody = map[string]any{"model": videoXingguangSeedance20Model}
	require.NoError(t, svc.pollLifecycle(input, "xg-task-1"))

	require.Equal(t, VideoTaskStatusCompleted, taskRepo.task.Status)
	require.Equal(t, []string{server.URL + "/v1/videos/xg-task-1/content"}, publisher.urls,
		"成片固定从受保护 /content 回捞，忽略响应内的地址")
	require.Equal(t, []string{"Bearer sk-xing-test"}, publisher.auths,
		"/content 受保护，必须带上游 key")
}

// 端到端锁死创建端点的路由：真实走一遍 createUpstreamTask，捕获实际发出的
// URL，防止"发到 /v1/videos"这类回归。
func TestXingguangCreateUpstreamTaskPostsToGenerationsPath(t *testing.T) {
	var gotPath string
	var gotModel string
	var gotAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel, _ = body["model"].(string)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"xg-task-2","task_id":"xg-task-2","status":"queued"}`))
	}))
	t.Cleanup(server.Close)

	account := &Account{ID: 48, Platform: PlatformVideo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "sk-xing-test"},
		Extra: map[string]any{
			VideoProviderExtraKey: videoProviderXingguang,
			"base_url":            server.URL,
			"api_path":            videoDefaultAPIPath,
		}}
	svc := newXingguangPollTestService(nil, nil)

	created, err := svc.createUpstreamTask(context.Background(), account, map[string]any{
		"model": videoXingguangSeedance20Model,
	})
	require.NoError(t, err)
	require.Equal(t, "/v1/videos/generations", gotPath, "创建必须 POST 到 /v1/videos/generations")
	require.Equal(t, videoXingguangSeedance20Model, gotModel)
	require.Equal(t, "Bearer sk-xing-test", gotAuth)
	require.Equal(t, "xg-task-2", created.ID)
}

// HappyWan 通过 xingguang 渠道接入：480p/720p/1080p、2–45 秒、六种固定画幅，
// 支持文生与全模态参考生视频（图 ≤50、视频 ≤10、音频 ≤10、合计 ≤70），并透传
// generate_audio；首帧/首尾帧拒绝；其余上游适配器不服务 happywan。
func TestXingguangHappyWanSpecRoutingAndPayload(t *testing.T) {
	a := videoProviderAdapterByName(videoProviderXingguang)

	require.Contains(t, SupportedVideoModels(), VideoModelHappyWan)
	require.Equal(t, []string{VideoResolution480P, VideoResolution720P, VideoResolution1080P}, SupportedVideoResolutions(VideoModelHappyWan))
	require.Equal(t, secondsRange(2, 45), SupportedVideoDurations(VideoModelHappyWan))
	require.Equal(t, []string{"16:9", "9:16", "4:3", "3:4", "1:1", "21:9"}, SupportedVideoAspectRatios(VideoModelHappyWan))
	require.False(t, SupportsAudioOnlyReference(VideoModelHappyWan))

	for _, provider := range supportedVideoProviders {
		adapter := videoProviderAdapterByName(provider)
		wantCompatible := provider == videoProviderXingguang || provider == videoProviderNewtokenOfficial || provider == videoProviderMaitoken
		for _, resolution := range []string{VideoResolution480P, VideoResolution720P, VideoResolution1080P} {
			require.Equal(t, wantCompatible, adapter.Compatible(VideoModelHappyWan, resolution),
				"provider=%s resolution=%s", provider, resolution)
		}
		require.False(t, adapter.Compatible(VideoModelHappyWan, VideoResolution4K), "happywan 不支持 4K")
	}

	// 默认上游名 happywan，账号 model_mapping 可覆写为星光广场公开名（如优速版）。
	require.Equal(t, videoXingguangHappyWanModel,
		a.UpstreamModel(nil, &normalizedVideoRequest{Model: VideoModelHappyWan, Resolution: VideoResolution1080P}))
	mappedAccount := &Account{
		Platform: PlatformVideo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":       "sk-xing",
			"model_mapping": map[string]any{VideoModelHappyWan: "happywan-prime"},
		},
		Extra: map[string]any{VideoProviderExtraKey: videoProviderXingguang},
	}
	require.Equal(t, "happywan-prime",
		a.UpstreamModel(mappedAccount, &normalizedVideoRequest{Model: VideoModelHappyWan, Resolution: VideoResolution1080P}))

	// 账号级分辨率、时长与能力白名单校验接受 happywan 官方上限。
	_, err := NormalizeVideoProviderExtra(PlatformVideo, map[string]any{
		VideoProviderExtraKey:         videoProviderXingguang,
		VideoModelResolutionsExtraKey: map[string]any{VideoModelHappyWan: []any{"480P", "720p", "1080P"}},
		VideoModelDurationsExtraKey:   map[string]any{VideoModelHappyWan: []any{2, 45}},
		VideoModelCapabilitiesExtraKey: map[string]any{
			VideoModelHappyWan: map[string]any{
				"max_reference_images": 50,
				"max_reference_videos": 10,
				"max_reference_audios": 10,
			},
		},
	})
	require.NoError(t, err)

	// 文生视频：默认分辨率 720p，允许 2s 与 45s，支持 1080p，显式 generate_audio 透传。
	audioOn := true
	textReq, err := normalizeVideoCreateRequest(&VideoCreateRequest{
		Model: VideoModelHappyWan, Prompt: "雨夜街头的红色跑车驶过积水，电影感慢镜头",
		Duration: 45, Resolution: VideoResolution1080P, Ratio: "21:9", GenerateAudio: &audioOn,
	})
	require.NoError(t, err)
	require.Equal(t, videoAbilityTextToVideo, textReq.AbilityCode)
	require.True(t, a.CompatibleRequest(textReq))
	textBody := a.BuildCreateBody(textReq, a.UpstreamModel(mappedAccount, textReq))
	require.Equal(t, map[string]any{
		"model":          "happywan-prime",
		"prompt":         textReq.Prompt,
		"duration":       45,
		"resolution":     "1080p",
		"ratio":          "21:9",
		"generate_audio": true,
	}, textBody)

	// 省略分辨率默认 720p、省略 generate_audio 不发该键、2 秒下限合法。
	minReq, err := normalizeVideoCreateRequest(&VideoCreateRequest{
		Model: VideoModelHappyWan, Prompt: "晨雾散去", Duration: 2,
	})
	require.NoError(t, err)
	require.Equal(t, VideoResolution720P, minReq.Resolution)
	require.True(t, a.CompatibleRequest(minReq))
	minBody := a.BuildCreateBody(minReq, a.UpstreamModel(nil, minReq))
	require.Equal(t, map[string]any{
		"model":      "happywan",
		"prompt":     "晨雾散去",
		"duration":   2,
		"resolution": "720p",
	}, minBody)

	// 参数层拒绝：越界时长、auto 时长、空 prompt、不支持画幅。
	for _, invalid := range []*VideoCreateRequest{
		{Model: VideoModelHappyWan, Prompt: "x", Duration: 1},
		{Model: VideoModelHappyWan, Prompt: "x", Duration: 46},
		{Model: VideoModelHappyWan, Prompt: "x", Duration: -1},
		{Model: VideoModelHappyWan, Prompt: " ", Duration: 5},
		{Model: VideoModelHappyWan, Prompt: "x", Duration: 5, Ratio: "auto"},
		{Model: VideoModelHappyWan, Prompt: "x", Duration: 5, Ratio: "16:10"},
		{Model: VideoModelHappyWan, Prompt: "x", Duration: 5, Resolution: VideoResolution4K},
	} {
		_, invalidErr := normalizeVideoCreateRequest(invalid)
		require.Error(t, invalidErr, "invalid request %+v must be rejected", invalid)
	}

	// 全模态参考生视频：50 图 + 10 视频 + 10 音频 = 70 个（满额放行），视频总时长 ≤45s。
	dur4 := 4.5
	fullRefs := make([]VideoContent, 0, 70)
	for i := range 50 {
		fullRefs = append(fullRefs, VideoContent{
			Type: "image_url", Role: "reference_image",
			ImageURL: &VideoContentURL{URL: "https://cdn.example.com/img" + string(rune('0'+i%10)) + ".png"},
		})
	}
	for range 10 {
		d := dur4
		fullRefs = append(fullRefs, VideoContent{
			Type: "video_url", Role: "reference_video",
			VideoURL: &VideoContentURL{URL: "https://cdn.example.com/motion.mp4"}, DurationSeconds: &d,
		})
	}
	for range 10 {
		fullRefs = append(fullRefs, VideoContent{
			Type: "audio_url", Role: "reference_audio",
			AudioURL: &VideoContentURL{URL: "https://cdn.example.com/voice.mp3"},
		})
	}
	audioOff := false
	refReq, err := normalizeVideoCreateRequest(&VideoCreateRequest{
		Model: VideoModelHappyWan, Prompt: "多模态参考成片", Duration: 12,
		Resolution: VideoResolution1080P, Ratio: "16:9", GenerateAudio: &audioOff, Content: fullRefs,
	})
	require.NoError(t, err)
	require.Equal(t, videoAbilityReferenceToVideo, refReq.AbilityCode)
	require.Equal(t, 50, refReq.ReferenceVideoSeconds)
	require.True(t, a.CompatibleRequest(refReq))
	refBody := a.BuildCreateBody(refReq, a.UpstreamModel(nil, refReq))
	require.Len(t, refBody["images"], 50)
	require.Len(t, refBody["videos"], 10)
	require.Len(t, refBody["audios"], 10)
	require.Equal(t, false, refBody["generate_audio"])

	// 超出上限必须拒绝（51 图、11 视频、11 音频、单段参考视频 46s、仅音频参考）。
	_, err = normalizeVideoCreateRequest(&VideoCreateRequest{
		Model: VideoModelHappyWan, Prompt: "too many images", Duration: 5,
		Content: append(append([]VideoContent(nil), fullRefs[:50]...), VideoContent{
			Type: "image_url", Role: "reference_image", ImageURL: &VideoContentURL{URL: "https://cdn/extra.png"},
		}),
	})
	require.Error(t, err)
	dur46 := 46.0
	_, err = normalizeVideoCreateRequest(&VideoCreateRequest{
		Model: VideoModelHappyWan, Prompt: "video too long", Duration: 5,
		Content: []VideoContent{{
			Type: "video_url", Role: "reference_video",
			VideoURL: &VideoContentURL{URL: "https://cdn/long.mp4"}, DurationSeconds: &dur46,
		}},
	})
	require.Error(t, err)
	_, err = normalizeVideoCreateRequest(&VideoCreateRequest{
		Model: VideoModelHappyWan, Prompt: "audio only", Duration: 5,
		Content: []VideoContent{{
			Type: "audio_url", Role: "reference_audio", AudioURL: &VideoContentURL{URL: "https://cdn/a.mp3"},
		}},
	})
	require.Error(t, err)

	// 首帧 / 首尾帧在 xingguang 渠道闸门拒绝。
	firstFrameReq, err := normalizeVideoCreateRequest(&VideoCreateRequest{
		Model: VideoModelHappyWan, Prompt: "首帧", Duration: 5,
		Content: []VideoContent{{
			Type: "image_url", Role: "first_frame", ImageURL: &VideoContentURL{URL: "https://cdn/start.png"},
		}},
	})
	require.NoError(t, err)
	require.Equal(t, videoAbilityImageToVideo, firstFrameReq.AbilityCode)
	require.False(t, a.CompatibleRequest(firstFrameReq), "xingguang 无首帧协议字段，渠道闸门应拒绝")

	startEndReq, err := normalizeVideoCreateRequest(&VideoCreateRequest{
		Model: VideoModelHappyWan, Prompt: "首尾帧", Duration: 5,
		Content: []VideoContent{
			{Type: "image_url", Role: "first_frame", ImageURL: &VideoContentURL{URL: "https://cdn/start.png"}},
			{Type: "image_url", Role: "last_frame", ImageURL: &VideoContentURL{URL: "https://cdn/end.png"}},
		},
	})
	require.NoError(t, err)
	require.Equal(t, videoAbilityStartEndToVideo, startEndReq.AbilityCode)
	require.False(t, a.CompatibleRequest(startEndReq), "xingguang 无首尾帧协议字段，渠道闸门应拒绝")
}

// 端到端锁死 HappyWan 在 xingguang 的全链路：POST /v1/videos/generations、
// 完整保留 videoprep_ 前缀任务号、GET /v1/videos/{id} 轮询、GET /v1/videos/{id}/content 带鉴权回捞。
func TestXingguangHappyWanCreateAndPollLifecycle(t *testing.T) {
	var createPath string
	var createBody map[string]any
	var pollPaths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer sk-xing-hw", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/videos/generations":
			createPath = r.URL.Path
			require.NoError(t, json.NewDecoder(r.Body).Decode(&createBody))
			_, _ = w.Write([]byte(`{"id":"videoprep_hw_001","object":"video","status":"queued"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/videos/videoprep_hw_001":
			pollPaths = append(pollPaths, r.URL.Path)
			_, _ = w.Write([]byte(`{"id":"videoprep_hw_001","status":"completed","progress":100}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	account := &Account{
		ID: 88, Platform: PlatformVideo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key":       "sk-xing-hw",
			"model_mapping": map[string]any{VideoModelHappyWan: "happywan"},
		},
		Extra: map[string]any{
			VideoProviderExtraKey: videoProviderXingguang,
			"base_url":            server.URL,
			"api_path":            videoDefaultAPIPath,
			"poll_interval_ms":    1,
		},
	}
	audioOn := true
	normalized, err := normalizeVideoCreateRequest(&VideoCreateRequest{
		Model: VideoModelHappyWan, Prompt: "海面日出", Duration: 10,
		Resolution: VideoResolution1080P, Ratio: "16:9", GenerateAudio: &audioOn,
		Content: []VideoContent{
			{Type: "image_url", Role: "reference_image", ImageURL: &VideoContentURL{URL: "https://cdn.example.com/scene.jpg"}},
			{Type: "audio_url", Role: "reference_audio", AudioURL: &VideoContentURL{URL: "https://cdn.example.com/waves.mp3"}},
		},
	})
	require.NoError(t, err)
	upstreamModel := videoUpstreamModelForAccount(account, normalized)
	upstreamBody := videoUpstreamBodyForAccount(account, normalized, upstreamModel)

	taskRepo := &xingguangPollTaskRepoStub{task: &VideoTask{PublicID: "video_hw_1", Status: VideoTaskStatusProcessing}}
	publisher := &xingguangResultPublisherStub{}
	svc := newXingguangPollTestService(taskRepo, publisher)

	created, err := svc.createUpstreamTask(context.Background(), account, upstreamBody)
	require.NoError(t, err)
	require.Equal(t, "/v1/videos/generations", createPath)
	require.Equal(t, "videoprep_hw_001", created.ID, "必须完整保留 videoprep_ 前缀任务号")
	require.Equal(t, "happywan", createBody["model"])
	require.Equal(t, "1080p", createBody["resolution"])
	require.Equal(t, float64(10), createBody["duration"])
	require.Equal(t, true, createBody["generate_audio"])
	require.Equal(t, []any{"https://cdn.example.com/scene.jpg"}, createBody["images"])
	require.Equal(t, []any{"https://cdn.example.com/waves.mp3"}, createBody["audios"])

	input := xingguangPollTestInput(account)
	input.UpstreamBody = upstreamBody
	require.NoError(t, svc.pollLifecycle(input, created.ID))
	require.Equal(t, []string{"/v1/videos/videoprep_hw_001"}, pollPaths)
	require.Equal(t, VideoTaskStatusCompleted, taskRepo.task.Status)
	require.Equal(t, []string{server.URL + "/v1/videos/videoprep_hw_001/content"}, publisher.urls)
	require.Equal(t, []string{"Bearer sk-xing-hw"}, publisher.auths)
}
