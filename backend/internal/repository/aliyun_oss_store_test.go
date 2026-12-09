package repository

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func TestAliyunOSSStore_PresignGetOmitsResponseContentType(t *testing.T) {
	factory := NewAliyunOSSStoreFactory()
	store, err := factory(context.Background(), &service.AliyunOSSConfig{
		Region:          "cn-hangzhou",
		Bucket:          "yingzo",
		AccessKeyID:     "test-ak",
		AccessKeySecret: "test-sk",
	})
	if err != nil {
		t.Fatalf("NewAliyunOSSStoreFactory error: %v", err)
	}

	rawURL, err := store.PresignGet(context.Background(), "generated/abc/object", service.AliyunOSSPresignOptions{
		Accelerate:  true,
		Expiry:      2 * time.Hour,
		ContentType: "image/png",
	})
	if err != nil {
		t.Fatalf("PresignGet error: %v", err)
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse presigned URL: %v", err)
	}
	if parsed.Host != "yingzo.oss-accelerate.aliyuncs.com" {
		t.Fatalf("unexpected accelerate host: %s", parsed.Host)
	}
	if parsed.Query().Has("response-content-type") {
		t.Fatalf("PresignGet must not emit response-content-type (OSS default domain rejects with 0017-00000902): %s", rawURL)
	}

	dlURL, err := store.PresignGet(context.Background(), "desktop-updates/0.2.40/yingzo.dmg", service.AliyunOSSPresignOptions{
		Accelerate:         false,
		Expiry:             30 * time.Minute,
		ContentDisposition: `attachment; filename="yingzo.dmg"`,
	})
	if err != nil {
		t.Fatalf("PresignGet with disposition error: %v", err)
	}
	parsedDL, err := url.Parse(dlURL)
	if err != nil {
		t.Fatalf("parse download URL: %v", err)
	}
	if parsedDL.Host != "yingzo.oss-cn-hangzhou.aliyuncs.com" {
		t.Fatalf("unexpected standard host: %s", parsedDL.Host)
	}
	if parsedDL.Query().Get("response-content-disposition") == "" {
		t.Fatalf("expected response-content-disposition in download URL: %s", dlURL)
	}
}

func TestAliyunOSSStore_PresignPutDeduplicatesHeaders(t *testing.T) {
	factory := NewAliyunOSSStoreFactory()
	store, err := factory(context.Background(), &service.AliyunOSSConfig{
		Region:          "cn-hangzhou",
		Bucket:          "yingzo",
		AccessKeyID:     "test-ak",
		AccessKeySecret: "test-sk",
	})
	if err != nil {
		t.Fatalf("NewAliyunOSSStoreFactory error: %v", err)
	}

	req, err := store.PresignPut(context.Background(), "references/r1/object", service.AliyunOSSPutPresignOptions{
		Accelerate:      true,
		Expiry:          10 * time.Minute,
		ContentType:     "image/jpeg",
		ContentLength:   1024,
		ForbidOverwrite: true,
	})
	if err != nil {
		t.Fatalf("PresignPut error: %v", err)
	}
	if req.Method != "PUT" {
		t.Fatalf("unexpected method: %s", req.Method)
	}
	seen := make(map[string]int)
	for k := range req.Headers {
		if strings.EqualFold(k, "Host") {
			t.Fatalf("Host header must not be returned to direct upload clients")
		}
		seen[strings.ToLower(k)]++
		if seen[strings.ToLower(k)] > 1 {
			t.Fatalf("duplicate header key (case-insensitive): %q in %v", k, req.Headers)
		}
	}
	if seen["content-type"] != 1 || seen["x-oss-forbid-overwrite"] != 1 {
		t.Fatalf("expected deduplicated content-type and x-oss-forbid-overwrite headers, got %v", req.Headers)
	}
}
