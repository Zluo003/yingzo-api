package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func magiTestImage(role string, index int) VideoContent {
	return VideoContent{Type: "image_url", Role: role, ImageURL: &VideoContentURL{URL: fmt.Sprintf("https://cdn.example/image-%02d.png", index)}}
}

func magiTestVideo(index int) VideoContent {
	seconds := 5.0
	return VideoContent{Type: "video_url", Role: "reference_video", VideoURL: &VideoContentURL{URL: fmt.Sprintf("https://cdn.example/video-%02d.mp4", index)}, DurationSeconds: &seconds}
}

func magiTestAudio(index int) VideoContent {
	return VideoContent{Type: "audio_url", Role: "reference_audio", AudioURL: &VideoContentURL{URL: fmt.Sprintf("https://cdn.example/audio-%02d.mp3", index)}}
}

func magiFullReferences() []VideoContent {
	refs := make([]VideoContent, 0, 20)
	for i := 1; i <= 10; i++ {
		refs = append(refs, magiTestImage("reference_image", i))
	}
	for i := 1; i <= 5; i++ {
		refs = append(refs, magiTestVideo(i))
	}
	for i := 1; i <= 5; i++ {
		refs = append(refs, magiTestAudio(i))
	}
	return refs
}

func TestMagi2SpecMatchesSecureSkillDocumentation(t *testing.T) {
	require.Contains(t, SupportedVideoModels(), VideoModelMagi2)
	require.Equal(t, []string{VideoResolution1080P}, SupportedVideoResolutions(VideoModelMagi2))
	durations := SupportedVideoDurations(VideoModelMagi2)
	require.Equal(t, 5, durations[0])
	require.Equal(t, 30, durations[len(durations)-1])
	require.Equal(t, []string{"16:9", "9:16", "4:3", "3:4", "1:1", "21:9"}, SupportedVideoAspectRatios(VideoModelMagi2))
	require.False(t, SupportsAudioOnlyReference(VideoModelMagi2))
	for _, provider := range supportedVideoProviders {
		require.Equal(t, provider == videoProviderSecureSkill, videoProviderAdapterByName(provider).Compatible(VideoModelMagi2, VideoResolution1080P), provider)
	}
	_, err := NormalizeVideoProviderExtra(PlatformVideo, map[string]any{VideoProviderExtraKey: videoProviderSecureSkill, VideoModelDurationsExtraKey: map[string]any{VideoModelMagi2: []any{5, 30}}, VideoModelResolutionsExtraKey: map[string]any{VideoModelMagi2: []any{"1080P"}}})
	require.NoError(t, err)
	adapter := videoProviderAdapterByName(videoProviderSecureSkill)
	require.Equal(t, "https://token.secure-skill.com", adapter.DefaultBaseURL())
	require.Equal(t, "/v1/videos", adapter.DefaultAPIPath())
}

func TestMagi2BuildsDocumentedCreateBodies(t *testing.T) {
	adapter := secureSkillVideoProviderAdapter{}
	for name, tc := range map[string]struct {
		content []VideoContent
		ratio   string
		check   func(t *testing.T, body map[string]any)
	}{
		"text": {check: func(t *testing.T, body map[string]any) {
			require.NotContains(t, body, "media")
			require.NotContains(t, body, "first_frame_url")
			require.Equal(t, "16:9", body["ratio"])
		}},
		"first frame": {content: []VideoContent{magiTestImage("first_frame", 1)}, ratio: "9:16", check: func(t *testing.T, body map[string]any) {
			require.Equal(t, "https://cdn.example/image-01.png", body["first_frame_url"])
			require.NotContains(t, body, "last_frame_url")
			require.NotContains(t, body, "media")
			require.Equal(t, "9:16", body["ratio"])
		}},
		"first and last frame": {content: []VideoContent{magiTestImage("first_frame", 1), magiTestImage("last_frame", 2)}, check: func(t *testing.T, body map[string]any) {
			require.Equal(t, "https://cdn.example/image-01.png", body["first_frame_url"])
			require.Equal(t, "https://cdn.example/image-02.png", body["last_frame_url"])
			require.NotContains(t, body, "media")
		}},
		"all references": {content: magiFullReferences(), ratio: "21:9", check: func(t *testing.T, body map[string]any) {
			media, ok := body["media"].([]map[string]any)
			require.True(t, ok)
			require.Len(t, media, 20)
			require.Equal(t, map[string]any{"type": "reference_image", "url": "https://cdn.example/image-01.png"}, media[0])
			require.Equal(t, map[string]any{"type": "reference_video", "url": "https://cdn.example/video-01.mp4"}, media[10])
			require.Equal(t, map[string]any{"type": "reference_audio", "url": "https://cdn.example/audio-05.mp3"}, media[19])
			require.NotContains(t, body, "first_frame_url")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			for _, duration := range []float64{5, 30} {
				n, err := normalizeVideoCreateRequest(&VideoCreateRequest{Model: VideoModelMagi2, Prompt: "海边公路航拍", Duration: duration, Ratio: tc.ratio, Content: tc.content})
				require.NoError(t, err)
				require.True(t, adapter.CompatibleRequest(n))
				body := adapter.BuildCreateBody(n, adapter.UpstreamModel(nil, n))
				require.Equal(t, "magi-2", body["model"])
				require.Equal(t, "海边公路航拍", body["prompt"])
				require.Equal(t, "1080p", body["resolution"])
				require.Equal(t, int(duration), body["duration"])
				require.NotContains(t, body, "content")
				tc.check(t, body)
			}
		})
	}
	mapped := &Account{Credentials: map[string]any{"model_mapping": map[string]any{VideoModelMagi2: "magi-2-times"}}, Extra: map[string]any{VideoProviderExtraKey: videoProviderSecureSkill}}
	n, err := normalizeVideoCreateRequest(&VideoCreateRequest{Model: VideoModelMagi2, Prompt: "test", Duration: 5})
	require.NoError(t, err)
	require.Equal(t, "magi-2-times", videoUpstreamModelForAccount(mapped, n))
	require.Equal(t, "magi-2-times", videoUpstreamBodyForAccount(mapped, n, videoUpstreamModelForAccount(mapped, n))["model"])
}

func TestMagi2RejectsRequestsTheUpstreamRefuses(t *testing.T) {
	for name, change := range map[string]func(*VideoCreateRequest){
		"missing duration":  func(r *VideoCreateRequest) { r.Duration = 0 },
		"short duration":    func(r *VideoCreateRequest) { r.Duration = 4 },
		"long duration":     func(r *VideoCreateRequest) { r.Duration = 31 },
		"fraction duration": func(r *VideoCreateRequest) { r.Duration = 5.5 },
		"auto duration":     func(r *VideoCreateRequest) { r.Duration = -1 },
		"720p":              func(r *VideoCreateRequest) { r.Resolution = VideoResolution720P },
		"4K":                func(r *VideoCreateRequest) { r.Resolution = VideoResolution4K },
		"unknown ratio":     func(r *VideoCreateRequest) { r.Ratio = "3:2" },
		"auto ratio":        func(r *VideoCreateRequest) { r.Ratio = "auto" },
		"missing prompt": func(r *VideoCreateRequest) {
			r.Prompt = ""
			r.Content = []VideoContent{magiTestImage("first_frame", 1)}
		},
		"last frame only": func(r *VideoCreateRequest) { r.Content = []VideoContent{magiTestImage("last_frame", 1)} },
		"frame with reference image": func(r *VideoCreateRequest) {
			r.AbilityCode = videoAbilityReferenceToVideo
			r.Content = []VideoContent{magiTestImage("first_frame", 1), magiTestImage("reference_image", 2)}
		},
		"frame with reference video": func(r *VideoCreateRequest) {
			r.AbilityCode = videoAbilityReferenceToVideo
			r.Content = []VideoContent{magiTestImage("first_frame", 1), magiTestVideo(1)}
		},
		"too many images": func(r *VideoCreateRequest) {
			r.Content = append(magiFullReferences(), magiTestImage("reference_image", 11))
		},
		"too many videos": func(r *VideoCreateRequest) { r.Content = append(magiFullReferences()[1:], magiTestVideo(6)) },
		"too many audios": func(r *VideoCreateRequest) { r.Content = append(magiFullReferences()[1:], magiTestAudio(6)) },
		"audio only":      func(r *VideoCreateRequest) { r.Content = []VideoContent{magiTestAudio(1)} },
	} {
		t.Run(name, func(t *testing.T) {
			r := &VideoCreateRequest{Model: VideoModelMagi2, Prompt: "test", Duration: 5, Ratio: "16:9"}
			change(r)
			_, err := normalizeVideoCreateRequest(r)
			require.Error(t, err)
			_, err = normalizeAgentVideoCreateRequest(r)
			require.Error(t, err)
		})
	}
}

func TestMagi2HTTPCreateAndPoll(t *testing.T) {
	status := "queued"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("unexpected authorization %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/videos":
			if r.Method != http.MethodPost {
				t.Errorf("unexpected method %s", r.Method)
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			for field, want := range map[string]any{"model": "magi-2-times", "resolution": "1080p", "duration": 5.0, "ratio": "9:16"} {
				if body[field] != want {
					t.Errorf("unexpected %s %v", field, body[field])
				}
			}
			fmt.Fprint(w, `{"id":"43a30fe6","task_id":"43a30fe6","object":"video","model":"magi-2-times","status":"queued","progress":0,"seconds":5}`)
		case "/v1/videos/43a30fe6":
			if r.Method != http.MethodGet {
				t.Errorf("unexpected method %s", r.Method)
			}
			switch status {
			case "completed":
				fmt.Fprint(w, `{"id":"43a30fe6","task_id":"43a30fe6","status":"completed","progress":100,"video_url":"https://source.openclaw-token.shop/uploads/result.mp4","url":"https://source.openclaw-token.shop/uploads/result.mp4"}`)
			case "failed":
				fmt.Fprint(w, `{"id":"43a30fe6","task_id":"43a30fe6","status":"failed","error":{"code":"upstream_error","message":"generation failed"}}`)
			default:
				fmt.Fprintf(w, `{"id":"43a30fe6","task_id":"43a30fe6","status":%q,"progress":0}`, status)
			}
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	account := &Account{Credentials: map[string]any{"api_key": "test-key", "base_url": server.URL, "model_mapping": map[string]any{VideoModelMagi2: "magi-2-times"}}, Extra: map[string]any{VideoProviderExtraKey: videoProviderSecureSkill}}
	svc := newMikuapiPollTestService(nil, nil)
	n, err := normalizeVideoCreateRequest(&VideoCreateRequest{Model: VideoModelMagi2, Prompt: "test", Duration: 5, Ratio: "9:16"})
	require.NoError(t, err)
	created, err := svc.createUpstreamTask(context.Background(), account, videoUpstreamBodyForAccount(account, n, videoUpstreamModelForAccount(account, n)))
	require.NoError(t, err)
	require.Equal(t, "43a30fe6", created.ID)
	for native, unified := range map[string]string{"queued": VideoTaskStatusQueued, "in_progress": VideoTaskStatusProcessing, "completed": VideoTaskStatusCompleted, "failed": VideoTaskStatusFailed} {
		status = native
		result, err := svc.pollUpstreamTask(context.Background(), account, "43a30fe6")
		require.NoError(t, err)
		require.Equal(t, unified, result.Status, native)
		if native == "completed" {
			require.Equal(t, "https://source.openclaw-token.shop/uploads/result.mp4", result.VideoURL)
		}
	}
	require.Empty(t, videoProviderAdapterForAccount(account).ResultAuthorization(account, "magi-2-times"))
	require.Equal(t, videoSecureSkillPollInterval, videoAccountDefaultDuration(account, "poll_interval_ms"))
	require.Equal(t, videoSecureSkillPollTimeout, videoAccountDefaultDuration(account, "poll_timeout_ms"))
	require.Equal(t, videoSecureSkillPollMaxConsecutiveFailures, videoPollFailureTolerance(account))
}

func TestMagi2AccountSelectionAndPricing(t *testing.T) {
	const groupID int64 = 7
	wrong := *videoAccountWithResolutions(t, videoProviderMikuapi, nil)
	wrong.ID, wrong.Schedulable = 1, true
	wrong.Credentials["model_mapping"] = map[string]any{VideoModelMagi2: VideoModelMagi2}
	right := *videoAccountWithResolutions(t, videoProviderSecureSkill, nil)
	right.ID, right.Schedulable = 2, true
	right.Credentials["model_mapping"] = map[string]any{VideoModelMagi2: VideoModelMagi2}
	svc := &VideoService{accountRepo: &videoAccountRepoStub{accounts: []Account{wrong, right}}, pricingRepo: &videoPricingMemoryRepo{rule: &VideoGroupPricingRule{GroupID: groupID, ModelCode: VideoModelMagi2, Resolution: VideoResolution1080P, CreditsPerSecond: 0.2, Enabled: true}}}
	req := &VideoCreateRequest{Model: VideoModelMagi2, Duration: 5, Prompt: "test", Content: []VideoContent{magiTestImage("reference_image", 1), magiTestAudio(1)}}
	n, err := normalizeVideoCreateRequest(req)
	require.NoError(t, err)
	for _, agent := range []bool{false, true} {
		account, err := svc.selectAccountForRequest(context.Background(), groupID, n, agent)
		require.NoError(t, err)
		require.Equal(t, right.ID, account.ID)
	}
	estimate, err := svc.EstimateGenerationCost(context.Background(), &APIKey{Group: &Group{ID: groupID, RateMultiplier: 2}}, req, 1)
	require.NoError(t, err)
	require.Equal(t, 5, estimate.BillableSeconds)
	require.InDelta(t, 1, estimate.TotalCost, 1e-9)
	require.InDelta(t, 2, estimate.ActualCost, 1e-9)
}
