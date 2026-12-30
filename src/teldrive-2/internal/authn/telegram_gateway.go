package authn

import (
	"context"
	"errors"
	"time"
)

var (
	ErrCodeInvalid       = errors.New("Telegram login code is invalid")
	ErrPasswordRequired  = errors.New("Telegram two-step password is required")
	ErrPasswordInvalid   = errors.New("Telegram two-step password is invalid")
	ErrLoginStateInvalid = errors.New("Telegram login state is invalid")
	// ErrLoginRateLimited means Telegram itself refused the login attempt for
	// now (PHONE_PASSWORD_FLOOD or FLOOD_WAIT): sending a code, guessing codes
	// or guessing the two-step password happened too often. It is not a server
	// fault and retrying immediately only extends the restriction.
	ErrLoginRateLimited = errors.New("Telegram is temporarily limiting login attempts")
)

// LoginRateLimitError carries how long Telegram asked us to wait, when the RPC
// error included a FLOOD_WAIT_<seconds> hint (PHONE_PASSWORD_FLOOD has none).
type LoginRateLimitError struct {
	RetryAfter time.Duration
	Detail     string
}

func (e *LoginRateLimitError) Error() string {
	if e == nil {
		return ErrLoginRateLimited.Error()
	}
	if e.Detail != "" {
		return e.Detail
	}
	return ErrLoginRateLimited.Error()
}

// Unwrap lets errors.Is(err, ErrLoginRateLimited) match.
func (e *LoginRateLimitError) Unwrap() error { return ErrLoginRateLimited }

type TelegramUser struct {
	ID          int64
	DisplayName string
	Username    string
	Premium     bool
}

type LoginStep struct {
	State            []byte
	User             *TelegramUser
	Session          []byte
	PasswordRequired bool
	QRURL            string
	QRExpiresAt      time.Time
}

type TelegramLogin interface {
	Start(context.Context, string) (LoginStep, error)
	StartQR(context.Context) (LoginStep, error)
	PollQR(context.Context, []byte) (LoginStep, error)
	VerifyCode(context.Context, string, []byte, string) (LoginStep, error)
	VerifyPassword(context.Context, []byte, string) (LoginStep, error)
}
