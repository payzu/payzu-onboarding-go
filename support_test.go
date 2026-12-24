package onboarding

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

type recordedCall struct {
	Method string
	Path   string
	Header http.Header
	Body   map[string]any
}

// fakeAPI é a API de mentira: responde por respond e guarda cada chamada.
type fakeAPI struct {
	*httptest.Server
	mu      sync.Mutex
	calls   []recordedCall
	respond func(call recordedCall) (int, any)
}

func newFakeAPI(t *testing.T, respond func(call recordedCall) (int, any)) *fakeAPI {
	t.Helper()
	api := &fakeAPI{respond: respond}
	api.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		call := recordedCall{Method: r.Method, Path: r.URL.RequestURI(), Header: r.Header.Clone()}
		_ = json.Unmarshal(raw, &call.Body)
		api.mu.Lock()
		api.calls = append(api.calls, call)
		api.mu.Unlock()
		status, body := api.respond(call)
		contentType := "application/json"
		if status >= http.StatusBadRequest {
			contentType = "application/problem+json"
		}
		w.Header().Set("content-type", contentType)
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(api.Close)
	return api
}

func (f *fakeAPI) recorded() []recordedCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]recordedCall(nil), f.calls...)
}

var domainAnswer = map[string]any{
	"active": nil,
	"pending": map[string]any{
		"host": "conta.loja.exemplo", "status": "pending_dns", "problem": "cname_not_found",
		"record":       map[string]any{"type": "CNAME", "name": "conta.loja.exemplo", "value": "4f1c.dominios.exemplo"},
		"requested_at": "2026-12-22T14:00:00.000Z", "last_checked_at": nil,
	},
}

var faceAnswer = map[string]any{
	"id": "face_1", "external_id": "login-1", "status": "approved", "tax_id": "52998224725",
	"rejection_reason": nil, "finished_at": "2026-12-16T14:02:41.000Z",
}

func tokenAnswer(token string, expiresIn int) map[string]any {
	return map[string]any{
		"access_token":      token,
		"issued_token_type": "urn:ietf:params:oauth:token-type:access_token",
		"token_type":        "Bearer",
		"expires_in":        expiresIn,
		"scope":             "proposals:read",
	}
}

var summary = map[string]any{
	"id": "prop_1", "clientCode": "erp:1", "type": "COMPANY", "taxId": "12345678000195", "contact": "5511999990000",
	"status": "IN_ANALYSIS", "delivery": "LINK", "expiresAt": "2026-10-23T18:40:12.000Z",
	"submittedAt": "2026-10-16T18:51:03.000Z", "decidedAt": nil, "version": 3,
	"createdAt": "2026-10-16T18:40:12.000Z", "updatedAt": "2026-10-16T18:52:41.000Z",
}

// detailAnswer é a resposta da consulta: o resumo mais metadados, contato confirmado, etapas e documentos.
func detailAnswer() map[string]any {
	answer := map[string]any{"metadata": map[string]any{}, "contactVerifiedAt": nil, "steps": []any{}, "documents": []any{}}
	maps.Copy(answer, summary)
	return answer
}

// journeyAnswer é o tagueamento: só proposalId, status, currentStep e steps.
var journeyAnswer = map[string]any{
	"proposalId": "prop_1", "status": "IN_ANALYSIS", "currentStep": nil,
	"steps": []any{map[string]any{
		"step": "PERSONAL_DATA", "type": "PERSONAL_DATA", "position": 1, "status": "DONE",
		"startedAt": "2026-10-16T18:41:00.000Z", "completedAt": "2026-10-16T18:45:00.000Z",
	}},
}
