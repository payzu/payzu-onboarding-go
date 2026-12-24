package onboarding

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	exchangePath      = "/oauth/token"
	grantType         = "urn:ietf:params:oauth:grant-type:token-exchange"
	idTokenType       = "urn:ietf:params:oauth:token-type:id_token"
	defaultExpiresIn  = 900 * time.Second
	renewalMargin     = time.Minute
	exchangeTimeout   = 30 * time.Second
	metadataIdentity  = "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/identity"
	maxTokenBodyBytes = 1 << 20
)

// TokenSource devolve um token (ID token Google ou token da API) quando um é preciso.
type TokenSource func(ctx context.Context) (string, error)

// Auth é como o cliente prova quem é: GoogleAuth, IDToken ou StaticToken.
type Auth interface {
	isAuth()
}

// GoogleAuth usa o ID token da conta de serviço em que o processo roda, pelo metadata server (Cloud Run, GKE, GCE).
// Fora do GCP, use IDToken com google.golang.org/api/idtoken.NewTokenSource.
type GoogleAuth struct {
	// Audience do ID token; vazio usa a BaseURL.
	Audience string
}

// IDToken troca um ID token Google obtido de outro jeito pelo token da API.
type IDToken struct {
	Source TokenSource
}

// StaticToken usa um token da própria API, obtido por fora, como está.
type StaticToken struct {
	Source TokenSource
}

func (GoogleAuth) isAuth()  {}
func (IDToken) isAuth()     {}
func (StaticToken) isAuth() {}

// Token devolve uma TokenSource fixa, para IDToken e StaticToken.
func Token(value string) TokenSource {
	return func(context.Context) (string, error) { return value, nil }
}

type exchangeConfig struct {
	baseURL  string
	audience string
	scopes   []string
	// http leva credencial (a troca de token) e só fala com destino seguro; metadata é o cliente sem essa guarda,
	// porque o metadata server do Google responde por http no próprio host.
	http     *http.Client
	metadata *http.Client
	now      func() time.Time
}

// tokenExchange troca o ID token pelo token da API (RFC 8693) e o guarda até perto de vencer. Pedidos juntos esperam
// uma troca só, cada um até o próprio contexto acabar; o mutex nunca fica preso durante a chamada HTTP.
type tokenExchange struct {
	idToken TokenSource
	config  exchangeConfig
	mu      sync.Mutex
	value   string
	renewAt time.Time
	pending *pendingExchange
}

// pendingExchange é a troca em andamento: done fecha quando value e err estão prontos.
type pendingExchange struct {
	done  chan struct{}
	value string
	err   error
}

func (e *tokenExchange) token(ctx context.Context) (string, error) {
	e.mu.Lock()
	if e.value != "" && e.config.now().Before(e.renewAt) {
		value := e.value
		e.mu.Unlock()
		return value, nil
	}
	pending := e.pending
	if pending == nil {
		pending = &pendingExchange{done: make(chan struct{})}
		e.pending = pending
		// A troca não morre com o contexto de quem a começou (os outros que esperam por ela continuam valendo), mas
		// tem prazo próprio, mesmo com um http.Client sem timeout.
		exchangeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), exchangeTimeout)
		go func() {
			defer cancel()
			e.run(exchangeCtx, pending)
		}()
	}
	e.mu.Unlock()
	select {
	case <-pending.done:
		return pending.value, pending.err
	case <-ctx.Done():
		return "", &Error{Kind: KindNetwork, Message: "A espera pelo token foi interrompida.", Cause: ctx.Err()}
	}
}

func (e *tokenExchange) run(ctx context.Context, pending *pendingExchange) {
	value, lifetime, err := e.exchange(ctx)
	e.mu.Lock()
	if err == nil {
		margin := min(renewalMargin, lifetime/2)
		e.value, e.renewAt = value, e.config.now().Add(lifetime-margin)
	}
	e.pending = nil
	e.mu.Unlock()
	pending.value, pending.err = value, err
	close(pending.done)
}

type exchangeAnswer struct {
	AccessToken      string   `json:"access_token"`
	ExpiresIn        *float64 `json:"expires_in"`
	Error            string   `json:"error"`
	ErrorDescription string   `json:"error_description"`
}

func (e *tokenExchange) exchange(ctx context.Context) (string, time.Duration, error) {
	subject, err := e.idToken(ctx)
	if err != nil {
		return "", 0, &Error{Kind: KindAuth, Message: "Não foi possível obter o ID token.", Cause: err}
	}
	payload := map[string]any{
		"grant_type":         grantType,
		"subject_token_type": idTokenType,
		"subject_token":      subject,
		"audience":           e.config.audience,
	}
	if len(e.config.scopes) > 0 {
		payload["scope"] = strings.Join(e.config.scopes, " ")
	}
	body, _ := json.Marshal(payload)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, e.config.baseURL+exchangePath, bytes.NewReader(body))
	if err != nil {
		return "", 0, &Error{Kind: KindInvalidRequest, Message: "BaseURL inválida para a troca de token.", Cause: err}
	}
	request.Header.Set("content-type", "application/json")
	request.Header.Set("accept", "application/json")
	response, err := e.config.http.Do(request)
	if err != nil {
		return "", 0, &Error{Kind: KindNetwork, Message: "A troca de token não chegou à API.", Cause: err}
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(response.Body, maxTokenBodyBytes))
	var answer exchangeAnswer
	if json.Unmarshal(raw, &answer) != nil || response.StatusCode >= http.StatusMultipleChoices || answer.AccessToken == "" {
		return "", 0, &Error{
			Kind:    KindAuth,
			Status:  response.StatusCode,
			Code:    answer.Error,
			Problem: problemOf(raw),
			Message: fmt.Sprintf("A troca de token falhou (%d).", response.StatusCode),
		}
	}
	// Sem expires_in vale o padrão; com ele, o que a API disse, e zero ou menos renova na próxima chamada.
	lifetime := defaultExpiresIn
	if answer.ExpiresIn != nil {
		lifetime = time.Duration(max(0, *answer.ExpiresIn) * float64(time.Second))
	}
	return answer.AccessToken, lifetime, nil
}

// metadataIDToken pede ao metadata server do GCP o ID token da conta de serviço do processo.
func metadataIDToken(client *http.Client, audience string) TokenSource {
	return func(ctx context.Context) (string, error) {
		target := metadataIdentity + "?format=full&audience=" + url.QueryEscape(audience)
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return "", fmt.Errorf("audiência inválida para o metadata server: %w", err)
		}
		request.Header.Set("Metadata-Flavor", "Google")
		response, err := client.Do(request)
		if err != nil {
			return "", fmt.Errorf("metadata server inalcançável (fora do GCP use IDToken): %w", err)
		}
		defer response.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(response.Body, maxTokenBodyBytes))
		if response.StatusCode != http.StatusOK {
			return "", fmt.Errorf("metadata server respondeu %d", response.StatusCode)
		}
		return strings.TrimSpace(string(raw)), nil
	}
}

func accessTokenSource(auth Auth, config exchangeConfig) (TokenSource, error) {
	switch chosen := auth.(type) {
	case StaticToken:
		if chosen.Source == nil {
			return nil, &Error{Kind: KindInvalidRequest, Message: "StaticToken sem Source."}
		}
		return chosen.Source, nil
	case IDToken:
		if chosen.Source == nil {
			return nil, &Error{Kind: KindInvalidRequest, Message: "IDToken sem Source."}
		}
		exchange := &tokenExchange{idToken: chosen.Source, config: config}
		return exchange.token, nil
	case GoogleAuth:
		audience := chosen.Audience
		if audience == "" {
			audience = config.baseURL
		}
		exchange := &tokenExchange{idToken: metadataIDToken(config.metadata, audience), config: config}
		return exchange.token, nil
	default:
		return nil, &Error{Kind: KindInvalidRequest, Message: "Informe Auth ao criar o cliente."}
	}
}
