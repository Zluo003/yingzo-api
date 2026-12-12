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

	for _, res := range []string{VideoResolution480P, VideoResolution720P, VideoResolution1080P} {
		require.True(t, a.Compatible(VideoModelHappyWan, res), res)
	}
	require.False(t, a.Compatible(VideoModelHappyWan, VideoResolution4K))
	require.False(t, a.Compatible(VideoModelSeedance25, VideoResolution720P))
	require.False(t, a.Compatible(VideoModelKlingV4, VideoResolution720P))

	require.Equal(t, "happywan", a.UpstreamModel(nil, &normalizedVideoRequest{Model: VideoModelHappyWan, Resolution: VideoResolution720P}))
	require.Empty(t, a.UpstreamModel(nil, &normalizedVideoRequest{Model: VideoModelSeedance20, Resolution: VideoResolution720P}))

	extra, err := NormalizeVideoProviderExtra(PlatformVideo, map[string]any{
		VideoProviderExtraKey:         videoProviderMaitoken,
		VideoModelResolutionsExtraKey: map[string]any{VideoModelHappyWan: []any{"480p", "720p", "1080p"}},
		VideoModelDurationsExtraKey:   map[string]any{VideoModelHappyWan: []any{4, 15, 45}},
	})
	require.NoError(t, err)
	account := &Account{
		Platform: PlatformVideo, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"api_key": "sk-mai", "model_mapping": map[string]any{VideoModelHappyWan: "happywan-custom"}},
		Extra:       extra,
	}
	require.Equal(t, "happywan-custom", a.UpstreamModel(account, &normalizedVideoRequest{Model: VideoModelHappyWan, Resolution: VideoResolution1080P}))
	require.Equal(t, 5*time.Second, videoAccountDefaultDuration(account, "poll_interval_ms"))
	require.Empty(t, a.ResultAuthorization(account, "happywan"), "CDN 成片链接不得附带上游 API Key")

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
