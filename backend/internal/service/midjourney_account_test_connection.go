package service

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// A connection test is a read-only credential check; it does not create a paid grid.
func (s *AccountTestService) testMidjourneyAccount(c *gin.Context, account *Account) error {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	s.sendEvent(c, TestEvent{Type: "test_start", Model: MidjourneyModel})
	if err := midjourneyBridgeCheck(c.Request.Context(), account); err != nil {
		return s.sendErrorAndEnd(c, "Discord connection check failed: "+err.Error())
	}
	s.sendEvent(c, TestEvent{Type: "content", Text: "Discord session and Midjourney channel connected. No image was generated."})

	s.sendEvent(c, TestEvent{Type: "test_complete", Success: true})
	return nil
}

func (s *AccountTestService) testSeedreamAccount(c *gin.Context, account *Account) error {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	providerLabel := "APIMart"
	startModel := SeedreamProModel
	if seedreamAccountProvider(account) == SeedreamProviderMaitoken {
		providerLabel = "MaiToken"
		startModel = Seedream55Model
	}
	s.sendEvent(c, TestEvent{Type: "test_start", Model: startModel})
	adapter := &DurableImageService{openAI: &OpenAIGatewayService{httpUpstream: s.httpUpstream, cfg: s.cfg}}
	if _, err := adapter.apimartImageHTTP(c.Request.Context(), account, http.MethodGet, "/v1/models", nil); err != nil {
		return s.sendErrorAndEnd(c, providerLabel+" connection check failed: "+err.Error())
	}
	s.sendEvent(c, TestEvent{Type: "content", Text: providerLabel + " credentials accepted. Seedream 5.0 and 5.5 use the asynchronous Images API."})
	s.sendEvent(c, TestEvent{Type: "test_complete", Success: true})
	return nil
}
