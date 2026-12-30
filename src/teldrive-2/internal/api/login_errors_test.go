package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tgdrive/teldrive/v2/internal/authn"
)

func TestLoginRateLimitMapsTo429WithRetryAfter(t *testing.T) {
	t.Parallel()
	cause := fmt.Errorf("send Telegram login code: %w", &authn.LoginRateLimitError{RetryAfter: 90 * time.Second})
	mapped := mapServiceError(cause)
	var problem *Problem
	if !errors.As(mapped, &problem) {
		t.Fatalf("mapped error = %T, want *Problem", mapped)
	}
	if problem.Status != http.StatusTooManyRequests || problem.Code != "login_rate_limited" || problem.RetryAfter != 90 {
		t.Fatalf("problem = %+v", problem)
	}

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/telegram/start", nil)
	ErrorHandler(context.Background(), recorder, request, mapped)
	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", recorder.Code)
	}
	if got := recorder.Header().Get("Retry-After"); got != "90" {
		t.Fatalf("Retry-After = %q, want 90", got)
	}
	if body := recorder.Body.String(); !strings.Contains(body, `"code":"login_rate_limited"`) {
		t.Fatalf("body = %s", body)
	}
}

func TestPhonePasswordFloodWithoutWaitHintIsStillRateLimited(t *testing.T) {
	t.Parallel()
	mapped := mapServiceError(&authn.LoginRateLimitError{Detail: "PHONE_PASSWORD_FLOOD"})
	var problem *Problem
	if !errors.As(mapped, &problem) {
		t.Fatalf("mapped error = %T, want *Problem", mapped)
	}
	if problem.Status != http.StatusTooManyRequests || problem.Code != "login_rate_limited" {
		t.Fatalf("problem = %+v", problem)
	}
	if problem.RetryAfter != 0 {
		t.Fatalf("RetryAfter = %d, want 0 when Telegram gave no hint", problem.RetryAfter)
	}
}

func TestInvalidTelegramCodeHasItsOwnProblem(t *testing.T) {
	t.Parallel()
	mapped := mapServiceError(fmt.Errorf("verify: %w", authn.ErrCodeInvalid))
	var problem *Problem
	if !errors.As(mapped, &problem) {
		t.Fatalf("mapped error = %T, want *Problem", mapped)
	}
	if problem.Status != http.StatusUnprocessableEntity || problem.Code != "telegram_code_invalid" {
		t.Fatalf("problem = %+v", problem)
	}
}

func TestTelegramPasswordInvalidKeepsItsOwnCode(t *testing.T) {
	t.Parallel()
	mapped := mapServiceError(fmt.Errorf("verify: %w", authn.ErrPasswordInvalid))
	var problem *Problem
	if !errors.As(mapped, &problem) {
		t.Fatalf("mapped error = %T, want *Problem", mapped)
	}
	if problem.Status != http.StatusUnauthorized || problem.Code != "telegram_password_invalid" {
		t.Fatalf("problem = %+v", problem)
	}
}
