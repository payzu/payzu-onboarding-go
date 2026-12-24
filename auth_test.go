package onboarding

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"
)

func exchangeOf(api *fakeAPI, clock *time.Time, scopes []string) *tokenExchange {
	return &tokenExchange{
		idToken: Token("id-token"),
		config: exchangeConfig{
			baseURL: api.URL, audience: "tenant-a", scopes: scopes, http: http.DefaultClient,
			now: func() time.Time { return *clock },
		},
	}
}

func TestGuardaOTokenERenovaUmMinutoAntesDeVencer(t *testing.T) {
	issued := []string{"t1", "t2"}
	api := newFakeAPI(t, func(recordedCall) (int, any) {
		next := issued[0]
		issued = issued[1:]
		return http.StatusOK, tokenAnswer(next, 900)
	})
	clock := time.Unix(0, 0)
	exchange := exchangeOf(api, &clock, nil)
	first, _ := exchange.token(context.Background())
	clock = clock.Add(839 * time.Second)
	cached, _ := exchange.token(context.Background())
	clock = clock.Add(2 * time.Second)
	renewed, _ := exchange.token(context.Background())
	if first != "t1" || cached != "t1" || renewed != "t2" || len(api.recorded()) != 2 {
		t.Fatalf("cache: %s %s %s (%d trocas)", first, cached, renewed, len(api.recorded()))
	}
}

func TestExpiresInZeroRenovaNaProximaChamadaEAusenteValeOPadrao(t *testing.T) {
	answers := []map[string]any{
		{"access_token": "t1", "token_type": "Bearer", "expires_in": 0},
		{"access_token": "t2", "token_type": "Bearer"},
		{"access_token": "t3", "token_type": "Bearer", "expires_in": 900},
	}
	api := newFakeAPI(t, func(recordedCall) (int, any) {
		next := answers[0]
		answers = answers[1:]
		return http.StatusOK, next
	})
	clock := time.Unix(0, 0)
	exchange := exchangeOf(api, &clock, nil)
	first, _ := exchange.token(context.Background())
	second, _ := exchange.token(context.Background())
	clock = clock.Add(839 * time.Second)
	cached, _ := exchange.token(context.Background())
	if first != "t1" || second != "t2" || cached != "t2" || len(api.recorded()) != 2 {
		t.Fatalf("expires_in: %s %s %s (%d trocas)", first, second, cached, len(api.recorded()))
	}
}

func TestPedidosJuntosFazemUmaTrocaSo(t *testing.T) {
	api := newFakeAPI(t, func(recordedCall) (int, any) {
		time.Sleep(200 * time.Millisecond)
		return http.StatusOK, tokenAnswer("api-token", 900)
	})
	clock := time.Unix(0, 0)
	exchange := exchangeOf(api, &clock, nil)
	var wait sync.WaitGroup
	for range 5 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			if token, err := exchange.token(context.Background()); err != nil || token != "api-token" {
				t.Errorf("token: %s %v", token, err)
			}
		}()
	}
	wait.Wait()
	if len(api.recorded()) != 1 {
		t.Fatalf("esperava uma troca, foram %d", len(api.recorded()))
	}
}

func TestEsperaPeloTokenRespeitaOContextoDeQuemEspera(t *testing.T) {
	release := make(chan struct{})
	api := newFakeAPI(t, func(recordedCall) (int, any) {
		<-release
		return http.StatusOK, tokenAnswer("api-token", 900)
	})
	clock := time.Unix(0, 0)
	exchange := exchangeOf(api, &clock, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := exchange.token(ctx)
	var refusal *Error
	if !errors.As(err, &refusal) || refusal.Kind != KindNetwork || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("esperava espera interrompida, veio %v", err)
	}
	close(release)
	value, err := exchange.token(context.Background())
	if err != nil || value != "api-token" || len(api.recorded()) != 1 {
		t.Fatalf("a troca começada continua valendo: %q %v (%d trocas)", value, err, len(api.recorded()))
	}
}

func TestEscoposVaoNaTroca(t *testing.T) {
	api := newFakeAPI(t, func(recordedCall) (int, any) { return http.StatusOK, tokenAnswer("api-token", 900) })
	clock := time.Unix(0, 0)
	if _, err := exchangeOf(api, &clock, []string{"proposals:read", "proposals:write"}).token(context.Background()); err != nil {
		t.Fatal(err)
	}
	body := api.recorded()[0].Body
	if _, sent := body["actor"]; body["scope"] != "proposals:read proposals:write" || sent {
		t.Fatalf("troca: %+v", body)
	}
}

func TestRecusaDaTrocaViraErroDeAutenticacao(t *testing.T) {
	api := newFakeAPI(t, func(recordedCall) (int, any) {
		return http.StatusBadRequest, map[string]any{"error": "invalid_grant", "error_description": "sem grant"}
	})
	clock := time.Unix(0, 0)
	_, err := exchangeOf(api, &clock, nil).token(context.Background())
	var refusal *Error
	if !errors.As(err, &refusal) || refusal.Kind != KindAuth || refusal.Status != 400 || refusal.Code != "invalid_grant" {
		t.Fatalf("esperava auth/invalid_grant, veio %v", err)
	}
}
