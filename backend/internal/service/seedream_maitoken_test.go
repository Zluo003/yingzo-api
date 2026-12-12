package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func seedreamMaitokenTestAccount(id int64, priority int) Account {
	a := midjourneyTestAccount(id)
	a.Priority = priority
	a.Credentials = map[string]any{"api_key": "sk-maitoken-secret"}
	a.Extra["image_provider"] = SeedreamProviderMaitoken
	_ = normalizeSeedreamAccount(&a)
	return a
}

func TestSeedreamMaitokenAccountNormalizationAndDiscovery(t *testing.T) {
	a := seedreamMaitokenTestAccount(21, 1)
	require.True(t, a.IsSeedream())
	require.True(t, a.IsImageAccount())
	require.Equal(t, SeedreamMaitokenBaseURL, a.GetCredential("base_url"))
	require.Equal(t, map[string]string{
		SeedreamProModel:   "seedream-5.0-pro",
		SeedreamFlashModel: "seedream-5.0-flash",
		Seedream55Model:    "seedream-5.5",
	}, a.GetModelMapping())
	require.False(t, a.SupportsOpenAIImageCapability(OpenAIImagesCapabilityBasic))
	require.False(t, a.SupportsOpenAIEndpointCapability(OpenAIEndpointCapabilityResponses))
	require.Len(t, discoverAgentModels([]Account{a}), 3)

	// 兼容 /v1 尾缀，拒绝更深路径或非 HTTPS 地址。
	a.Credentials["base_url"] = "https://api.mai-token.com/v1/"
	require.NoError(t, normalizeSeedreamAccount(&a))
	require.Equal(t, "https://api.mai-token.com/v1", a.GetCredential("base_url"))

	a.Credentials["base_url"] = "https://api.mai-token.com/v1/images"
	require.Error(t, normalizeSeedreamAccount(&a))
	a.Credentials["base_url"] = "http://api.mai-token.com"
	require.Error(t, normalizeSeedreamAccount(&a))
}

func TestSeedreamMaitokenAspectPixelTableInvariants(t *testing.T) {
	for _, tier := range []string{"1K", "1.5K", "2K"} {
		expectedBillingTier := "1K"
		if tier == "2K" {
			expectedBillingTier = "2K"
		}
		for _, ratio := range SeedreamAspectRatios {
			pixels, ok := maitokenSeedreamAspectPixels[tier][ratio]
			require.True(t, ok, "tier=%s ratio=%s missing", tier, ratio)
			m := seedreamPixels.FindStringSubmatch(pixels)
			require.NotNil(t, m, "invalid pixels %s", pixels)
			w, err := strconv.ParseInt(m[1], 10, 64)
			require.NoError(t, err)
			h, err := strconv.ParseInt(m[2], 10, 64)
			require.NoError(t, err)
			area := w * h
			require.GreaterOrEqual(t, area, int64(921600), "tier=%s ratio=%s pixels=%s", tier, ratio, pixels)
			require.LessOrEqual(t, area, int64(4624220), "tier=%s ratio=%s pixels=%s", tier, ratio, pixels)
			require.Zero(t, w%16, "width should align to 16: %s", pixels)
			require.Zero(t, h%16, "height should align to 16: %s", pixels)
			// 宽高比精确匹配。
			ratioParts := strings.Split(ratio, ":")
			rw, _ := strconv.ParseInt(ratioParts[0], 10, 64)
			rh, _ := strconv.ParseInt(ratioParts[1], 10, 64)
			require.Equal(t, w*rh, h*rw, "ratio mismatch for %s -> %s", ratio, pixels)
			// 计费分档同时匹配 5.0 与 5.5 阈值。
			require.Equal(t, expectedBillingTier, seedreamAreaTier(area, seedreamLowPixelLimit(SeedreamProModel)), "5.0 tier mismatch %s %s", tier, pixels)
			require.Equal(t, expectedBillingTier, seedreamAreaTier(area, seedreamLowPixelLimit(Seedream55Model)), "5.5 tier mismatch %s %s", tier, pixels)
		}
	}
}

func TestSeedreamMaitokenPayloadTranslation(t *testing.T) {
	a := seedreamMaitokenTestAccount(22, 1)

	// 1. Seedream 5.5 默认 2K 文生图。
	r, err := ParseSeedreamRequest([]byte(`{"model":"seedream-5-5","prompt":"晨光中的白瓷茶杯"}`))
	require.NoError(t, err)
	payload, upstreamModel, err := buildMaitokenSeedreamPayload(&a, r)
	require.NoError(t, err)
	require.Equal(t, "seedream-5.5", upstreamModel)
	require.Equal(t, map[string]any{
		"model":      "seedream-5.5",
		"prompt":     "晨光中的白瓷茶杯",
		"resolution": "2K",
	}, payload)

	// 2. 比例 + 档位自动换算为 WxH 像素，多参考图映射为 reference_images。
	r, err = ParseSeedreamRequest([]byte(`{
		"model":"seedream-5-5",
		"prompt":"把图1人物放到图2背景",
		"size":"16:9",
		"resolution":"1.5K",
		"image_urls":["https://cdn.example/person.png","https://cdn.example/scene.jpg"]
	}`))
	require.NoError(t, err)
	payload, _, err = buildMaitokenSeedreamPayload(&a, r)
	require.NoError(t, err)
	require.Equal(t, map[string]any{
		"model":            "seedream-5.5",
		"prompt":           "把图1人物放到图2背景",
		"resolution":       "2048x1152",
		"reference_images": []string{"https://cdn.example/person.png", "https://cdn.example/scene.jpg"},
	}, payload)

	// 3. 精确像素直传。
	r, err = ParseSeedreamRequest([]byte(`{"model":"seedream-5-5","prompt":"banner","size":"2048x1024"}`))
	require.NoError(t, err)
	payload, _, err = buildMaitokenSeedreamPayload(&a, r)
	require.NoError(t, err)
	require.Equal(t, "2048x1024", payload["resolution"])

	// 4. 5.5 原生图层拆解：provider_options 携带 layer 与 layer_max_count，auto 省略 resolution 和空 prompt。
	r, err = ParseSeedreamRequest([]byte(`{
		"model":"seedream-5-5",
		"image_urls":["https://cdn.example/poster.png"],
		"layer_decomposition":true,
		"layer_decomposition_options":{"max_images":12}
	}`))
	require.NoError(t, err)
	payload, _, err = buildMaitokenSeedreamPayload(&a, r)
	require.NoError(t, err)
	require.Equal(t, map[string]any{
		"model":            "seedream-5.5",
		"reference_images": []string{"https://cdn.example/poster.png"},
		"provider_options": map[string]any{"layer": true, "layer_max_count": 12},
	}, payload)

	// 5. 5.0 Pro 图层拆解：不发 layer_max_count，发显式 2K resolution。
	r, err = ParseSeedreamRequest([]byte(`{
		"model":"seedream-5-0-pro",
		"image_urls":["https://cdn.example/poster.png"],
		"layer_decomposition":true,
		"size":"2K"
	}`))
	require.NoError(t, err)
	payload, upstreamModel, err = buildMaitokenSeedreamPayload(&a, r)
	require.NoError(t, err)
	require.Equal(t, "seedream-5.0-pro", upstreamModel)
	require.Equal(t, map[string]any{
		"model":            "seedream-5.0-pro",
		"resolution":       "2K",
		"reference_images": []string{"https://cdn.example/poster.png"},
		"provider_options": map[string]any{"layer": true},
	}, payload)
}

func TestSeedreamMaitokenCompatibilityAndMultiProviderRouting(t *testing.T) {
	mai := seedreamMaitokenTestAccount(31, 1)
	apimart := seedreamTestAccount()
	apimart.ID = 32
	apimart.Priority = 2

	svc := &DurableImageService{
		openAI: &OpenAIGatewayService{
			accountRepo: &midjourneyAccountRepo{accounts: []Account{mai, apimart}},
		},
	}

	// 普通 5.5 文生图与公网参考图：优先选中更高优先级的 MaiToken。
	normalReq, err := ParseSeedreamRequest([]byte(`{"model":"seedream-5-5","prompt":"cat","image_urls":["https://cdn.example/a.png"]}`))
	require.NoError(t, err)
	selected, err := svc.seedreamAccounts(context.Background(), &SeedreamSnapshot{GroupID: 9, Request: *normalReq})
	require.NoError(t, err)
	require.Len(t, selected, 2)
	require.Equal(t, int64(31), selected[0].ID)

	// 以下 4 类 MaiToken 不支持的场景，必须跳过 MaiToken 仅返回 APIMart。
	unsupportedPayloads := []struct {
		name string
		body string
	}{
		{"data URI", `{"model":"seedream-5-5","prompt":"edit","image_urls":["data:image/png;base64,iVBORw0KGgo="]}`},
		{"transparent background", `{"model":"seedream-5-5","prompt":"sticker","background":"transparent"}`},
		{"max_images > 30", `{"model":"seedream-5-5","image_urls":["https://cdn.example/p.png"],"layer_decomposition":true,"layer_decomposition_options":{"max_images":31}}`},
		{"text_recognition OCR", `{"model":"seedream-5-5","image_urls":["https://cdn.example/p.png"],"layer_decomposition":true,"layer_decomposition_options":{"max_images":8,"text_recognition":true}}`},
	}
	for _, tc := range unsupportedPayloads {
		t.Run(tc.name, func(t *testing.T) {
			req, parseErr := ParseSeedreamRequest([]byte(tc.body))
			require.NoError(t, parseErr)
			accounts, listErr := svc.seedreamAccounts(context.Background(), &SeedreamSnapshot{GroupID: 9, Request: *req})
			require.NoError(t, listErr)
			require.Len(t, accounts, 1)
			require.Equal(t, int64(32), accounts[0].ID, "应自动跳过 MaiToken 路由到 APIMart")
		})
	}
}

func TestSeedreamMaitokenAsyncExecutionAndLayerNormalization(t *testing.T) {
	mai := seedreamMaitokenTestAccount(41, 1)

	// 1. 完整 HTTP 202 提交 + 多轮轮询 + 5.5 原生图层拆解响应归一化。
	calls := 0
	var sentBody map[string]any
	upstream := &codexModelsHTTPUpstreamStub{do: func(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
		calls++
		require.Equal(t, "Bearer sk-maitoken-secret", req.Header.Get("Authorization"))
		switch calls {
		case 1:
			require.Equal(t, http.MethodPost, req.Method)
			require.Equal(t, "https://api.mai-token.com/v1/images/tasks", req.URL.String())
			require.NoError(t, json.NewDecoder(req.Body).Decode(&sentBody))
			return &http.Response{
				StatusCode: http.StatusAccepted,
				Body:       io.NopCloser(strings.NewReader(`{"id":"task_mai_001","task_id":"task_mai_001","object":"image.generation.task","model":"seedream-5.5","status":"queued","progress":0}`)),
			}, nil
		case 2:
			require.Equal(t, http.MethodGet, req.Method)
			require.Equal(t, "https://api.mai-token.com/v1/images/tasks/task_mai_001", req.URL.String())
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(`{"id":"task_mai_001","status":"in_progress","progress":50,"error":null}`)),
			}, nil
		default:
			require.Equal(t, http.MethodGet, req.Method)
			require.Equal(t, "https://api.mai-token.com/v1/images/tasks/task_mai_001", req.URL.String())
			return &http.Response{
				StatusCode: http.StatusOK,
				Body: io.NopCloser(strings.NewReader(`{
					"id":"task_mai_001",
					"task_id":"task_mai_001",
					"status":"completed",
					"progress":100,
					"error":null,
					"data":[{"url":"https://cdn.mai-token.com/bg.png","size":"1366x768"}],
					"images":[
						{"url":"https://cdn.mai-token.com/bg.png","size":"1366x768","layer":{"background":"opaque","z_index":0,"name":"背景","description":"背景层"}},
						{"url":"https://cdn.mai-token.com/fg.png","size":"600x400","layer":{"background":"transparent","z_index":1,"name":"主体","bounding_box":{"absolute":[10,20,610,420],"normalized":[7,26,447,547]}}}
					],
					"urls":["https://cdn.mai-token.com/bg.png","https://cdn.mai-token.com/fg.png"]
				}`)),
			}, nil
		}
	}}

	s := &DurableImageService{
		openAI: &OpenAIGatewayService{
			accountRepo:  &midjourneyAccountRepo{accounts: []Account{mai}},
			httpUpstream: upstream,
		},
	}
	r, err := ParseSeedreamRequest([]byte(`{
		"model":"seedream-5-5",
		"image_urls":["https://cdn.example/poster.png"],
		"layer_decomposition":true,
		"layer_decomposition_options":{"max_images":8}
	}`))
	require.NoError(t, err)
	capture := &AsyncImageExecution{Quote: &ImageTaskQuote{Usage: UsageLog{Model: Seedream55Model}}}
	status, result, err := s.executeSeedream(context.Background(), &SeedreamSnapshot{GroupID: 9, Request: *r}, midjourneyTestKey(), capture)
	require.NoError(t, err)
	require.Equal(t, 200, status)
	require.Equal(t, 3, calls)
	require.Equal(t, "seedream-5.5", sentBody["model"])
	require.Equal(t, int64(41), capture.Usage.AccountID)
	require.NotNil(t, capture.Usage.UpstreamModel)
	require.Equal(t, "seedream-5.5", *capture.Usage.UpstreamModel)
	require.JSONEq(t, `{
		"model":"seedream-5-5",
		"layer_decomposition":true,
		"data":[
			{"index":0,"url":"https://cdn.mai-token.com/bg.png","size":"1366x768","background":"opaque","layer":{"background":"opaque","z_index":0,"name":"背景","description":"背景层"}},
			{"index":1,"url":"https://cdn.mai-token.com/fg.png","size":"600x400","background":"transparent","layer":{"background":"transparent","z_index":1,"name":"主体","bounding_box":{"absolute":[10,20,610,420],"normalized":[7,26,447,547]}}}
		]
	}`, string(result))

	// 2. 失败终态捕获 error 诊断信息。
	failCalls := 0
	failUpstream := &codexModelsHTTPUpstreamStub{do: func(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
		failCalls++
		if failCalls == 1 {
			return &http.Response{StatusCode: http.StatusAccepted, Body: io.NopCloser(strings.NewReader(`{"id":"task_mai_fail","status":"queued"}`))}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"task_mai_fail","status":"failed","progress":0,"error":"content policy violation"}`))}, nil
	}}
	sFail := &DurableImageService{openAI: &OpenAIGatewayService{accountRepo: &midjourneyAccountRepo{accounts: []Account{mai}}, httpUpstream: failUpstream}}
	failCapture := &AsyncImageExecution{Quote: &ImageTaskQuote{Usage: UsageLog{Model: Seedream55Model}}}
	failStatus, _, failErr := sFail.executeSeedream(context.Background(), &SeedreamSnapshot{GroupID: 9, Request: SeedreamRequest{Model: Seedream55Model, Prompt: "cat", Size: "2K"}}, midjourneyTestKey(), failCapture)
	require.Error(t, failErr)
	require.Equal(t, 502, failStatus)
	require.NotNil(t, failCapture.TaskError)

	// 3. 回退解析 data[] 与 urls[]。
	outData, st, err := normalizeMaitokenSeedreamResult([]byte(`{"status":"completed","data":[{"url":"https://cdn.mai-token.com/only-data.png","size":"2048x2048"}]}`), &SeedreamRequest{Model: Seedream55Model})
	require.NoError(t, err)
	require.Equal(t, "success", st)
	require.JSONEq(t, `{"model":"seedream-5-5","layer_decomposition":false,"data":[{"index":0,"url":"https://cdn.mai-token.com/only-data.png","size":"2048x2048"}]}`, string(outData))

	outURLs, st, err := normalizeMaitokenSeedreamResult([]byte(`{"status":"completed","urls":["https://cdn.mai-token.com/only-url.png"]}`), &SeedreamRequest{Model: Seedream55Model})
	require.NoError(t, err)
	require.Equal(t, "success", st)
	require.JSONEq(t, `{"model":"seedream-5-5","layer_decomposition":false,"data":[{"index":0,"url":"https://cdn.mai-token.com/only-url.png"}]}`, string(outURLs))
}
