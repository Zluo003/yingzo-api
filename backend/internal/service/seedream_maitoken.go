package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

const (
	SeedreamProviderMaitoken        = "maitoken_seedream"
	SeedreamAPIMartBaseURL          = "https://api.apimart.ai"
	SeedreamMaitokenBaseURL         = "https://api.mai-token.com"
	SeedreamMaitokenMaxLayerOutputs = 30
)

// maitokenSeedreamDefaultModels 把网关规范模型名映射为 MaiToken 公开模型名（点号写法）。
var maitokenSeedreamDefaultModels = map[string]string{
	SeedreamProModel:   "seedream-5.0-pro",
	SeedreamFlashModel: "seedream-5.0-flash",
	Seedream55Model:    "seedream-5.5",
}

// maitokenSeedreamAspectPixels 将下游宽高比 + 分辨率档位换算为 MaiToken 支持的精确 WxH 像素：
//   - MaiToken 不支持 ratio / aspect_ratio 字段，自定义比例必须直接传 WxH 到 resolution；
//   - 每组像素严格满足 921,600 ≤ W×H ≤ 4,624,220、宽高比为精确比例且均为 16 的倍数；
//   - 1K / 1.5K 档面积均 ≤ 2,601,123（计入低档），2K 档面积均 > 2,610,000（计入 2K 档），
//     与网关按实际像素面积结算的分档保持严格一致。
var maitokenSeedreamAspectPixels = map[string]map[string]string{
	"1K": {
		"1:1":  "1024x1024",
		"4:3":  "1280x960",
		"3:4":  "960x1280",
		"16:9": "1280x720",
		"9:16": "720x1280",
		"3:2":  "1248x832",
		"2:3":  "832x1248",
		"2:1":  "1408x704",
		"1:2":  "704x1408",
		"21:9": "1568x672",
	},
	"1.5K": {
		"1:1":  "1536x1536",
		"4:3":  "1728x1296",
		"3:4":  "1296x1728",
		"16:9": "2048x1152",
		"9:16": "1152x2048",
		"3:2":  "1872x1248",
		"2:3":  "1248x1872",
		"2:1":  "2176x1088",
		"1:2":  "1088x2176",
		"21:9": "2352x1008",
	},
	"2K": {
		"1:1":  "2048x2048",
		"4:3":  "2304x1728",
		"3:4":  "1728x2304",
		"16:9": "2560x1440",
		"9:16": "1440x2560",
		"3:2":  "2496x1664",
		"2:3":  "1664x2496",
		"2:1":  "2880x1440",
		"1:2":  "1440x2880",
		"21:9": "3024x1296",
	},
}

func seedreamAccountProvider(a *Account) string {
	if a == nil || a.Extra == nil {
		return ""
	}
	provider, _ := a.Extra["image_provider"].(string)
	switch provider {
	case SeedreamProvider, SeedreamProviderMaitoken:
		return provider
	default:
		return ""
	}
}

func seedreamDefaultBaseURL(a *Account) string {
	switch seedreamAccountProvider(a) {
	case SeedreamProviderMaitoken:
		return SeedreamMaitokenBaseURL
	default:
		return SeedreamAPIMartBaseURL
	}
}

func isSeedreamAccountCompatible(a *Account, r *SeedreamRequest) bool {
	if a == nil || r == nil || !a.IsSeedream() || !a.IsSchedulable() {
		return false
	}
	switch seedreamAccountProvider(a) {
	case SeedreamProviderMaitoken:
		return isMaitokenSeedreamCompatible(a, r)
	case SeedreamProvider:
		return true
	default:
		return false
	}
}

// isMaitokenSeedreamCompatible 是 MaiToken Seedream 渠道闸门：
//   - 仅接受公网 HTTP(S) 参考图 URL，不支持 Base64 data: URI；
//   - 文档未暴露 background 参数，非图层拆解的透明背景请求交由其他上游处理；
//   - 5.5 图层拆解 layer_max_count 上限为 30，且不支持 OCR text_recognition 选项。
func isMaitokenSeedreamCompatible(a *Account, r *SeedreamRequest) bool {
	if r == nil || !IsSeedreamModel(r.Model) {
		return false
	}
	if mapping := a.GetModelMapping(); len(mapping) > 0 {
		if strings.TrimSpace(mapping[r.Model]) == "" {
			return false
		}
	}
	for _, rawURL := range r.ImageURLs {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(rawURL)), "data:") {
			return false
		}
	}
	if !r.LayerDecomposition && r.Background == "transparent" {
		return false
	}
	if r.LayerDecomposition && r.LayerDecompositionOptions != nil {
		if r.LayerDecompositionOptions.MaxImages != nil && *r.LayerDecompositionOptions.MaxImages > SeedreamMaitokenMaxLayerOutputs {
			return false
		}
		if r.LayerDecompositionOptions.TextRecognition != nil && *r.LayerDecompositionOptions.TextRecognition {
			return false
		}
	}
	return true
}

func maitokenSeedreamUpstreamModel(a *Account, model string) string {
	if a != nil {
		if mapped := strings.TrimSpace(a.GetModelMapping()[model]); mapped != "" {
			return mapped
		}
	}
	if fallback, ok := maitokenSeedreamDefaultModels[model]; ok {
		return fallback
	}
	return model
}

func maitokenSeedreamResolution(r *SeedreamRequest) (string, error) {
	if r == nil {
		return "", errors.New("missing Seedream request")
	}
	if r.LayerDecomposition {
		tier := strings.ToUpper(strings.TrimSpace(r.Size))
		if tier == "" || tier == "AUTO" {
			tier = strings.ToUpper(strings.TrimSpace(r.Resolution))
		}
		switch tier {
		case "1K", "1.5K", "2K":
			return tier, nil
		default:
			return "", nil
		}
	}
	size := strings.TrimSpace(r.Size)
	if seedreamPixels.MatchString(size) {
		return size, nil
	}
	upperSize := strings.ToUpper(size)
	switch upperSize {
	case "1K", "1.5K", "2K":
		return upperSize, nil
	case "", "AUTO":
		res := strings.ToUpper(strings.TrimSpace(r.Resolution))
		switch res {
		case "1K", "1.5K", "2K":
			return res, nil
		default:
			return "", nil
		}
	}
	tier := strings.ToUpper(strings.TrimSpace(r.Resolution))
	if tier == "" {
		if r.Model == Seedream55Model {
			tier = "2K"
		} else {
			tier = "1K"
		}
	}
	byRatio, ok := maitokenSeedreamAspectPixels[tier]
	if !ok {
		return "", errors.New("unsupported Seedream resolution tier for MaiToken")
	}
	pixels, ok := byRatio[size]
	if !ok {
		return "", errors.New("unsupported Seedream aspect ratio for MaiToken")
	}
	return pixels, nil
}

func buildMaitokenSeedreamPayload(a *Account, r *SeedreamRequest) (map[string]any, string, error) {
	upstreamModel := maitokenSeedreamUpstreamModel(a, r.Model)
	resolution, err := maitokenSeedreamResolution(r)
	if err != nil {
		return nil, "", err
	}
	payload := map[string]any{
		"model": upstreamModel,
	}
	if prompt := strings.TrimSpace(r.Prompt); prompt != "" {
		payload["prompt"] = prompt
	}
	if resolution != "" {
		payload["resolution"] = resolution
	}
	if len(r.ImageURLs) > 0 {
		payload["reference_images"] = r.ImageURLs
	}
	if r.LayerDecomposition {
		providerOptions := map[string]any{"layer": true}
		if r.Model == Seedream55Model && r.LayerDecompositionOptions != nil && r.LayerDecompositionOptions.MaxImages != nil {
			providerOptions["layer_max_count"] = *r.LayerDecompositionOptions.MaxImages
		}
		payload["provider_options"] = providerOptions
	}
	return payload, upstreamModel, nil
}

func (s *DurableImageService) executeMaitokenSeedream(ctx context.Context, a *Account, r *SeedreamRequest, capture *AsyncImageExecution, started time.Time) (int, json.RawMessage, error) {
	payload, upstreamModel, err := buildMaitokenSeedreamPayload(a, r)
	if err != nil {
		return 400, nil, err
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return 400, nil, err
	}
	body, err := s.apimartImageHTTP(ctx, a, http.MethodPost, "/v1/images/tasks", raw)
	if err != nil {
		return 502, nil, err
	}
	taskID := maitokenSeedreamTaskID(body)
	if taskID == "" {
		return 502, nil, errors.New("invalid Seedream receipt")
	}
	for {
		body, err = s.apimartImageHTTP(ctx, a, http.MethodGet, "/v1/images/tasks/"+url.PathEscape(taskID), nil)
		if err != nil {
			var status *midjourneyHTTPError
			if errors.As(err, &status) && status.status < 500 && status.status != 429 {
				return 502, nil, err
			}
			if err := waitMidjourneyPoll(ctx, 5*time.Second); err != nil {
				return 504, nil, err
			}
			continue
		}
		output, status, err := normalizeMaitokenSeedreamResult(body, r)
		if err != nil {
			return 502, nil, err
		}
		switch status {
		case "success":
			usage := capture.Quote.Usage
			usage.AccountID = a.ID
			rate := a.BillingRateMultiplier()
			usage.AccountRateMultiplier = &rate
			elapsed := int(time.Since(started).Milliseconds())
			usage.DurationMs = &elapsed
			usage.UpstreamModel = &upstreamModel
			capture.Usage = &usage
			_ = s.openAI.accountRepo.UpdateLastUsed(ctx, a.ID)
			return 200, output, nil
		case "failed", "failure", "error", "cancelled", "canceled":
			capture.TaskError = NewUsageTaskError(0, body, "Seedream upstream task failed")
			return 502, nil, errors.New("seedream upstream task failed")
		case "submitted", "pending", "queued", "processing", "in_progress":
		default:
			return 502, nil, errors.New("unknown Seedream task status")
		}
		if err := waitMidjourneyPoll(ctx, 5*time.Second); err != nil {
			return 504, nil, err
		}
	}
}

func maitokenSeedreamTaskID(body []byte) string {
	for _, path := range []string{"task_id", "id", "data.task_id", "data.id"} {
		if id := strings.TrimSpace(gjson.GetBytes(body, path).String()); id != "" {
			return id
		}
	}
	return ""
}

// normalizeMaitokenSeedreamResult 将 MaiToken GET /v1/images/tasks/{id} 响应归一化为
// 网关统一输出结构，与 APIMart 分支共享下游产物发布与按像素面积结算流程。
func normalizeMaitokenSeedreamResult(body []byte, r *SeedreamRequest) (json.RawMessage, string, error) {
	var result struct {
		Status string `json:"status"`
		Images []struct {
			URL   string          `json:"url"`
			Size  string          `json:"size"`
			Layer json.RawMessage `json:"layer"`
		} `json:"images"`
		Data []struct {
			URL  string `json:"url"`
			Size string `json:"size"`
		} `json:"data"`
		URLs []string `json:"urls"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, "", err
	}
	status := strings.ToLower(strings.TrimSpace(result.Status))
	switch status {
	case "completed", "succeeded":
		status = "success"
	}
	if status != "success" {
		return nil, status, nil
	}
	type normalizedImage struct {
		url   string
		size  string
		layer json.RawMessage
	}
	var collected []normalizedImage
	if len(result.Images) > 0 {
		collected = make([]normalizedImage, 0, len(result.Images))
		for _, img := range result.Images {
			collected = append(collected, normalizedImage{
				url:   strings.TrimSpace(img.URL),
				size:  strings.TrimSpace(img.Size),
				layer: img.Layer,
			})
		}
	} else if len(result.Data) > 0 {
		collected = make([]normalizedImage, 0, len(result.Data))
		for _, img := range result.Data {
			collected = append(collected, normalizedImage{
				url:  strings.TrimSpace(img.URL),
				size: strings.TrimSpace(img.Size),
			})
		}
	} else if len(result.URLs) > 0 {
		collected = make([]normalizedImage, 0, len(result.URLs))
		for _, rawURL := range result.URLs {
			collected = append(collected, normalizedImage{
				url: strings.TrimSpace(rawURL),
			})
		}
	}
	n := len(collected)
	if n < 1 || n > r.outputLimit() {
		return nil, "", errors.New("unexpected Seedream image count")
	}
	layerCount := 0
	for _, img := range collected {
		if len(img.layer) > 0 && string(img.layer) != "null" {
			layerCount++
		}
	}
	if r.LayerDecomposition && r.Model != Seedream55Model && layerCount != n {
		return nil, "", errors.New("missing Seedream layer metadata")
	}
	data := make([]map[string]any, 0, n)
	for i, img := range collected {
		if img.url == "" {
			return nil, "", errors.New("empty Seedream result URL")
		}
		item := map[string]any{"url": img.url, "index": i}
		if img.size != "" {
			item["size"] = img.size
		}
		if r.LayerDecomposition && len(img.layer) > 0 && string(img.layer) != "null" {
			item["layer"] = img.layer
			if r.Model == Seedream55Model {
				if bg := strings.TrimSpace(gjson.GetBytes(img.layer, "background").String()); bg != "" {
					item["background"] = bg
				}
			}
		}
		data = append(data, item)
	}
	output, err := json.Marshal(map[string]any{
		"model":               r.Model,
		"layer_decomposition": r.LayerDecomposition,
		"data":                data,
	})
	return output, status, err
}
