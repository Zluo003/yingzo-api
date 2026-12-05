//go:build unit

package handler

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestValidateAPIKeyCreateRequest(t *testing.T) {
	zero, large, negative, nan, inf := 0.0, 1e100, -1.0, math.NaN(), math.Inf(1)
	positiveDays, zeroDays, negativeDays := 1, 0, -1
	require.NoError(t, validateAPIKeyCreateRequest(CreateAPIKeyRequest{}))
	require.NoError(t, validateAPIKeyCreateRequest(CreateAPIKeyRequest{Quota: &zero, RateLimit5h: &large, ExpiresInDays: &positiveDays}))

	for _, req := range []CreateAPIKeyRequest{
		{Quota: &negative},
		{Quota: &nan},
		{RateLimit5h: &inf},
		{RateLimit1d: &negative},
		{RateLimit7d: &negative},
		{ExpiresInDays: &zeroDays},
		{ExpiresInDays: &negativeDays},
	} {
		require.Error(t, validateAPIKeyCreateRequest(req))
	}
}

func TestValidateAPIKeyUpdateRequest(t *testing.T) {
	zero, positive, large, negative, nan, inf := 0.0, 25.0, 1e100, -1.0, math.NaN(), math.Inf(-1)
	enabled, disabled := true, false
	require.NoError(t, validateAPIKeyUpdateRequest(UpdateAPIKeyRequest{Quota: &zero, RateLimit7d: &large}))
	require.NoError(t, validateAPIKeyUpdateRequest(UpdateAPIKeyRequest{QuotaDelta: &positive}))
	require.NoError(t, validateAPIKeyUpdateRequest(UpdateAPIKeyRequest{QuotaDelta: &negative}))
	require.NoError(t, validateAPIKeyUpdateRequest(UpdateAPIKeyRequest{QuotaEnabled: &enabled, QuotaDelta: &positive}))
	require.NoError(t, validateAPIKeyUpdateRequest(UpdateAPIKeyRequest{QuotaEnabled: &disabled, Quota: &zero}))

	for _, req := range []UpdateAPIKeyRequest{
		{Quota: &negative},
		{QuotaDelta: &zero},
		{QuotaDelta: &nan},
		{QuotaDelta: &inf},
		{Quota: &positive, QuotaDelta: &positive},
		{QuotaEnabled: &disabled, QuotaDelta: &positive},
		{QuotaEnabled: &disabled, Quota: &positive},
		{RateLimit5h: &nan},
		{RateLimit1d: &inf},
		{RateLimit7d: &negative},
	} {
		require.Error(t, validateAPIKeyUpdateRequest(req))
	}
}
