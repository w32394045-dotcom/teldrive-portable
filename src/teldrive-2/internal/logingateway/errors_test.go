package logingateway

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/tgdrive/teldrive/v2/internal/authn"
)

func TestNormalizeTelegramLoginRateLimits(t *testing.T) {
	t.Parallel()

	// This is the exact RPC error shape shown in the user's console log.
	flood := errors.New("send Telegram login code: callback: send code: rpcDoRequest: rpc error code 406: PHONE_PASSWORD_FLOOD")
	normalized := normalizeTelegramLoginError(flood)
	if !errors.Is(normalized, authn.ErrLoginRateLimited) {
		t.Fatalf("PHONE_PASSWORD_FLOOD must map to ErrLoginRateLimited, got %v", normalized)
	}
	var limitErr *authn.LoginRateLimitError
	if !errors.As(normalized, &limitErr) {
		t.Fatalf("expected *authn.LoginRateLimitError, got %T", normalized)
	}
	if limitErr.RetryAfter != 0 {
		t.Fatalf("PHONE_PASSWORD_FLOOD has no wait hint, RetryAfter = %s", limitErr.RetryAfter)
	}

	waited := normalizeTelegramLoginError(errors.New("rpc error code 420: FLOOD_WAIT_125"))
	if !errors.Is(waited, authn.ErrLoginRateLimited) {
		t.Fatalf("FLOOD_WAIT_X must map to ErrLoginRateLimited, got %v", waited)
	}
	limitErr = nil
	if !errors.As(waited, &limitErr) || limitErr.RetryAfter != 125*time.Second {
		t.Fatalf("FLOOD_WAIT_125 RetryAfter = %v", limitErr)
	}

	// Already-classified errors must keep their identity.
	if got := normalizeTelegramLoginError(authn.ErrCodeInvalid); !errors.Is(got, authn.ErrCodeInvalid) {
		t.Fatalf("ErrCodeInvalid lost: %v", got)
	}
	other := errors.New("network is unreachable")
	if got := normalizeTelegramLoginError(other); !errors.Is(got, other) {
		t.Fatalf("unrelated error changed: %v", got)
	}
	if got := normalizeTelegramLoginError(fmt.Errorf("wrapped: %w", other)); !errors.Is(got, other) {
		t.Fatalf("wrapped unrelated error changed: %v", got)
	}
}
