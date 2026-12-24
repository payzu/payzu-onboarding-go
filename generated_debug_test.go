package onboarding

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"regexp"
	"testing"

	"github.com/payzu/payzu-onboarding-go/generated"
)

func TestGeneratedOAuthDebug(t *testing.T) {
	var logs bytes.Buffer
	writer, flags := log.Writer(), log.Flags()
	log.SetOutput(&logs)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(writer)
		log.SetFlags(flags)
	})

	api := newFakeAPI(t, func(call recordedCall) (int, any) {
		if call.Body["subject_token"] == "refused" {
			return http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": "private"}
		}
		return http.StatusOK, tokenAnswer("private-response", 900)
	})
	config := generated.NewConfiguration()
	config.Servers = generated.ServerConfigurations{{URL: api.URL}}
	config.AddDefaultHeader("Authorization", "Bearer private-header")
	client := generated.NewAPIClient(config)
	exchange := func(ctx context.Context, subject string) error {
		input := generated.NewTokenExchangeRequest(grantType, subject, idTokenType, "tenant")
		token, _, err := client.OAuthAPI.ExchangeToken(ctx).TokenExchangeRequest(*input).Execute()
		if err == nil && token.AccessToken != "private-response" {
			t.Fatal("unexpected token")
		}
		return err
	}
	check := func(status string) {
		t.Helper()
		if !regexp.MustCompile(`^operation=OAuthAPIService\.ExchangeToken status=` + status + ` durationMs=\d+\n$`).Match(logs.Bytes()) {
			t.Error("expected only the operation, status and duration")
		}
		logs.Reset()
	}

	if err := exchange(context.Background(), "private-request"); err != nil || logs.Len() != 0 {
		t.Fatal("debugging must be off by default")
	}
	config.Debug = true
	if err := exchange(context.Background(), "private-request"); err != nil {
		t.Fatal(err)
	}
	check("200")
	if err := exchange(context.Background(), "refused"); err == nil {
		t.Fatal("expected OAuth error")
	}
	check("400")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := exchange(ctx, "private-request"); err == nil {
		t.Fatal("expected cancellation")
	}
	check("unknown")
}
