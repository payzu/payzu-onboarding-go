package onboarding

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/payzu/payzu-onboarding-go/generated"
)

func staticClient(t *testing.T, baseURL string) *Client {
	t.Helper()
	client, err := New(Options{BaseURL: baseURL + "/", Audience: "tenant-a", Auth: StaticToken{Source: Token("api-token")}})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestMontaRotaQueryEBearerDasLeituras(t *testing.T) {
	api := newFakeAPI(t, func(call recordedCall) (int, any) {
		switch {
		case strings.HasPrefix(call.Path, "/v1/proposals?"):
			return http.StatusOK, map[string]any{"items": []any{summary}, "nextCursor": nil}
		case strings.HasPrefix(call.Path, "/v1/proposals/lookup"):
			return http.StatusOK, detailAnswer()
		case strings.HasSuffix(call.Path, "/journey"):
			return http.StatusOK, journeyAnswer
		}
		return http.StatusOK, map[string]any{"proposalId": "prop_1", "files": []any{}}
	})
	client := staticClient(t, api.URL)
	ctx := context.Background()
	for _, lookup := range []ProposalLookup{{ID: "prop/1"}, {ClientCode: "hub:1"}, {TaxID: "123.456.789-09"}} {
		proposal, err := client.Proposals.Get(ctx, lookup)
		if err != nil {
			t.Fatal(err)
		}
		if proposal.Id != "prop_1" || proposal.Status != "IN_ANALYSIS" {
			t.Fatalf("consulta inesperada: %+v", proposal)
		}
	}
	page, err := client.Proposals.List(ctx, ListOptions{Status: []string{"IN_ANALYSIS", "WAITING_DATA"}, Limit: 10, Cursor: "c_1"})
	if err != nil {
		t.Fatal(err)
	}
	trail, err := client.Proposals.Journey(ctx, "prop_1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Proposals.Files(ctx, "prop_1"); err != nil {
		t.Fatal(err)
	}
	if page.Items[0].Id != "prop_1" || page.Items[0].Status != "IN_ANALYSIS" {
		t.Fatalf("página inesperada: %+v", page.Items[0])
	}
	if trail.ProposalId != "prop_1" || len(trail.Steps) != 1 || trail.Steps[0].Step != "PERSONAL_DATA" {
		t.Fatalf("tagueamento inesperado: %+v", trail)
	}
	calls := api.recorded()
	paths := []string{}
	for _, call := range calls {
		paths = append(paths, call.Method+" "+call.Path)
	}
	want := []string{
		"GET /v1/proposals/lookup?id=prop%2F1",
		"GET /v1/proposals/lookup?clientCode=hub%3A1",
		"POST /v1/proposals/lookup",
		"GET /v1/proposals?cursor=c_1&limit=10&status=IN_ANALYSIS&status=WAITING_DATA",
		"GET /v1/proposals/prop_1/journey",
		"GET /v1/proposals/prop_1/files",
	}
	if strings.Join(paths, ",") != strings.Join(want, ",") {
		t.Fatalf("rotas: %v", paths)
	}
	if len(calls[0].Body) != 0 || len(calls[1].Body) != 0 {
		t.Fatal("consulta GET com corpo")
	}
	doc := calls[2]
	if len(doc.Body) != 1 || doc.Body["taxId"] != "123.456.789-09" || doc.Header.Get("Content-Type") != "application/json" {
		t.Fatal("o POST deve enviar apenas taxId em JSON")
	}
	for _, call := range calls {
		if call.Header.Get("Authorization") != "Bearer api-token" {
			t.Fatalf("sem bearer em %s", call.Path)
		}
	}
	if !strings.HasPrefix(calls[0].Header.Get("User-Agent"), "payzu-onboarding-go/") {
		t.Fatalf("user agent: %s", calls[0].Header.Get("User-Agent"))
	}
}

func TestAutenticacaoFacialCriaListaComFiltrosEConsultaPorID(t *testing.T) {
	const captureURL = "https://verificacao.cliente.com.br/embed/k3N9xQ2vL7bT5wR8?h=app&s=y"
	api := newFakeAPI(t, func(call recordedCall) (int, any) {
		switch {
		case call.Method == http.MethodPost:
			return http.StatusCreated, map[string]any{
				"id": "face_1", "external_id": "login-1", "status": "pending", "capture_url": captureURL,
				"expires_at": "2026-12-16T14:15:00.000Z",
			}
		case strings.Contains(call.Path, "?"):
			return http.StatusOK, map[string]any{"items": []any{}, "next_cursor": nil}
		}
		return http.StatusOK, faceAnswer
	})
	client := staticClient(t, api.URL)
	ctx := context.Background()
	created, err := client.FaceAuthentications.Create(ctx, generated.CreateFaceAuthenticationRequest{
		ExternalId: "login-1", TaxId: "52998224725",
		Embed: &generated.FaceAuthenticationEmbed{Host: generated.PtrString("app"), ReturnUrl: generated.PtrString("meuapp://face")},
	})
	if err != nil || created.CaptureUrl != captureURL {
		t.Fatalf("criação: %+v %v", created, err)
	}
	if _, err := client.FaceAuthentications.List(ctx, FaceAuthenticationListOptions{
		Status: "approved", CreatedFrom: time.Date(2026, 12, 16, 0, 0, 0, 0, time.FixedZone("BRT", -3*60*60)), Limit: 10,
	}); err != nil {
		t.Fatal(err)
	}
	face, err := client.FaceAuthentications.Get(ctx, "face_1")
	if err != nil || face.ExternalId != "login-1" || face.GetTaxId() != "52998224725" {
		t.Fatalf("consulta: %+v %v", face, err)
	}
	paths := []string{}
	for _, call := range api.recorded() {
		paths = append(paths, call.Method+" "+call.Path)
	}
	want := []string{
		"POST /v1/face/authentications",
		"GET /v1/face/authentications?created_from=2026-12-16T00%3A00%3A00-03%3A00&limit=10&status=approved",
		"GET /v1/face/authentications/face_1",
	}
	if strings.Join(paths, ",") != strings.Join(want, ",") {
		t.Fatalf("rotas: %v", paths)
	}
}

func TestConsultaRecusadaMantemDocumentoForaDaURL(t *testing.T) {
	const taxID = "12345678000195"
	api := newFakeAPI(t, func(call recordedCall) (int, any) {
		return http.StatusNotFound, map[string]any{"code": "proposal_not_found"}
	})
	_, err := staticClient(t, api.URL).Proposals.Get(context.Background(), ProposalLookup{TaxID: taxID})
	var refusal *Error
	if !errors.As(err, &refusal) || refusal.Status != 404 || refusal.Code != "proposal_not_found" || strings.Contains(err.Error(), taxID) {
		t.Fatal("a consulta deve preservar a recusa sem incluir o documento")
	}
	calls := api.recorded()
	if len(calls) != 1 || calls[0].Method != http.MethodPost || calls[0].Path != "/v1/proposals/lookup" || calls[0].Body["taxId"] != taxID {
		t.Fatal("a consulta deve enviar o documento apenas no corpo do POST")
	}
}

func TestConsultaPorUmSoIdentificadorNenhumOuMaisDeUmNemChegaAAPI(t *testing.T) {
	api := newFakeAPI(t, func(call recordedCall) (int, any) {
		if call.Path == "/oauth/token" {
			return http.StatusOK, tokenAnswer("api-token", 900)
		}
		return http.StatusOK, detailAnswer()
	})
	// Com IDToken, nem a troca de token pode sair antes da recusa.
	client, err := New(Options{BaseURL: api.URL, Audience: "tenant-a", Auth: IDToken{Source: Token("google-id-token")}})
	if err != nil {
		t.Fatal(err)
	}
	for _, lookup := range []ProposalLookup{
		{},
		{ID: " "},
		{ClientCode: " "},
		{TaxID: "\t"},
		{ID: "prop_1", TaxID: "12345678909"},
		{ID: "prop_1", ClientCode: "erp:1"},
		{ClientCode: "erp:1", TaxID: "12345678909"},
		{ID: "prop_1", ClientCode: "erp:1", TaxID: "12345678909"},
	} {
		proposal, err := client.Proposals.Get(context.Background(), lookup)
		var refusal *Error
		if !errors.As(err, &refusal) || refusal.Kind != KindInvalidRequest || proposal != nil {
			t.Fatalf("%+v devia recusar com invalid_request, veio %v", lookup, err)
		}
		if refusal.Message != "Informe só um entre id, clientCode e taxId." {
			t.Fatalf("mensagem: %s", refusal.Message)
		}
	}
	if calls := api.recorded(); len(calls) != 0 {
		t.Fatalf("a recusa chamou a API: %+v", calls)
	}
}

func TestJornadaEmbutidaCadastroCriacaoELinkNovo(t *testing.T) {
	const embedURL = "https://p/embed/t?o=https%3A%2F%2Ferp.exemplo.com.br&s=y"
	settings := map[string]any{"allowedOrigins": []any{"https://erp.exemplo.com.br"}, "returnUrls": []any{"meuapp://abertura"}}
	embedded := map[string]any{}
	for key, value := range summary {
		embedded[key] = value
	}
	embedded["delivery"], embedded["journeyUrl"], embedded["embedUrl"] = "EMBEDDED", nil, embedURL
	api := newFakeAPI(t, func(call recordedCall) (int, any) {
		if call.Path == "/v1/settings/embed" {
			return http.StatusOK, settings
		}
		return http.StatusOK, embedded
	})
	client := staticClient(t, api.URL)
	ctx := context.Background()
	saved, err := client.Settings.UpdateEmbed(ctx, generated.UpdateEmbedSettingsRequest{
		AllowedOrigins: []string{"https://erp.exemplo.com.br"}, ReturnUrls: []string{"meuapp://abertura"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Settings.Embed(ctx); err != nil {
		t.Fatal(err)
	}
	request := *generated.NewCreateProposalRequest("erp:2", "COMPANY", "12345678000195")
	request.Embed = &generated.ProposalEmbed{Origin: generated.PtrString("https://erp.exemplo.com.br")}
	created, err := client.Proposals.Create(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	moved, err := client.Proposals.IssueLink(ctx, "prop_1", generated.IssueLinkRequest{
		Embed: &generated.ProposalEmbed{Host: generated.PtrString("app"), ReturnUrl: generated.PtrString("meuapp://abertura")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if saved.AllowedOrigins[0] != "https://erp.exemplo.com.br" {
		t.Fatalf("cadastro: %+v", saved)
	}
	if created.Delivery != "EMBEDDED" || created.JourneyUrl.Get() != nil || *created.EmbedUrl.Get() != embedURL {
		t.Fatalf("criação: %+v", created)
	}
	if *moved.EmbedUrl.Get() != embedURL {
		t.Fatalf("link novo: %+v", moved)
	}
	calls := api.recorded()
	routes := []string{}
	for _, call := range calls {
		routes = append(routes, call.Method+" "+call.Path)
	}
	want := "PUT /v1/settings/embed,GET /v1/settings/embed,POST /v1/proposals,POST /v1/proposals/prop_1/actions/issue-link"
	if strings.Join(routes, ",") != want {
		t.Fatalf("rotas: %v", routes)
	}
	createEmbed, ok := calls[2].Body["embed"].(map[string]any)
	if !ok || createEmbed["origin"] != "https://erp.exemplo.com.br" || calls[2].Body["journey"] != nil {
		t.Fatalf("corpo da criação: %v", calls[2].Body)
	}
	linkEmbed, ok := calls[3].Body["embed"].(map[string]any)
	if !ok || linkEmbed["host"] != "app" {
		t.Fatalf("corpo do link: %v", calls[3].Body)
	}
}

func TestDominioProprioPedeLeERemove(t *testing.T) {
	api := newFakeAPI(t, func(call recordedCall) (int, any) {
		if call.Method == http.MethodDelete {
			return http.StatusNoContent, nil
		}
		return http.StatusOK, domainAnswer
	})
	settings := staticClient(t, api.URL).Settings
	ctx := context.Background()
	if _, err := settings.UpdateDomain(ctx, *generated.NewUpdateTenantDomainRequest("conta.loja.exemplo")); err != nil {
		t.Fatal(err)
	}
	read, err := settings.Domain(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if pending := read.Pending.Get(); read.Active.Get() != nil || pending == nil || pending.Record.Value != "4f1c.dominios.exemplo" {
		t.Fatalf("domínio: %+v", read)
	}
	if err := settings.DeleteDomain(ctx); err != nil {
		t.Fatal(err)
	}
	calls := api.recorded()
	routes := []string{}
	for _, call := range calls {
		routes = append(routes, call.Method+" "+call.Path)
	}
	if strings.Join(routes, ",") != "PUT /v1/settings/domain,GET /v1/settings/domain,DELETE /v1/settings/domain" {
		t.Fatalf("rotas: %v", routes)
	}
	if calls[0].Body["host"] != "conta.loja.exemplo" {
		t.Fatalf("corpo do pedido: %v", calls[0].Body)
	}
}

func TestProblemDetailsViraErroComCodigo(t *testing.T) {
	api := newFakeAPI(t, func(recordedCall) (int, any) {
		return http.StatusGone, map[string]any{"type": "about:blank", "title": "proposal_expired", "status": 410,
			"code": "proposal_expired", "detail": "O prazo da proposta venceu.", "requestId": "req_1"}
	})
	_, err := staticClient(t, api.URL).Proposals.IssueLink(context.Background(), "prop_1", generated.IssueLinkRequest{})
	var refusal *Error
	if !errors.As(err, &refusal) {
		t.Fatalf("esperava *Error, veio %v", err)
	}
	if refusal.Kind != KindAPI || refusal.Status != 410 || refusal.Code != "proposal_expired" || refusal.RequestID != "req_1" {
		t.Fatalf("erro inesperado: %+v", refusal)
	}
	if refusal.Message != "O prazo da proposta venceu." {
		t.Fatalf("mensagem: %s", refusal.Message)
	}
}

func TestAPIForaDoArEErroDeRede(t *testing.T) {
	client := staticClient(t, "http://127.0.0.1:9")
	_, err := client.Proposals.Get(context.Background(), ProposalLookup{ID: "prop_1"})
	var refusal *Error
	if !errors.As(err, &refusal) || refusal.Kind != KindNetwork {
		t.Fatalf("esperava erro de rede, veio %v", err)
	}
}

func TestOpcoesObrigatorias(t *testing.T) {
	_, err := New(Options{BaseURL: " ", Audience: "tenant-a", Auth: StaticToken{Source: Token("t")}})
	var refusal *Error
	if !errors.As(err, &refusal) || refusal.Kind != KindInvalidRequest {
		t.Fatalf("esperava invalid_request, veio %v", err)
	}
	_, err = New(Options{BaseURL: "https://api", Audience: "tenant-a"})
	if !errors.As(err, &refusal) || refusal.Kind != KindInvalidRequest {
		t.Fatalf("sem Auth devia recusar, veio %v", err)
	}
	for _, baseURL := range []string{"https://api\x7f", "api.abrirconta.payzu.com.br", "ftp://api", "https://", "http://api.exemplo.com"} {
		_, err = New(Options{BaseURL: baseURL, Audience: "tenant-a", Auth: IDToken{Source: Token("t")}})
		if !errors.As(err, &refusal) || refusal.Kind != KindInvalidRequest {
			t.Fatalf("BaseURL %q devia recusar, veio %v", baseURL, err)
		}
	}
	for _, baseURL := range []string{"http://localhost:8090", "http://127.0.0.1:8090", "http://[::1]:8090"} {
		if _, err := New(Options{BaseURL: baseURL, Audience: "tenant-a", Auth: IDToken{Source: Token("t")}}); err != nil {
			t.Fatalf("BaseURL local %q devia passar, veio %v", baseURL, err)
		}
	}
}

func TestServidorTrocadoDepoisDeNewTambemNaoLevaCredencialSemTLS(t *testing.T) {
	api := newFakeAPI(t, func(recordedCall) (int, any) { return http.StatusOK, map[string]any{"items": []any{}} })
	client, err := New(Options{BaseURL: api.URL, Audience: "tenant-a", Auth: StaticToken{Source: Token("api-token")}})
	if err != nil {
		t.Fatal(err)
	}
	client.API.GetConfig().Servers = generated.ServerConfigurations{{URL: "http://api.exemplo.com"}}
	_, err = client.Proposals.Files(context.Background(), "prop_1")
	var refusal *Error
	if !errors.As(err, &refusal) || refusal.Kind != KindInvalidRequest || len(api.recorded()) != 0 {
		t.Fatalf("esperava recusa antes de sair, veio %v (%d chamadas)", err, len(api.recorded()))
	}
}

func TestIDTokenETrocadoAntesDaPrimeiraChamada(t *testing.T) {
	api := newFakeAPI(t, func(call recordedCall) (int, any) {
		if call.Path == "/oauth/token" {
			return http.StatusOK, tokenAnswer("api-token", 900)
		}
		return http.StatusOK, summary
	})
	client, err := New(Options{BaseURL: api.URL, Audience: "tenant-a", Auth: IDToken{Source: Token("google-id-token")}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Proposals.Cancel(context.Background(), "prop_1", generated.ProposalActionRequest{ExpectedVersion: 3}); err != nil {
		t.Fatal(err)
	}
	calls := api.recorded()
	if calls[0].Body["subject_token"] != "google-id-token" || calls[0].Body["audience"] != "tenant-a" {
		t.Fatalf("troca: %+v", calls[0].Body)
	}
	if calls[1].Path != "/v1/proposals/prop_1/actions/cancel" || calls[1].Header.Get("Authorization") != "Bearer api-token" {
		t.Fatalf("cancelamento: %s %s", calls[1].Path, calls[1].Header.Get("Authorization"))
	}
	if calls[1].Body["expectedVersion"] != float64(3) {
		t.Fatalf("corpo: %+v", calls[1].Body)
	}
}
