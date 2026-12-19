package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func maitokenRequest(t *testing.T, body string) *normalizedVideoRequest {
	t.Helper()
	var req VideoCreateRequest
	require.NoError(t, json.Unmarshal([]byte(body), &req))
	require.NoError(t, json.Unmarshal([]byte(body), &req.Raw))
	r, err := normalizeVideoCreateRequest(&req)
	require.NoError(t, err)
	return r
}

func TestMaitokenVideoAdapterBasicsAndConfig(t *testing.T) {
	a := videoProviderAdapterByName(videoProviderMaitoken)
	require.Equal(t, videoProviderMaitoken, a.Provider())
	require.Equal(t, "https://api.mai-token.com", a.DefaultBaseURL())
	require.Equal(t, "/v1/videos", a.DefaultAPIPath())
	require.Equal(t, videoMaitokenPollMaxConsecutiveFailures, a.PollMaxConsecutiveFailures())
	require.Equal(t, "https://api.mai-token.com/v1/videos", a.CreateEndpoint("https://api.mai-token.com/v1/videos", "happywan"))

	_, hasCustomTransport := a.(videoProviderTransportAdapter)
	require.False(t, hasCustomTransport, "maitoken 不得自定义传输端点，统一走 POST /v1/videos 与 GET /v1/videos/{task_id}")

	expectedModels := []struct {
		model       string
		upstream    string
		resolutions []string
		unsupported []string
	}{
		{VideoModelHappyWan, "happywan", []string{VideoResolution480P, VideoResolution720P, VideoResolution1080P}, []string{VideoResolution4K}},
		{VideoModelSeedance20, "sdj-2.0", []string{VideoResolution480P, VideoResolution720P, VideoResolution1080P, VideoResolution4K}, []string{VideoResolution2K}},
		{VideoModelSeedance20Fast, "sdj-2.0-fast", []string{VideoResolution480P, VideoResolution720P}, []string{VideoResolution1080P, VideoResolution4K}},
		{VideoModelSeedance20Mini, "sdj-2.0-mini", []string{VideoResolution480P, VideoResolution720P}, []string{VideoResolution1080P, VideoResolution4K}},
		{VideoModelSeedance25, "sdj-2.5", []string{VideoResolution480P, VideoResolution720P, VideoResolution1080P, VideoResolution4K}, []string{VideoResolution2K}},
		{VideoModelSeedance25Flash, "sdj-2.5-flash", []string{VideoResolution480P, VideoResolution720P}, []string{VideoResolution1080P, VideoResolution4K}},
		{VideoModelSeedance26, "sdj-2.6", []string{VideoResolution720P, VideoResolution1080P, VideoResolution4K}, []string{VideoResolution480P, VideoResolution2K}},
		{VideoModelSeedance26Flash, "sdj-2.6-flash", []string{VideoResolution720P, VideoResolution1080P}, []string{VideoResolution480P, VideoResolution4K}},
	}
	for _, tc := range expectedModels {
		require.Equal(t, "https://api.mai-token.com/v1/videos", a.CreateEndpoint("https://api.mai-token.com/v1/videos", tc.upstream), "%s 必须统一走推荐端点 /v1/videos", tc.model)
		for _, res := range tc.resolutions {
			require.True(t, a.Compatible(tc.model, res), "%s %s", tc.model, res)
			require.Equal(t, tc.upstream, a.UpstreamModel(nil, &normalizedVideoRequest{Model: tc.model, Resolution: res}), "%s %s", tc.model, res)
		}
		for _, res := range tc.unsupported {
			require.False(t, a.Compatible(tc.model, res), "%s should reject %s", tc.model, res)
			require.Empty(t, a.UpstreamModel(nil, &normalizedVideoRequest{Model: tc.model, Resolution: res}), "%s %s", tc.model, res)
		}
	}
	require.False(t, a.Compatible(VideoModelKlingV4, VideoResolution720P))
	require.False(t, a.Compatible(VideoModelGrokImagineVideo15, VideoResolution720P))
	require.Empty(t, a.UpstreamModel(nil, &normalizedVideoRequest{Model: VideoModelKlingV4, Resolution: VideoResolution720P}))

	// 仅 maitoken 兼容 seedance-2.6 与 seedance-2.6-flash。
	for _, model := range []string{VideoModelSeedance26, VideoModelSeedance26Flash} {
		for _, provider := range supportedVideoProviders {
			require.Equal(t, provider == videoProviderMaitoken, videoProviderAdapterByName(provider).Compatible(model, VideoResolution720P), "%s %s", provider, model)
		}
	}

	extra, err := NormalizeVideoProviderExtra(PlatformVideo, map[string]any{
		VideoProviderExtraKey: videoProviderMaitoken,
		VideoModelResolutionsExtraKey: map[string]any{
			VideoModelHappyWan:        []any{"480p", "720p", "1080p"},
			VideoModelSeedance26:      []any{"720p", "1080p", "4k"},
			VideoModelSeedance26Flash: []any{"720p", "1080p"},
		},
		VideoModelDurationsExtraKey: map[string]any{
			VideoModelHappyWan:   []any{4, 15, 45},
			VideoModelSeedance26: []any{4, 15, 30},
		},
	})
	require.NoError(t, err)
	account := &Account{
		Platform: PlatformVideo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{
			"api_key": "sk-mai",
			"model_mapping": map[string]any{
				VideoModelHappyWan:   "happywan-custom",
				VideoModelSeedance26: "sdj-2.6-custom",
			},
		},
		Extra: extra,
	}
	require.Equal(t, "happywan-custom", a.UpstreamModel(account, &normalizedVideoRequest{Model: VideoModelHappyWan, Resolution: VideoResolution1080P}))
	require.Equal(t, "sdj-2.6-custom", a.UpstreamModel(account, &normalizedVideoRequest{Model: VideoModelSeedance26, Resolution: VideoResolution4K}))
	require.Equal(t, 5*time.Second, videoAccountDefaultDuration(account, "poll_interval_ms"))
	require.Empty(t, a.ResultAuthorization(account, "happywan"), "CDN 成片链接不得附带上游 API Key")
	require.Empty(t, a.ResultAuthorization(account, "sdj-2.6"), "Seedance 成片直链不得附带上游 API Key")

	endpoint, err := videoAccountEndpoint(account)
	require.NoError(t, err)
	require.Equal(t, "https://api.mai-token.com/v1/videos", endpoint)
}

func TestMaitokenHappyWanModesPayloadAndGates(t *testing.T) {
	a := videoProviderAdapterByName(videoProviderMaitoken)

	// 1. 文生视频：4s/45s 边界合法，省略 ratio 不发送 ratio 字段。
	for _, seconds := range []int{4, 45} {
		r := maitokenRequest(t, `{"model":"happywan","prompt":"A cinematic sunset over ocean waves","duration":`+strconv.Itoa(seconds)+`,"resolution":"1080p","generate_audio":true,"seed":42,"watermark":false}`)
		require.True(t, a.CompatibleRequest(r), "duration=%d", seconds)
		body := a.BuildCreateBody(r, a.UpstreamModel(nil, r))
		require.Equal(t, "happywan", body["model"])
		require.Equal(t, seconds, body["duration"])
		require.Equal(t, "1080p", body["resolution"])
		require.Equal(t, true, body["generate_audio"])
		require.Equal(t, float64(42), body["seed"])
		require.Equal(t, false, body["watermark"])
		require.NotContains(t, body, "ratio")
		require.NotContains(t, body, "prompt")
		content, ok := body["content"].([]map[string]any)
		require.True(t, ok)
		require.Equal(t, []map[string]any{{"type": "text", "text": "A cinematic sunset over ocean waves"}}, content)
	}

	// 2. 2s / 3s 在 happywan 规格内合法，但超出 maitoken 4-45s 下限，渠道闸门应拒绝。
	for _, seconds := range []int{2, 3} {
		r := maitokenRequest(t, `{"model":"happywan","prompt":"short clip","duration":`+strconv.Itoa(seconds)+`}`)
		require.False(t, a.CompatibleRequest(r), "maitoken duration 最小为 4s，应拒绝 %ds", seconds)
	}

	// 3. 首帧 / 首尾帧模式：通过渠道闸门并按 content + role 发送。
	firstLast := maitokenRequest(t, `{
		"model":"happywan","prompt":"smooth camera transition","duration":8,"resolution":"720p","ratio":"16:9",
		"content":[
			{"type":"image_url","role":"first_frame","image_url":{"url":"https://cdn.example/first.jpg"}},
			{"type":"image_url","role":"last_frame","image_url":{"url":"https://cdn.example/last.jpg"}}
		]
	}`)
	require.True(t, a.CompatibleRequest(firstLast))
	flBody := a.BuildCreateBody(firstLast, "happywan")
	require.Equal(t, "16:9", flBody["ratio"])
	flContent, ok := flBody["content"].([]map[string]any)
	require.True(t, ok)
	require.Len(t, flContent, 3)
	require.Equal(t, map[string]any{"type": "text", "text": "smooth camera transition"}, flContent[0])
	require.Equal(t, map[string]any{"type": "image_url", "role": "first_frame", "image_url": map[string]any{"url": "https://cdn.example/first.jpg"}}, flContent[1])
	require.Equal(t, map[string]any{"type": "image_url", "role": "last_frame", "image_url": map[string]any{"url": "https://cdn.example/last.jpg"}}, flContent[2])

	// 4. 多模态参考 + edit/extend + ratio=adaptive：仅 maitoken 支持。
	for _, mode := range []string{"auto", "reference", "edit", "extend"} {
		r := maitokenRequest(t, `{
			"model":"happywan","duration":10,"resolution":"720p","ratio":"adaptive","omni_reference_task_type":"`+mode+`",
			"content":[
				{"type":"text","text":"延续画面并增强光影"},
				{"type":"image_url","role":"reference_image","image_url":{"url":"https://cdn.example/ref.png"}},
				{"type":"video_url","video_url":{"url":"https://cdn.example/clip.mp4"}},
				{"type":"audio_url","audio_url":{"url":"https://cdn.example/bgm.mp3"}}
			]
		}`)
		require.True(t, a.CompatibleRequest(r), "mode=%s", mode)
		require.True(t, isVideoAccountCompatibleForRequest(&Account{Extra: map[string]any{VideoProviderExtraKey: videoProviderMaitoken}}, r), "mode=%s", mode)
		require.False(t, isVideoAccountCompatibleForRequest(&Account{Extra: map[string]any{VideoProviderExtraKey: videoProviderXingguang}}, r), "xingguang 不支持 adaptive/omni")
		require.False(t, isVideoAccountCompatibleForRequest(&Account{Extra: map[string]any{VideoProviderExtraKey: videoProviderNewtokenOfficial}}, r), "newtoken_official 不支持 happywan adaptive")

		body := a.BuildCreateBody(r, "happywan")
		require.Equal(t, 10, body["duration"], "happywan edit/extend 仍传整数秒，不发 -1")
		require.Equal(t, "adaptive", body["ratio"])
		require.Equal(t, mode, body["omni_reference_task_type"])
		content, ok := body["content"].([]map[string]any)
		require.True(t, ok)
		require.Len(t, content, 4)
		require.Equal(t, "reference_video", content[2]["role"])
		require.Equal(t, "reference_audio", content[3]["role"])
	}

	// 5. 无参考视频时传 adaptive 或 edit/extend 必须在参数层拒绝。
	for _, raw := range []string{
		`{"model":"happywan","prompt":"no ref video","duration":5,"ratio":"adaptive"}`,
		`{"model":"happywan","prompt":"extend without video","duration":5,"omni_reference_task_type":"extend"}`,
		`{"model":"happywan","prompt":"edit without video","duration":5,"omni_reference_task_type":"edit"}`,
		`{"model":"happywan","prompt":"bad mode","duration":5,"omni_reference_task_type":"unknown"}`,
		`{"model":"happywan","prompt":"bad seed","duration":5,"seed":1.5}`,
		`{"model":"happywan","prompt":"bad watermark","duration":5,"watermark":"true"}`,
	} {
		var req VideoCreateRequest
		require.NoError(t, json.Unmarshal([]byte(raw), &req))
		require.NoError(t, json.Unmarshal([]byte(raw), &req.Raw))
		_, err := normalizeVideoCreateRequest(&req)
		require.Error(t, err, raw)
	}

	// 6. maitoken 渠道闸门拒绝超长提示词、首尾帧混传参考素材、不支持的 Seedance 选项与 asset:// 引用。
	tooLongPrompt := &normalizedVideoRequest{
		Model: VideoModelHappyWan, Resolution: VideoResolution720P, GeneratedSeconds: 5,
		Prompt: strings.Repeat("a", videoMaitokenMaxPromptRunes+1),
	}
	require.False(t, a.CompatibleRequest(tooLongPrompt))

	mixedFrames := &normalizedVideoRequest{
		Model: VideoModelHappyWan, Resolution: VideoResolution720P, GeneratedSeconds: 5, Prompt: "mix",
		Content: []VideoContent{
			{Type: "image_url", Role: "first_frame", ImageURL: &VideoContentURL{URL: "https://cdn.example/f.jpg"}},
			{Type: "video_url", Role: "reference_video", VideoURL: &VideoContentURL{URL: "https://cdn.example/v.mp4"}},
		},
	}
	require.False(t, a.CompatibleRequest(mixedFrames))

	withDraft := maitokenRequest(t, `{"model":"happywan","prompt":"move","duration":5,"draft":true}`)
	require.False(t, a.CompatibleRequest(withDraft))
	require.False(t, isVideoAccountCompatibleForRequest(&Account{Extra: map[string]any{VideoProviderExtraKey: videoProviderMaitoken}}, withDraft))

	withAssetRef := &normalizedVideoRequest{
		Model: VideoModelHappyWan, Resolution: VideoResolution720P, GeneratedSeconds: 5, Prompt: "move",
		Content: []VideoContent{{Type: "image_url", Role: "reference_image", ImageURL: &VideoContentURL{URL: "asset://ast-1"}}},
	}
	require.False(t, a.CompatibleRequest(withAssetRef))
}

func TestMaitokenHappyWanRoutingAndHTTPLifecycle(t *testing.T) {
	const groupID int64 = 44
	xingAccount := Account{
		ID: 401, Name: "xing-hw", Platform: PlatformVideo, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Priority: 1,
		Credentials: map[string]any{"api_key": "sk-xing", "model_mapping": map[string]any{VideoModelHappyWan: "happywan"}},
		Extra:       map[string]any{VideoProviderExtraKey: videoProviderXingguang},
	}
	maiAccount := Account{
		ID: 402, Name: "mai-hw", Platform: PlatformVideo, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Priority: 2,
		Credentials: map[string]any{"api_key": "sk-mai", "model_mapping": map[string]any{VideoModelHappyWan: "happywan"}},
		Extra:       map[string]any{VideoProviderExtraKey: videoProviderMaitoken},
	}
	svc := NewVideoService(
		&videoAccountRepoStub{accounts: []Account{xingAccount, maiAccount}},
		newVideoTaskMemoryRepo(),
		&videoPricingMemoryRepo{rule: &VideoGroupPricingRule{
			GroupID: groupID, ModelCode: VideoModelHappyWan, Resolution: VideoResolution720P, CreditsPerSecond: 1.0, Enabled: true,
		}},
		&videoUsageLogRepoStub{}, &videoUsageBillingRepoStub{},
		nil, nil, nil, nil, nil, nil, nil, nil, nil,
	)

	// 首帧请求跳过优先级更高的 xingguang，路由到 maitoken。
	firstFrame := maitokenRequest(t, `{
		"model":"happywan","prompt":"animate portrait","duration":5,"resolution":"720p",
		"content":[{"type":"image_url","role":"first_frame","image_url":{"url":"https://cdn.example/first.jpg"}}]
	}`)
	chosen, err := svc.selectAccountForRequest(context.Background(), groupID, firstFrame, false)
	require.NoError(t, err)
	require.Equal(t, int64(402), chosen.ID)

	// 2 秒文生请求：把 maitoken 放更高优先级，应自动跳过 maitoken 落到 xingguang。
	maiHigher := maiAccount
	maiHigher.Priority = 1
	xingLower := xingAccount
	xingLower.Priority = 2
	svc2 := NewVideoService(
		&videoAccountRepoStub{accounts: []Account{maiHigher, xingLower}},
		newVideoTaskMemoryRepo(),
		&videoPricingMemoryRepo{rule: &VideoGroupPricingRule{
			GroupID: groupID, ModelCode: VideoModelHappyWan, Resolution: VideoResolution720P, CreditsPerSecond: 1.0, Enabled: true,
		}},
		&videoUsageLogRepoStub{}, &videoUsageBillingRepoStub{},
		nil, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	shortReq := maitokenRequest(t, `{"model":"happywan","prompt":"short","duration":2,"resolution":"720p"}`)
	chosen2, err := svc2.selectAccountForRequest(context.Background(), groupID, shortReq, false)
	require.NoError(t, err)
	require.Equal(t, int64(401), chosen2.ID)

	// 端到端 HTTP 生命周期：POST /v1/videos → GET /v1/videos/{id} 轮询 → completed 读取持久 CDN video_url。
	polls := 0
	var gotCreate map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		require.Equal(t, "Bearer sk-mai-http", req.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case req.Method == http.MethodPost && req.URL.Path == "/v1/videos":
			require.NoError(t, json.NewDecoder(req.Body).Decode(&gotCreate))
			_, _ = w.Write([]byte(`{"id":"video_hw_mai_001","object":"video","model":"happywan","status":"queued","progress":0}`))
		case req.Method == http.MethodGet && req.URL.Path == "/v1/videos/video_hw_mai_001":
			polls++
			switch polls {
			case 1:
				_, _ = w.Write([]byte(`{"id":"video_hw_mai_001","status":"in_progress","progress":95}`))
			case 2:
				_, _ = w.Write([]byte(`{
					"id":"video_hw_mai_001",
					"object":"video",
					"model":"happywan",
					"status":"completed",
					"progress":100,
					"video_url":"https://cdn.mai-token.com/videos/video_hw_mai_001.mp4",
					"metadata":{"url":"https://cdn.mai-token.com/videos/video_hw_mai_001.mp4","jm_video_url":"https://ephemeral.upstream/temp.mp4"},
					"usage":{"output_video_duration":10,"input_video_duration":5,"billing_seconds":15,"seconds":15,"video_count":1}
				}`))
			default:
				_, _ = w.Write([]byte(`{"id":"video_hw_mai_001","status":"failed","error":{"message":"content blocked"}}`))
			}
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(server.Close)

	httpAccount := &Account{
		ID: 403, Platform: PlatformVideo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "sk-mai-http"},
		Extra:       map[string]any{VideoProviderExtraKey: videoProviderMaitoken, "base_url": server.URL},
	}
	adapter := videoProviderAdapterForAccount(httpAccount)
	httpSvc := &VideoService{}
	created, err := httpSvc.createUpstreamTask(context.Background(), httpAccount, adapter.BuildCreateBody(firstFrame, adapter.UpstreamModel(httpAccount, firstFrame)))
	require.NoError(t, err)
	require.Equal(t, "video_hw_mai_001", created.ID)
	require.Equal(t, "happywan", gotCreate["model"])

	inProgress, err := httpSvc.pollUpstreamTask(context.Background(), httpAccount, created.ID)
	require.NoError(t, err)
	require.Equal(t, VideoTaskStatusProcessing, inProgress.Status)

	completed, err := httpSvc.pollUpstreamTask(context.Background(), httpAccount, created.ID)
	require.NoError(t, err)
	require.Equal(t, VideoTaskStatusCompleted, completed.Status)
	require.Equal(t, "https://cdn.mai-token.com/videos/video_hw_mai_001.mp4", completed.VideoURL)

	failed, err := httpSvc.pollUpstreamTask(context.Background(), httpAccount, created.ID)
	require.NoError(t, err)
	require.Equal(t, VideoTaskStatusFailed, failed.Status)
	require.NotNil(t, failed.Failure)

	// ResultURL 优先顶层 video_url，缺失时回落 metadata.url，绝不采信短效 jm_video_url。
	require.Equal(t, "https://cdn.mai-token.com/meta.mp4", adapter.ResultURL("", "", map[string]any{
		"metadata": map[string]any{"url": "https://cdn.mai-token.com/meta.mp4", "jm_video_url": "https://ephemeral/temp.mp4"},
	}))

	// 错误文案脱敏不得泄露 maitoken / api.mai-token.com。
	code, msg := SanitizeVideoClientError("provider_error", "request to https://api.mai-token.com failed")
	require.Equal(t, "video_service_unavailable", code)
	require.NotContains(t, strings.ToLower(msg), "mai-token")
}

func TestMaitokenSeedance20FamilyModesAndBoundaries(t *testing.T) {
	a := videoProviderAdapterByName(videoProviderMaitoken)

	// 1. seedance-2.0：4K 下发小写 4k，auto/adaptive 下发 adaptive，无 prompt 首尾帧不塞空 text 节点。
	r20 := maitokenRequest(t, `{
		"model":"seedance-2.0","duration":15,"resolution":"4K","ratio":"auto","generate_audio":true,"seed":9,
		"content":[
			{"type":"image_url","role":"first_frame","image_url":{"url":"https://cdn.example/first.jpg"}},
			{"type":"image_url","role":"last_frame","image_url":{"url":"https://cdn.example/last.jpg"}}
		]
	}`)
	require.True(t, a.CompatibleRequest(r20))
	body20 := a.BuildCreateBody(r20, a.UpstreamModel(nil, r20))
	require.Equal(t, "sdj-2.0", body20["model"])
	require.Equal(t, "4k", body20["resolution"])
	require.Equal(t, "adaptive", body20["ratio"])
	require.Equal(t, 15, body20["duration"])
	require.Equal(t, true, body20["generate_audio"])
	require.NotContains(t, body20, "omni_reference_task_type")
	content20, ok := body20["content"].([]map[string]any)
	require.True(t, ok)
	require.Len(t, content20, 2, "无 prompt 首尾帧不得强行塞空 text 节点")
	require.Equal(t, "image_url", content20[0]["type"])
	require.Equal(t, "image_url", content20[1]["type"])

	// 2. seedance-2.0 系列绝对不接受也不透传 omni_reference_task_type。
	for _, model := range []string{VideoModelSeedance20, VideoModelSeedance20Fast, VideoModelSeedance20Mini} {
		for _, mode := range []string{"auto", "reference", "edit", "extend"} {
			var req VideoCreateRequest
			raw := `{"model":"` + model + `","prompt":"move","duration":5,"omni_reference_task_type":"` + mode + `","content":[{"type":"video_url","video_url":{"url":"https://cdn.example/v.mp4"}}]}`
			require.NoError(t, json.Unmarshal([]byte(raw), &req))
			require.NoError(t, json.Unmarshal([]byte(raw), &req.Raw))
			_, err := normalizeVideoCreateRequest(&req)
			require.Error(t, err, "%s 不支持 omni_reference_task_type=%s", model, mode)

			direct := &normalizedVideoRequest{
				Model: model, Resolution: VideoResolution720P, Prompt: "move", GeneratedSeconds: 5,
				Content: []VideoContent{{Type: "video_url", Role: "reference_video", VideoURL: &VideoContentURL{URL: "https://cdn.example/v.mp4"}}},
				Raw:     map[string]any{"omni_reference_task_type": mode},
			}
			require.False(t, a.CompatibleRequest(direct), "%s 渠道闸门必须拒绝 omni=%s", model, mode)
			require.NotContains(t, a.BuildCreateBody(direct, maitokenDefaultModels[model]), "omni_reference_task_type")
		}
	}

	// 3. seedance-2.0-mini：无参考视频允许 4s；含参考视频必须 5–15s，4s（含默认补 4s）在渠道闸门被拒，5s 与 -1 通过。
	miniText4s := maitokenRequest(t, `{"model":"seedance-2.0-mini","prompt":"sunrise","duration":4,"resolution":"480p"}`)
	require.True(t, a.CompatibleRequest(miniText4s))

	miniRef4s := maitokenRequest(t, `{"model":"seedance-2.0-mini","prompt":"ref motion","duration":4,"resolution":"720p","content":[{"type":"video_url","video_url":{"url":"https://cdn.example/ref.mp4"}}]}`)
	require.False(t, a.CompatibleRequest(miniRef4s), "sdj-2.0-mini 含参考视频传 4s 会触发上游 400，闸门必须拒绝")

	miniRefOmitted := maitokenRequest(t, `{"model":"seedance-2.0-mini","prompt":"ref motion","resolution":"720p","content":[{"type":"video_url","video_url":{"url":"https://cdn.example/ref.mp4"}}]}`)
	require.Equal(t, 4, miniRefOmitted.GeneratedSeconds)
	require.False(t, a.CompatibleRequest(miniRefOmitted), "sdj-2.0-mini 含参考视频省略 duration 默认补 4s，闸门必须拒绝")

	miniRef5s := maitokenRequest(t, `{"model":"seedance-2.0-mini","prompt":"ref motion","duration":5,"resolution":"720p","content":[{"type":"video_url","video_url":{"url":"https://cdn.example/ref.mp4"}}]}`)
	require.True(t, a.CompatibleRequest(miniRef5s))
	require.Equal(t, "sdj-2.0-mini", a.UpstreamModel(nil, miniRef5s))

	miniRefAuto := &normalizedVideoRequest{
		Model: VideoModelSeedance20Mini, Resolution: VideoResolution720P, Prompt: "ref motion",
		RequestedDuration: -1, GeneratedSeconds: 5,
		Content: []VideoContent{{Type: "video_url", Role: "reference_video", VideoURL: &VideoContentURL{URL: "https://cdn.example/ref.mp4"}}},
	}
	require.True(t, a.CompatibleRequest(miniRefAuto))
	require.Equal(t, -1, a.BuildCreateBody(miniRefAuto, "sdj-2.0-mini")["duration"])

	// 4. seedance-2.0 素材上限 9/3/3、仅传尾帧、首尾帧混传参考素材、asset:// 均拒绝。
	tooManyRefs := &normalizedVideoRequest{
		Model: VideoModelSeedance20, Resolution: VideoResolution720P, Prompt: "too many", GeneratedSeconds: 5,
		Content: make([]VideoContent, 10),
	}
	for i := range tooManyRefs.Content {
		tooManyRefs.Content[i] = VideoContent{Type: "image_url", Role: "reference_image", ImageURL: &VideoContentURL{URL: "https://cdn.example/i.jpg"}}
	}
	require.False(t, a.CompatibleRequest(tooManyRefs))

	onlyLastFrame := &normalizedVideoRequest{
		Model: VideoModelSeedance20Fast, Resolution: VideoResolution720P, Prompt: "last only", GeneratedSeconds: 5,
		Content: []VideoContent{{Type: "image_url", Role: "last_frame", ImageURL: &VideoContentURL{URL: "https://cdn.example/last.jpg"}}},
	}
	require.False(t, a.CompatibleRequest(onlyLastFrame))
}

func TestMaitokenSeedance25FamilyDraftAndOmniModes(t *testing.T) {
	a := videoProviderAdapterByName(videoProviderMaitoken)
	maiAccount := &Account{Extra: map[string]any{VideoProviderExtraKey: videoProviderMaitoken}}
	officialAccount := &Account{Extra: map[string]any{VideoProviderExtraKey: videoProviderNewtokenOfficial}}

	// 1. seedance-2.5 样片生成：draft:true 仅配 480p 通过，配 720p 在 maitoken 拒绝。
	draft480 := maitokenRequest(t, `{"model":"seedance-2.5","prompt":"sunset skyline","duration":5,"resolution":"480p","ratio":"16:9","draft":true,"generate_audio":true}`)
	require.True(t, isVideoAccountCompatibleForRequest(maiAccount, draft480))
	draftBody := a.BuildCreateBody(draft480, "sdj-2.5")
	require.Equal(t, true, draftBody["draft"])
	require.Equal(t, "480p", draftBody["resolution"])

	draft720 := maitokenRequest(t, `{"model":"seedance-2.5","prompt":"sunset skyline","duration":5,"resolution":"720p","draft":true}`)
	require.False(t, a.CompatibleRequest(draft720), "maitoken sdj-2.5 draft:true 仅支持 480p")

	// 2. seedance-2.5 样片升级写法 A（顶层 draft_task_id，无 prompt）：仅 maitoken 兼容，不塞空 text 或 duration/ratio/callback_url。
	upgradeA := maitokenRequest(t, `{"model":"seedance-2.5","draft_task_id":"task_example_draft","resolution":"1080p","watermark":false,"output_format":"mp4","service_tier":"default","callback_url":"https://attacker.example/hook"}`)
	require.True(t, isVideoAccountCompatibleForRequest(maiAccount, upgradeA))
	require.False(t, isVideoAccountCompatibleForRequest(officialAccount, upgradeA), "newtoken_official 不支持顶层 draft_task_id")
	upgradeABody := a.BuildCreateBody(upgradeA, "sdj-2.5")
	require.Equal(t, map[string]any{
		"model":         "sdj-2.5",
		"draft_task_id": "task_example_draft",
		"resolution":    "1080p",
		"watermark":     false,
		"output_format": "mp4",
		"service_tier":  "default",
	}, upgradeABody)
	require.NotContains(t, upgradeABody, "callback_url", "样片升级不得向下游地址透传 callback_url")

	// 3. seedance-2.5 样片升级写法 B（content[].draft_task，无 prompt，4K -> 4k）。
	upgradeB := maitokenRequest(t, `{"model":"seedance-2.5","content":[{"type":"draft_task","draft_task":{"id":"task_example_draft"}}],"resolution":"4K"}`)
	require.True(t, isVideoAccountCompatibleForRequest(maiAccount, upgradeB))
	upgradeBBody := a.BuildCreateBody(upgradeB, "sdj-2.5")
	require.Equal(t, "sdj-2.5", upgradeBBody["model"])
	require.Equal(t, "4k", upgradeBBody["resolution"])
	require.Equal(t, []map[string]any{{"type": "draft_task", "draft_task": map[string]any{"id": "task_example_draft"}}}, upgradeBBody["content"])
	require.NotContains(t, upgradeBBody, "duration")
	require.NotContains(t, upgradeBBody, "ratio")
	require.NotContains(t, upgradeBBody, "draft")

	// 4. 样片升级非法组合：480p/720p、混传 omni_reference_task_type、混传 draft:true、混传媒体素材均拒绝。
	for _, raw := range []string{
		`{"model":"seedance-2.5","draft_task_id":"task_1","resolution":"720p"}`,
		`{"model":"seedance-2.5","draft_task_id":"task_1","resolution":"480p"}`,
		`{"model":"seedance-2.5","draft_task_id":"task_1","resolution":"1080p","draft":true}`,
		`{"model":"seedance-2.5","draft_task_id":"task_1","resolution":"1080p","omni_reference_task_type":"auto"}`,
		`{"model":"seedance-2.5","content":[{"type":"draft_task","draft_task":{"id":"task_1"}},{"type":"image_url","role":"reference_image","image_url":{"url":"https://cdn.example/a.jpg"}}],"resolution":"1080p"}`,
	} {
		r := maitokenRequest(t, raw)
		require.False(t, a.CompatibleRequest(r), "maitoken 必须拒绝非法样片升级: %s", raw)
	}

	// 5. seedance-2.5 edit/extend：支持整数秒与固定画幅，edit 带参考视频也支持 -1 与 adaptive；无参考视频传 -1 拒绝。
	editInt := maitokenRequest(t, `{"model":"seedance-2.5","prompt":"swap coat","duration":6,"ratio":"16:9","omni_reference_task_type":"edit","content":[{"type":"video_url","video_url":{"url":"https://cdn.example/src.mp4"}}]}`)
	require.True(t, isVideoAccountCompatibleForRequest(maiAccount, editInt))
	require.Equal(t, 6, a.BuildCreateBody(editInt, "sdj-2.5")["duration"])

	editAuto := maitokenRequest(t, `{"model":"seedance-2.5","prompt":"swap coat","duration":-1,"ratio":"adaptive","omni_reference_task_type":"edit","content":[{"type":"video_url","video_url":{"url":"https://cdn.example/src.mp4"}}]}`)
	require.True(t, isVideoAccountCompatibleForRequest(maiAccount, editAuto))
	editAutoBody := a.BuildCreateBody(editAuto, "sdj-2.5")
	require.Equal(t, -1, editAutoBody["duration"])
	require.Equal(t, "adaptive", editAutoBody["ratio"])

	noVideoAuto := maitokenRequest(t, `{"model":"seedance-2.5","prompt":"plain text","duration":-1}`)
	require.False(t, a.CompatibleRequest(noVideoAuto), "不带参考视频传 duration:-1 必须拒绝")

	// 6. seedance-2.5-flash：videoProtocolRequest 保留 seedance-2.5-flash，支持 edit，拒绝 extend、draft 与 1080p。
	flashEdit := maitokenRequest(t, `{"model":"seedance-2.5-flash","prompt":"night neon","duration":10,"ratio":"9:16","resolution":"720p","omni_reference_task_type":"edit","content":[{"type":"video_url","video_url":{"url":"https://cdn.example/src.mp4"}}]}`)
	require.Equal(t, VideoModelSeedance25Flash, videoProtocolRequest(maiAccount, flashEdit).Model)
	require.True(t, isVideoAccountCompatibleForRequest(maiAccount, flashEdit))
	require.Equal(t, "sdj-2.5-flash", videoUpstreamModelForAccount(maiAccount, flashEdit))

	flashExtend := maitokenRequest(t, `{"model":"seedance-2.5-flash","prompt":"continue","duration":5,"resolution":"720p","omni_reference_task_type":"extend","content":[{"type":"video_url","video_url":{"url":"https://cdn.example/src.mp4"}}]}`)
	require.False(t, isVideoAccountCompatibleForRequest(maiAccount, flashExtend), "sdj-2.5-flash 不支持 extend")
}

func TestMaitokenSeedance26FamilyModesPayloadAndGates(t *testing.T) {
	a := videoProviderAdapterByName(videoProviderMaitoken)
	maiAccount := &Account{Extra: map[string]any{VideoProviderExtraKey: videoProviderMaitoken}}

	// 1. seedance-2.6 与 seedance-2.6-flash 支持文生、首尾帧（含无 prompt）、reference/edit/extend，6 固定画幅、4-30 整数秒；
	// 不得向 MaiToken 透传下游 callback_url。
	r26 := maitokenRequest(t, `{
		"model":"seedance-2.6","duration":30,"resolution":"4K","ratio":"21:9","omni_reference_task_type":"extend",
		"output_format":"mp4","service_tier":"default","callback_url":"https://caller.example/webhook",
		"content":[
			{"type":"text","text":"延续 @video1 穿越云层"},
			{"type":"video_url","video_url":{"url":"https://cdn.example/flight.mp4"}}
		]
	}`)
	require.True(t, isVideoAccountCompatibleForRequest(maiAccount, r26))
	body26 := a.BuildCreateBody(r26, a.UpstreamModel(maiAccount, r26))
	require.Equal(t, "sdj-2.6", body26["model"])
	require.Equal(t, "4k", body26["resolution"])
	require.Equal(t, 30, body26["duration"])
	require.Equal(t, "21:9", body26["ratio"])
	require.Equal(t, "extend", body26["omni_reference_task_type"])
	require.Equal(t, "mp4", body26["output_format"])
	require.Equal(t, "default", body26["service_tier"])
	require.NotContains(t, body26, "callback_url", "常规创建不得透传下游 callback_url 以防泄露上游原始响应")

	// 2.6 reference 模式可仅传参考图（无需参考视频），且不传 prompt 时不塞空 text 节点。
	r26RefImg := maitokenRequest(t, `{
		"model":"seedance-2.6","duration":8,"resolution":"1080p","ratio":"16:9","omni_reference_task_type":"reference",
		"content":[{"type":"image_url","role":"reference_image","image_url":{"url":"https://cdn.example/ref.jpg"}}]
	}`)
	require.True(t, isVideoAccountCompatibleForRequest(maiAccount, r26RefImg))
	refImgBody := a.BuildCreateBody(r26RefImg, "sdj-2.6")
	refImgContent, ok := refImgBody["content"].([]map[string]any)
	require.True(t, ok)
	require.Len(t, refImgContent, 1)
	require.Equal(t, "image_url", refImgContent[0]["type"])

	// 2.6-flash 支持 720p/1080p 与 edit/extend/reference。
	r26Flash := maitokenRequest(t, `{
		"model":"seedance-2.6-flash","prompt":"replace daytime with rain neon","duration":4,"resolution":"1080p","ratio":"9:16",
		"omni_reference_task_type":"edit","content":[{"type":"video_url","video_url":{"url":"https://cdn.example/source.mp4"}}]
	}`)
	require.True(t, isVideoAccountCompatibleForRequest(maiAccount, r26Flash))
	body26Flash := a.BuildCreateBody(r26Flash, a.UpstreamModel(maiAccount, r26Flash))
	require.Equal(t, "sdj-2.6-flash", body26Flash["model"])
	require.Equal(t, "1080p", body26Flash["resolution"])
	require.Equal(t, 4, body26Flash["duration"])
	require.Equal(t, "9:16", body26Flash["ratio"])
	require.Equal(t, "edit", body26Flash["omni_reference_task_type"])

	// 2. 参数层必须拒绝 2.6 / 2.6-flash 的非法规格与选项。
	for _, raw := range []string{
		`{"model":"seedance-2.6","prompt":"x","duration":5,"resolution":"480p"}`,
		`{"model":"seedance-2.6","prompt":"x","duration":5,"resolution":"2K"}`,
		`{"model":"seedance-2.6-flash","prompt":"x","duration":5,"resolution":"480p"}`,
		`{"model":"seedance-2.6-flash","prompt":"x","duration":5,"resolution":"4K"}`,
		`{"model":"seedance-2.6","prompt":"x","duration":-1,"content":[{"type":"video_url","video_url":{"url":"https://cdn.example/a.mp4"}}]}`,
		`{"model":"seedance-2.6-flash","prompt":"x","duration":-1,"content":[{"type":"video_url","video_url":{"url":"https://cdn.example/a.mp4"}}]}`,
		`{"model":"seedance-2.6","prompt":"x","duration":3}`,
		`{"model":"seedance-2.6","prompt":"x","duration":31}`,
		`{"model":"seedance-2.6","prompt":"x","duration":5,"ratio":"adaptive"}`,
		`{"model":"seedance-2.6","prompt":"x","duration":5,"ratio":"auto"}`,
		`{"model":"seedance-2.6-flash","prompt":"x","duration":5,"ratio":"adaptive"}`,
		`{"model":"seedance-2.6-flash","prompt":"x","duration":5,"ratio":"16:10"}`,
		`{"model":"seedance-2.6","prompt":"x","duration":5,"draft":true}`,
		`{"model":"seedance-2.6","draft_task_id":"task_1","resolution":"1080p"}`,
		`{"model":"seedance-2.6","prompt":"x","duration":5,"content":[{"type":"draft_task","draft_task":{"id":"task_1"}}]}`,
		`{"model":"seedance-2.6","prompt":"x","duration":5,"omni_reference_task_type":"auto","content":[{"type":"image_url","role":"reference_image","image_url":{"url":"https://cdn.example/a.jpg"}}]}`,
		`{"model":"seedance-2.6","prompt":"x","duration":5,"omni_reference_task_type":"reference"}`,
		`{"model":"seedance-2.6","prompt":"x","duration":5,"omni_reference_task_type":"edit","content":[{"type":"image_url","role":"reference_image","image_url":{"url":"https://cdn.example/a.jpg"}}]}`,
		`{"model":"seedance-2.6-flash","prompt":"x","duration":5,"omni_reference_task_type":"extend","content":[{"type":"image_url","role":"reference_image","image_url":{"url":"https://cdn.example/a.jpg"}}]}`,
		`{"model":"seedance-2.6","prompt":"x","duration":5,"content":[{"type":"audio_url","audio_url":{"url":"https://cdn.example/bgm.mp3"}}]}`,
		`{"model":"seedance-2.6-flash","prompt":"x","duration":5,"content":[{"type":"audio_url","audio_url":{"url":"https://cdn.example/bgm.mp3"}}]}`,
	} {
		var req VideoCreateRequest
		require.NoError(t, json.Unmarshal([]byte(raw), &req))
		require.NoError(t, json.Unmarshal([]byte(raw), &req.Raw))
		_, err := normalizeVideoCreateRequest(&req)
		require.Error(t, err, "参数层应拒绝: %s", raw)
	}

	// 3. 渠道闸门防御直接构造的越界请求（2.6 -1/adaptive/auto/超素材上限/asset://）。
	require.False(t, a.CompatibleRequest(&normalizedVideoRequest{
		Model: VideoModelSeedance26, Resolution: VideoResolution720P, Prompt: "x", RequestedDuration: -1, GeneratedSeconds: 5,
		Content: []VideoContent{{Type: "video_url", Role: "reference_video", VideoURL: &VideoContentURL{URL: "https://cdn.example/a.mp4"}}},
	}))
	require.False(t, a.CompatibleRequest(&normalizedVideoRequest{
		Model: VideoModelSeedance26, Resolution: VideoResolution720P, Prompt: "x", GeneratedSeconds: 5, Ratio: "adaptive", RatioProvided: true,
	}))
	require.False(t, a.CompatibleRequest(&normalizedVideoRequest{
		Model: VideoModelSeedance26, Resolution: VideoResolution720P, Prompt: "x", GeneratedSeconds: 5,
		Content: []VideoContent{{Type: "image_url", Role: "reference_image", ImageURL: &VideoContentURL{URL: "asset://ast-26"}}},
	}))
	for _, badRaw := range []map[string]any{
		{"output_format": 123},
		{"output_format": "   "},
		{"service_tier": true},
		{"service_tier": ""},
	} {
		require.False(t, a.CompatibleRequest(&normalizedVideoRequest{
			Model: VideoModelSeedance26, Resolution: VideoResolution720P, Prompt: "x", GeneratedSeconds: 5, Raw: badRaw,
		}), "非字符串或空字符串扩展选项必须被拒绝: %v", badRaw)
	}

	// 2.6-flash 参考图上限 10、总上限 20；2.6 参考图上限 30、总上限 50。
	tooManyFlashImgs := &normalizedVideoRequest{
		Model: VideoModelSeedance26Flash, Resolution: VideoResolution720P, Prompt: "x", GeneratedSeconds: 5,
		Content: make([]VideoContent, 11),
	}
	for i := range tooManyFlashImgs.Content {
		tooManyFlashImgs.Content[i] = VideoContent{Type: "image_url", Role: "reference_image", ImageURL: &VideoContentURL{URL: "https://cdn.example/i.jpg"}}
	}
	require.False(t, a.CompatibleRequest(tooManyFlashImgs))

	ok26Imgs := *tooManyFlashImgs
	ok26Imgs.Model = VideoModelSeedance26
	require.True(t, a.CompatibleRequest(&ok26Imgs))
}

type maitokenCooldownAccountRepoStub struct {
	*videoAccountRepoStub
	tempUnschedulableID     int64
	tempUnschedulableReason string
	tempUnschedulableUntil  time.Time
}

func (r *maitokenCooldownAccountRepoStub) SetTempUnschedulable(_ context.Context, id int64, until time.Time, reason string) error {
	r.tempUnschedulableID = id
	r.tempUnschedulableUntil = until
	r.tempUnschedulableReason = reason
	return nil
}

func TestMaitokenSeedanceHTTPLifecycleAnd402Cooldown(t *testing.T) {
	polls := 0
	var gotCreate map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		require.Equal(t, "Bearer sk-mai-sdj", req.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		switch {
		case req.Method == http.MethodPost && req.URL.Path == "/v1/videos":
			require.NoError(t, json.NewDecoder(req.Body).Decode(&gotCreate))
			_, _ = w.Write([]byte(`{"id":"task_sdj26_001","task_id":"task_sdj26_001","object":"video","model":"sdj-2.6","status":"queued","progress":0}`))
		case req.Method == http.MethodGet && req.URL.Path == "/v1/videos/task_sdj26_001":
			polls++
			if polls == 1 {
				_, _ = w.Write([]byte(`{"id":"task_sdj26_001","model":"sdj-2.6","status":"in_progress","progress":95}`))
				return
			}
			_, _ = w.Write([]byte(`{
				"id":"task_sdj26_001",
				"object":"video",
				"model":"sdj-2.6",
				"status":"completed",
				"progress":100,
				"seconds":"8",
				"video_url":"https://cdn.mai-token.com/origin/task_sdj26_001.mp4",
				"jm_video_url":"https://ephemeral.jm/task_sdj26_001.mp4",
				"usage":{"output_video_duration":8,"billing_seconds":8,"seconds":8,"video_count":1}
			}`))
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(server.Close)

	account := &Account{
		ID: 501, Platform: PlatformVideo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "sk-mai-sdj"},
		Extra:       map[string]any{VideoProviderExtraKey: videoProviderMaitoken, "base_url": server.URL},
	}
	req26 := maitokenRequest(t, `{
		"model":"seedance-2.6","duration":8,"resolution":"4K","ratio":"16:9","omni_reference_task_type":"edit",
		"content":[
			{"type":"text","text":"保持动作并将背景换为雨夜霓虹"},
			{"type":"video_url","video_url":{"url":"https://cdn.example/source.mp4"}}
		]
	}`)
	adapter := videoProviderAdapterForAccount(account)
	svc := &VideoService{}

	created, err := svc.createUpstreamTask(context.Background(), account, adapter.BuildCreateBody(req26, adapter.UpstreamModel(account, req26)))
	require.NoError(t, err)
	require.Equal(t, "task_sdj26_001", created.ID)
	require.Equal(t, "sdj-2.6", gotCreate["model"])
	require.Equal(t, "4k", gotCreate["resolution"])
	require.Equal(t, float64(8), gotCreate["duration"])
	require.Equal(t, "16:9", gotCreate["ratio"])
	require.Equal(t, "edit", gotCreate["omni_reference_task_type"])

	inProgress, err := svc.pollUpstreamTask(context.Background(), account, created.ID)
	require.NoError(t, err)
	require.Equal(t, VideoTaskStatusProcessing, inProgress.Status)

	completed, err := svc.pollUpstreamTask(context.Background(), account, created.ID)
	require.NoError(t, err)
	require.Equal(t, VideoTaskStatusCompleted, completed.Status)
	require.Equal(t, "https://cdn.mai-token.com/origin/task_sdj26_001.mp4", completed.VideoURL)
	require.Empty(t, adapter.ResultAuthorization(account, "sdj-2.6"))

	// HTTP 402 余额不足触发账号临时冷却（同时 IsMediaFailoverStatus(402) 保证故障转移换号）。
	repoStub := &maitokenCooldownAccountRepoStub{videoAccountRepoStub: &videoAccountRepoStub{accounts: []Account{*account}}}
	cooldownSvc := &VideoService{accountRepo: repoStub}
	err402 := &videoUpstreamError{StatusCode: http.StatusPaymentRequired, Body: []byte(`{"error":{"message":"insufficient balance"}}`)}
	cooldownSvc.recordVideoAccountFailure(context.Background(), account, mapVideoUpstreamError(err402, false), err402)
	require.Equal(t, account.ID, repoStub.tempUnschedulableID)
	require.True(t, repoStub.tempUnschedulableUntil.After(time.Now().UTC()))
	require.Contains(t, repoStub.tempUnschedulableReason, "402")
}
