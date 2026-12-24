package onboarding

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/payzu/payzu-onboarding-go/generated"
)

const defaultTimeout = 30 * time.Second

// Options configura o cliente.
type Options struct {
	// BaseURL da API (https://api.abrirconta.payzu.com.br), sem barra no fim.
	BaseURL string
	// Audience é o tenant em nome de quem o cliente age.
	Audience string
	Auth     Auth
	// Scopes pedidos na troca; vazio pede todos os escopos do grant.
	Scopes []string
	// HTTPClient usado nas chamadas; o padrão tem tempo limite de 30 s.
	HTTPClient *http.Client
	// Now é o relógio, para testes.
	Now func() time.Time
}

// Client é o cliente da API de abertura de conta. Crie um por processo; os recursos dividem o mesmo token.
type Client struct {
	Proposals           *ProposalsService
	FaceAuthentications *FaceAuthenticationsService
	Settings            *SettingsService
	// API é o cliente gerado, para uma rota que os recursos não embrulham (use Client.Context para o token).
	API   *generated.APIClient
	token TokenSource
}

// New cria o cliente; recusa opção obrigatória ausente com KindInvalidRequest.
func New(options Options) (*Client, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(options.BaseURL), "/")
	if baseURL == "" || strings.TrimSpace(options.Audience) == "" {
		return nil, &Error{Kind: KindInvalidRequest, Message: "Informe BaseURL e Audience ao criar o cliente."}
	}
	if parsed, err := url.Parse(baseURL); err != nil || parsed.Host == "" || !isSecureDestination(parsed) {
		return nil, &Error{Kind: KindInvalidRequest, Message: "BaseURL precisa ser https (http só em localhost).", Cause: err}
	}
	httpClient := options.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultTimeout}
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	guarded := guardedClient(httpClient)
	token, err := accessTokenSource(options.Auth, exchangeConfig{
		baseURL:  baseURL,
		audience: options.Audience,
		scopes:   options.Scopes,
		http:     guarded,
		metadata: httpClient,
		now:      now,
	})
	if err != nil {
		return nil, err
	}
	configuration := generated.NewConfiguration()
	configuration.Servers = generated.ServerConfigurations{{URL: baseURL}}
	configuration.HTTPClient = guarded
	api := generated.NewAPIClient(configuration)
	client := &Client{API: api, token: token}
	client.Proposals = &ProposalsService{client: client}
	client.FaceAuthentications = &FaceAuthenticationsService{client: client}
	client.Settings = &SettingsService{client: client}
	return client, nil
}

// Context devolve ctx com o token da API, para chamar Client.API direto.
func (c *Client) Context(ctx context.Context) (context.Context, error) {
	token, err := c.token(ctx)
	if err != nil {
		return nil, err
	}
	return context.WithValue(ctx, generated.ContextAccessToken, token), nil
}

// call injeta o token e traduz toda recusa em *Error.
func call[Result any](c *Client, ctx context.Context, run func(context.Context) (Result, *http.Response, error)) (Result, error) {
	var zero Result
	authorized, err := c.Context(ctx)
	if err != nil {
		return zero, err
	}
	result, response, err := run(authorized)
	if err != nil {
		return zero, errorOf(response, err)
	}
	return result, nil
}

// isSecureDestination diz se a URL pode levar o ID token e o token da API: só https, e http apenas no próprio
// computador (testes e API local).
func isSecureDestination(target *url.URL) bool {
	switch target.Scheme {
	case "https":
		return true
	case "http":
		host := target.Hostname()
		return host == "localhost" || host == "127.0.0.1" || host == "::1"
	default:
		return false
	}
}

// credentialGuard recusa, antes de sair, pedido para destino que não pode levar credencial: Client.API deixa trocar
// os servidores depois de New, e a URL conferida ali não basta.
type credentialGuard struct {
	next http.RoundTripper
}

func (g credentialGuard) RoundTrip(request *http.Request) (*http.Response, error) {
	if !isSecureDestination(request.URL) {
		return nil, &Error{Kind: KindInvalidRequest, Message: "BaseURL precisa ser https (http só em localhost)."}
	}
	return g.next.RoundTrip(request)
}

// guardedClient é uma cópia do cliente HTTP com a guarda no transporte; o original continua como o integrador o deu.
func guardedClient(client *http.Client) *http.Client {
	next := client.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	guarded := *client
	guarded.Transport = credentialGuard{next: next}
	return &guarded
}
