//go:build unit

package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type emailServiceRepoStub struct {
	values map[string]string
}

func (s *emailServiceRepoStub) Get(ctx context.Context, key string) (*Setting, error) {
	panic("unexpected Get call")
}

func (s *emailServiceRepoStub) GetValue(ctx context.Context, key string) (string, error) {
	v, ok := s.values[key]
	if !ok {
		return "", ErrSettingNotFound
	}
	return v, nil
}

func (s *emailServiceRepoStub) Set(ctx context.Context, key, value string) error {
	panic("unexpected Set call")
}

func (s *emailServiceRepoStub) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	for _, key := range keys {
		if v, ok := s.values[key]; ok {
			out[key] = v
		}
	}
	return out, nil
}

func (s *emailServiceRepoStub) SetMultiple(ctx context.Context, settings map[string]string) error {
	panic("unexpected SetMultiple call")
}

func (s *emailServiceRepoStub) GetAll(ctx context.Context) (map[string]string, error) {
	panic("unexpected GetAll call")
}

func (s *emailServiceRepoStub) Delete(ctx context.Context, key string) error {
	panic("unexpected Delete call")
}

type workerEmailCacheStub struct{}

func (s *workerEmailCacheStub) GetVerificationCode(ctx context.Context, email string) (*VerificationCodeData, error) {
	return nil, errors.New("unexpected")
}

func (s *workerEmailCacheStub) SetVerificationCode(ctx context.Context, email string, data *VerificationCodeData, ttlDuration time.Duration) error {
	panic("unexpected SetVerificationCode call")
}

func (s *workerEmailCacheStub) DeleteVerificationCode(ctx context.Context, email string) error {
	panic("unexpected DeleteVerificationCode call")
}

func (s *workerEmailCacheStub) GetPasswordResetToken(ctx context.Context, email string) (*PasswordResetTokenData, error) {
	panic("unexpected GetPasswordResetToken call")
}

func (s *workerEmailCacheStub) SetPasswordResetToken(ctx context.Context, email string, data *PasswordResetTokenData, ttlDuration time.Duration) error {
	panic("unexpected SetPasswordResetToken call")
}

func (s *workerEmailCacheStub) DeletePasswordResetToken(ctx context.Context, email string) error {
	panic("unexpected DeletePasswordResetToken call")
}

func (s *workerEmailCacheStub) IsPasswordResetEmailInCooldown(ctx context.Context, email string) bool {
	return false
}

func (s *workerEmailCacheStub) SetPasswordResetEmailCooldown(ctx context.Context, email string, ttlDuration time.Duration) error {
	panic("unexpected SetPasswordResetEmailCooldown call")
}

func TestEmailService_SendEmail_UsesWorkerHTTPProvider(t *testing.T) {
	t.Parallel()

	var gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		gotBody = string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer server.Close()

	repo := &emailServiceRepoStub{
		values: map[string]string{
			SettingKeyEmailProvider:     string(EmailProviderWorkerHTTP),
			SettingKeyWorkerHTTPAPIURL:  server.URL,
			SettingKeyWorkerHTTPToken:   "worker-token",
			SettingKeyWorkerHTTPFromName:"Sub2API",
		},
	}

	svc := NewEmailService(repo, nil)
	err := svc.SendEmail(context.Background(), "alice@example.com", "hello", "<b>world</b>")
	require.NoError(t, err)
	require.Contains(t, gotBody, `"token":"worker-token"`)
	require.Contains(t, gotBody, `"to_mail":"alice@example.com"`)
	require.Contains(t, gotBody, `"subject":"hello"`)
	require.Contains(t, gotBody, `"from_name":"Sub2API"`)
	require.Contains(t, gotBody, `"is_html":true`)
}

func TestEmailService_SendEmail_WorkerHTTPRequiresToken(t *testing.T) {
	t.Parallel()

	repo := &emailServiceRepoStub{
		values: map[string]string{
			SettingKeyEmailProvider:    string(EmailProviderWorkerHTTP),
			SettingKeyWorkerHTTPAPIURL: "https://mailapi.7ontop.eu.cc/external/api/send_mail",
		},
	}

	svc := NewEmailService(repo, nil)
	err := svc.SendEmail(context.Background(), "alice@example.com", "hello", "world")
	require.ErrorIs(t, err, ErrEmailNotConfigured)
}

func TestEmailService_SendEmail_WorkerHTTPPropagatesServerError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	defer server.Close()

	repo := &emailServiceRepoStub{
		values: map[string]string{
			SettingKeyEmailProvider:    string(EmailProviderWorkerHTTP),
			SettingKeyWorkerHTTPAPIURL: server.URL,
			SettingKeyWorkerHTTPToken:  "worker-token",
		},
	}

	svc := NewEmailService(repo, nil)
	err := svc.SendEmail(context.Background(), "alice@example.com", "hello", "world")
	require.Error(t, err)
	require.Contains(t, strings.ToLower(err.Error()), "boom")
}
