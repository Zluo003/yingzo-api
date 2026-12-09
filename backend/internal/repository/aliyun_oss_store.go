package repository

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss"
	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss/credentials"
	"github.com/google/uuid"

	"github.com/Wei-Shaw/sub2api/internal/pkg/servertiming"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

const (
	aliyunOSSMultipartPartSize    int64 = 8 << 20 // 8 MiB per part for large videos/installers
	aliyunOSSMultipartParallelNum int   = 4
)

// AliyunOSSStore implements service.AliyunOSSStore directly on top of the
// official Alibaba Cloud OSS Go SDK v2 (without S3 compatibility translation).
type AliyunOSSStore struct {
	bucket             string
	standardEndpoint   string
	accelerateEndpoint string
	standardClient     *oss.Client
	accelerateClient   *oss.Client
	standardUploader   *oss.Uploader
	accelerateUploader *oss.Uploader
}

// NewAliyunOSSStoreFactory returns a factory that builds native Aliyun OSS stores.
func NewAliyunOSSStoreFactory() service.AliyunOSSStoreFactory {
	return func(_ context.Context, cfg *service.AliyunOSSConfig) (service.AliyunOSSStore, error) {
		if cfg == nil || !cfg.IsConfigured() {
			return nil, errors.New("阿里云 OSS 配置不完整")
		}
		provider := credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.AccessKeySecret)
		standardEndpoint := cfg.EffectiveEndpoint()
		accelerateEndpoint := cfg.EffectiveAccelerateEndpoint()

		newClient := func(endpoint string) *oss.Client {
			c := oss.LoadDefaultConfig().
				WithCredentialsProvider(provider).
				WithRegion(cfg.Region).
				WithEndpoint(endpoint).
				WithConnectTimeout(15 * time.Second).
				WithReadWriteTimeout(2 * time.Minute)
			return oss.NewClient(c)
		}

		stdClient := newClient(standardEndpoint)
		accClient := newClient(accelerateEndpoint)
		uploaderOpts := func(uo *oss.UploaderOptions) {
			uo.PartSize = aliyunOSSMultipartPartSize
			uo.ParallelNum = aliyunOSSMultipartParallelNum
		}

		return &AliyunOSSStore{
			bucket:             cfg.Bucket,
			standardEndpoint:   standardEndpoint,
			accelerateEndpoint: accelerateEndpoint,
			standardClient:     stdClient,
			accelerateClient:   accClient,
			standardUploader:   oss.NewUploader(stdClient, uploaderOpts),
			accelerateUploader: oss.NewUploader(accClient, uploaderOpts),
		}, nil
	}
}

func (s *AliyunOSSStore) clientFor(accelerate bool) *oss.Client {
	if accelerate {
		return s.accelerateClient
	}
	return s.standardClient
}

func (s *AliyunOSSStore) uploaderFor(accelerate bool) *oss.Uploader {
	if accelerate {
		return s.accelerateUploader
	}
	return s.standardUploader
}

func (s *AliyunOSSStore) Upload(ctx context.Context, key string, body io.Reader, contentType string, accelerate bool) (int64, error) {
	data, err := io.ReadAll(body)
	if err != nil {
		return 0, fmt.Errorf("read oss upload body: %w", err)
	}
	size := int64(len(data))
	finish := servertiming.ObserveDependency(ctx, "oss")
	req := &oss.PutObjectRequest{
		Bucket:        oss.Ptr(s.bucket),
		Key:           oss.Ptr(key),
		Body:          bytes.NewReader(data),
		ContentLength: oss.Ptr(size),
	}
	if strings.TrimSpace(contentType) != "" {
		req.ContentType = oss.Ptr(contentType)
	}
	_, err = s.clientFor(accelerate).PutObject(ctx, req)
	finish()
	if err != nil {
		return 0, fmt.Errorf("OSS PutObject: %w", err)
	}
	return size, nil
}

func (s *AliyunOSSStore) UploadFile(ctx context.Context, key string, filePath string, contentType string, accelerate bool) (int64, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return 0, fmt.Errorf("stat oss upload file: %w", err)
	}
	size := info.Size()
	req := &oss.PutObjectRequest{
		Bucket: oss.Ptr(s.bucket),
		Key:    oss.Ptr(key),
	}
	if strings.TrimSpace(contentType) != "" {
		req.ContentType = oss.Ptr(contentType)
	}
	finish := servertiming.ObserveDependency(ctx, "oss")
	_, err = s.uploaderFor(accelerate).UploadFile(ctx, req, filePath)
	finish()
	if err != nil {
		return 0, fmt.Errorf("OSS UploadFile: %w", err)
	}
	return size, nil
}

func (s *AliyunOSSStore) UploadSized(ctx context.Context, key string, body io.ReadSeeker, contentType string, size int64, accelerate bool) (int64, error) {
	req := &oss.PutObjectRequest{
		Bucket: oss.Ptr(s.bucket),
		Key:    oss.Ptr(key),
	}
	if strings.TrimSpace(contentType) != "" {
		req.ContentType = oss.Ptr(contentType)
	}
	finish := servertiming.ObserveDependency(ctx, "oss")
	var err error
	if size > aliyunOSSMultipartPartSize {
		_, err = s.uploaderFor(accelerate).UploadFrom(ctx, req, body)
	} else {
		req.Body = body
		req.ContentLength = oss.Ptr(size)
		_, err = s.clientFor(accelerate).PutObject(ctx, req)
	}
	finish()
	if err != nil {
		return 0, fmt.Errorf("OSS UploadSized: %w", err)
	}
	return size, nil
}

func (s *AliyunOSSStore) Stat(ctx context.Context, key string, accelerate bool) (int64, error) {
	finish := servertiming.ObserveDependency(ctx, "oss")
	res, err := s.clientFor(accelerate).HeadObject(ctx, &oss.HeadObjectRequest{
		Bucket: oss.Ptr(s.bucket),
		Key:    oss.Ptr(key),
	})
	finish()
	if err != nil {
		return 0, fmt.Errorf("OSS HeadObject: %w", err)
	}
	return res.ContentLength, nil
}

func (s *AliyunOSSStore) Download(ctx context.Context, key string, accelerate bool) (io.ReadCloser, error) {
	finish := servertiming.ObserveDependency(ctx, "oss")
	res, err := s.clientFor(accelerate).GetObject(ctx, &oss.GetObjectRequest{
		Bucket: oss.Ptr(s.bucket),
		Key:    oss.Ptr(key),
	})
	finish()
	if err != nil {
		return nil, fmt.Errorf("OSS GetObject: %w", err)
	}
	return res.Body, nil
}

func (s *AliyunOSSStore) DownloadRange(ctx context.Context, key string, start, end int64, accelerate bool) (io.ReadCloser, error) {
	finish := servertiming.ObserveDependency(ctx, "oss")
	res, err := s.clientFor(accelerate).GetObject(ctx, &oss.GetObjectRequest{
		Bucket:        oss.Ptr(s.bucket),
		Key:           oss.Ptr(key),
		Range:         oss.Ptr(fmt.Sprintf("bytes=%d-%d", start, end)),
		RangeBehavior: oss.Ptr("standard"),
	})
	finish()
	if err != nil {
		return nil, fmt.Errorf("OSS GetObject range: %w", err)
	}
	return res.Body, nil
}

func (s *AliyunOSSStore) Delete(ctx context.Context, key string, accelerate bool) error {
	finish := servertiming.ObserveDependency(ctx, "oss")
	_, err := s.clientFor(accelerate).DeleteObject(ctx, &oss.DeleteObjectRequest{
		Bucket: oss.Ptr(s.bucket),
		Key:    oss.Ptr(key),
	})
	finish()
	if err != nil {
		return fmt.Errorf("OSS DeleteObject: %w", err)
	}
	return nil
}

func (s *AliyunOSSStore) PresignGet(ctx context.Context, key string, opts service.AliyunOSSPresignOptions) (string, error) {
	expiry := opts.Expiry
	if expiry <= 0 {
		expiry = time.Hour
	}
	req := &oss.GetObjectRequest{
		Bucket: oss.Ptr(s.bucket),
		Key:    oss.Ptr(key),
	}
	// 阿里云 OSS 默认域名（含传输加速域名）禁止通过 response-content-type 覆写响应头（错误码 0017-00000902）。
	// 所有对象在上传阶段（PutObject / UploadFile / PresignPut）均已写入准确的 Content-Type 元数据，此处不再传 ResponseContentType。
	if strings.TrimSpace(opts.ContentDisposition) != "" {
		req.ResponseContentDisposition = oss.Ptr(opts.ContentDisposition)
	}
	res, err := s.clientFor(opts.Accelerate).Presign(ctx, req, oss.PresignExpires(expiry))
	if err != nil {
		return "", fmt.Errorf("OSS PresignGet: %w", err)
	}
	return res.URL, nil
}

func hasHeaderFold(headers map[string]string, target string) bool {
	for k := range headers {
		if strings.EqualFold(k, target) {
			return true
		}
	}
	return false
}

func (s *AliyunOSSStore) PresignPut(ctx context.Context, key string, opts service.AliyunOSSPutPresignOptions) (*service.AliyunOSSPresignedRequest, error) {
	expiry := opts.Expiry
	if expiry <= 0 {
		expiry = 10 * time.Minute
	}
	req := &oss.PutObjectRequest{
		Bucket: oss.Ptr(s.bucket),
		Key:    oss.Ptr(key),
	}
	if strings.TrimSpace(opts.ContentType) != "" {
		req.ContentType = oss.Ptr(opts.ContentType)
	}
	if opts.ContentLength > 0 {
		req.ContentLength = oss.Ptr(opts.ContentLength)
	}
	if opts.ForbidOverwrite {
		req.ForbidOverwrite = oss.Ptr("true")
	}
	res, err := s.clientFor(opts.Accelerate).Presign(ctx, req, oss.PresignExpires(expiry))
	if err != nil {
		return nil, fmt.Errorf("OSS PresignPut: %w", err)
	}
	headers := make(map[string]string, len(res.SignedHeaders))
	for k, v := range res.SignedHeaders {
		if strings.EqualFold(k, "Host") {
			continue
		}
		headers[k] = v
	}
	if strings.TrimSpace(opts.ContentType) != "" && !hasHeaderFold(headers, "Content-Type") {
		headers["Content-Type"] = opts.ContentType
	}
	if opts.ForbidOverwrite && !hasHeaderFold(headers, "x-oss-forbid-overwrite") {
		headers["x-oss-forbid-overwrite"] = "true"
	}
	return &service.AliyunOSSPresignedRequest{
		Method:    http.MethodPut,
		URL:       res.URL,
		Headers:   headers,
		ExpiresAt: res.Expiration,
	}, nil
}

func (s *AliyunOSSStore) TestConnectivity(ctx context.Context, testAccelerate bool) (*service.AliyunOSSTestResult, error) {
	probeCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	result := &service.AliyunOSSTestResult{
		Standard: s.probeEndpoint(probeCtx, false),
	}

	// Best-effort query of Bucket transfer acceleration status (may require oss:GetBucketTransferAcceleration).
	if taRes, taErr := s.standardClient.GetBucketTransferAcceleration(probeCtx, &oss.GetBucketTransferAccelerationRequest{
		Bucket: oss.Ptr(s.bucket),
	}); taErr == nil && taRes != nil && taRes.TransferAccelerationConfiguration != nil && taRes.TransferAccelerationConfiguration.Enabled != nil {
		enabled := *taRes.TransferAccelerationConfiguration.Enabled
		result.TransferAccelerationEnabled = &enabled
	}

	accCheck := s.probeEndpoint(probeCtx, true)
	if !accCheck.OK && result.TransferAccelerationEnabled != nil && !*result.TransferAccelerationEnabled {
		accCheck.Message = "Bucket 未在阿里云 OSS 控制台开启传输加速（标准链路正常，如需使用加速开关请先在 OSS 控制台开启传输加速）"
	}
	result.Accelerate = &accCheck

	if !result.Standard.OK {
		result.OK = false
		result.Message = "标准 Endpoint 连通性测试失败: " + result.Standard.Message
		return result, nil
	}
	if testAccelerate && !accCheck.OK {
		result.OK = false
		result.Message = "传输加速 Endpoint 连通性测试失败: " + accCheck.Message
		return result, nil
	}
	result.OK = true
	if accCheck.OK {
		result.Message = fmt.Sprintf("标准链路（%dms）与传输加速链路（%dms）均连通且读写正常", result.Standard.LatencyMs, accCheck.LatencyMs)
	} else {
		result.Message = fmt.Sprintf("标准链路连通正常（%dms）；传输加速暂不可用：%s", result.Standard.LatencyMs, accCheck.Message)
	}
	return result, nil
}

func (s *AliyunOSSStore) probeEndpoint(ctx context.Context, accelerate bool) service.AliyunOSSTestCheck {
	endpoint := s.standardEndpoint
	if accelerate {
		endpoint = s.accelerateEndpoint
	}
	started := time.Now()
	client := s.clientFor(accelerate)
	probeKey := ".yingzo-oss-probe/" + uuid.NewString() + ".txt"
	payload := []byte("yingzo-oss-connectivity-probe")

	presignedPut, err := s.PresignPut(ctx, probeKey, service.AliyunOSSPutPresignOptions{
		Accelerate:      accelerate,
		Expiry:          5 * time.Minute,
		ContentType:     "text/plain",
		ContentLength:   int64(len(payload)),
		ForbidOverwrite: true,
	})
	if err != nil {
		return service.AliyunOSSTestCheck{
			OK:        false,
			Endpoint:  endpoint,
			LatencyMs: time.Since(started).Milliseconds(),
			Message:   "直传预签名生成失败: " + formatAliyunOSSError(err),
		}
	}
	httpClient := &http.Client{Timeout: 15 * time.Second}
	putHTTPReq, err := http.NewRequestWithContext(ctx, presignedPut.Method, presignedPut.URL, bytes.NewReader(payload))
	if err != nil {
		return service.AliyunOSSTestCheck{
			OK:        false,
			Endpoint:  endpoint,
			LatencyMs: time.Since(started).Milliseconds(),
			Message:   "构造直传探针请求失败: " + err.Error(),
		}
	}
	putHTTPReq.ContentLength = int64(len(payload))
	for k, v := range presignedPut.Headers {
		putHTTPReq.Header.Set(k, v)
	}
	putResp, err := httpClient.Do(putHTTPReq)
	if err != nil {
		return service.AliyunOSSTestCheck{
			OK:        false,
			Endpoint:  endpoint,
			LatencyMs: time.Since(started).Milliseconds(),
			Message:   "预签名 PUT 写入失败: " + err.Error(),
		}
	}
	putErrBody, _ := io.ReadAll(io.LimitReader(putResp.Body, 512))
	_ = putResp.Body.Close()
	if putResp.StatusCode < 200 || putResp.StatusCode >= 300 {
		return service.AliyunOSSTestCheck{
			OK:        false,
			Endpoint:  endpoint,
			LatencyMs: time.Since(started).Milliseconds(),
			Message:   fmt.Sprintf("预签名 PUT 写入返回 HTTP %d: %s", putResp.StatusCode, strings.TrimSpace(string(putErrBody))),
		}
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = client.DeleteObject(cleanupCtx, &oss.DeleteObjectRequest{
			Bucket: oss.Ptr(s.bucket),
			Key:    oss.Ptr(probeKey),
		})
	}()

	headRes, err := client.HeadObject(ctx, &oss.HeadObjectRequest{
		Bucket: oss.Ptr(s.bucket),
		Key:    oss.Ptr(probeKey),
	})
	if err != nil {
		return service.AliyunOSSTestCheck{
			OK:        false,
			Endpoint:  endpoint,
			LatencyMs: time.Since(started).Milliseconds(),
			Message:   "写入成功但 HeadObject 读取失败: " + formatAliyunOSSError(err),
		}
	}
	if headRes.ContentLength != int64(len(payload)) {
		return service.AliyunOSSTestCheck{
			OK:        false,
			Endpoint:  endpoint,
			LatencyMs: time.Since(started).Milliseconds(),
			Message:   fmt.Sprintf("探针文件大小不匹配（预期 %d，实际 %d）", len(payload), headRes.ContentLength),
		}
	}
	presignedGetURL, err := s.PresignGet(ctx, probeKey, service.AliyunOSSPresignOptions{
		Accelerate:  accelerate,
		Expiry:      5 * time.Minute,
		ContentType: "text/plain",
	})
	if err != nil {
		return service.AliyunOSSTestCheck{
			OK:        false,
			Endpoint:  endpoint,
			LatencyMs: time.Since(started).Milliseconds(),
			Message:   "下载预签名生成失败: " + formatAliyunOSSError(err),
		}
	}
	getHTTPReq, err := http.NewRequestWithContext(ctx, http.MethodGet, presignedGetURL, nil)
	if err != nil {
		return service.AliyunOSSTestCheck{
			OK:        false,
			Endpoint:  endpoint,
			LatencyMs: time.Since(started).Milliseconds(),
			Message:   "构造下载探针请求失败: " + err.Error(),
		}
	}
	getResp, err := httpClient.Do(getHTTPReq)
	if err != nil {
		return service.AliyunOSSTestCheck{
			OK:        false,
			Endpoint:  endpoint,
			LatencyMs: time.Since(started).Milliseconds(),
			Message:   "预签名 GET 下载失败: " + err.Error(),
		}
	}
	gotBytes, _ := io.ReadAll(io.LimitReader(getResp.Body, 1024))
	_ = getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK {
		return service.AliyunOSSTestCheck{
			OK:        false,
			Endpoint:  endpoint,
			LatencyMs: time.Since(started).Milliseconds(),
			Message:   fmt.Sprintf("预签名 GET 下载返回 HTTP %d: %s", getResp.StatusCode, strings.TrimSpace(string(gotBytes))),
		}
	}
	if !bytes.Equal(gotBytes, payload) {
		return service.AliyunOSSTestCheck{
			OK:        false,
			Endpoint:  endpoint,
			LatencyMs: time.Since(started).Milliseconds(),
			Message:   "预签名 GET 下载内容与探针不一致",
		}
	}
	if _, err := client.DeleteObject(ctx, &oss.DeleteObjectRequest{
		Bucket: oss.Ptr(s.bucket),
		Key:    oss.Ptr(probeKey),
	}); err != nil {
		return service.AliyunOSSTestCheck{
			OK:        false,
			Endpoint:  endpoint,
			LatencyMs: time.Since(started).Milliseconds(),
			Message:   "探针清理（DeleteObject）失败，请确认 RAM 权限包含 oss:DeleteObject: " + formatAliyunOSSError(err),
		}
	}
	return service.AliyunOSSTestCheck{
		OK:        true,
		Endpoint:  endpoint,
		LatencyMs: time.Since(started).Milliseconds(),
		Message:   "连接与读写删权限正常",
	}
}

func formatAliyunOSSError(err error) string {
	if err == nil {
		return ""
	}
	var serviceErr *oss.ServiceError
	if errors.As(err, &serviceErr) {
		if serviceErr.Code != "" && serviceErr.Message != "" {
			return fmt.Sprintf("%s: %s (HTTP %d)", serviceErr.Code, serviceErr.Message, serviceErr.StatusCode)
		}
		if serviceErr.Code != "" {
			return fmt.Sprintf("%s (HTTP %d)", serviceErr.Code, serviceErr.StatusCode)
		}
	}
	return err.Error()
}
