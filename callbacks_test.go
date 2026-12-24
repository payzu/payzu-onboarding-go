package onboarding

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"strconv"
	"testing"
	"time"
)

const callbackSecret = "segredo-do-tenant"

var callbackNow = time.Unix(1_760_000_000, 0)

func decidedBody() map[string]any {
	return map[string]any{
		"id": "cb_1", "event": "proposal.decided", "occurredAt": "2026-10-09T11:59:58.000Z", "attempt": 1,
		"proposal": summary, "data": map[string]any{"status": "APPROVED"},
	}
}

func signedHeader(body []byte, issued time.Time) http.Header {
	timestamp := strconv.FormatInt(issued.Unix(), 10)
	header := http.Header{}
	header.Set(CallbackTimestampHeader, timestamp)
	header.Set(CallbackSignatureHeader, SignCallback(callbackSecret, timestamp, body))
	return header
}

func verify(body []byte, header http.Header) error {
	_, err := VerifyCallback(header, body, callbackSecret, VerifyOptions{Now: func() time.Time { return callbackNow }})
	return err
}

func TestAceitaAEntregaAssinadaEDevolveOEventoNoTipoDele(t *testing.T) {
	body, _ := json.Marshal(decidedBody())
	envelope, err := VerifyCallback(signedHeader(body, callbackNow.Add(-2*time.Second)), body, callbackSecret,
		VerifyOptions{Now: func() time.Time { return callbackNow }})
	if err != nil {
		t.Fatal(err)
	}
	if envelope.CallbackProposalDecided == nil || envelope.CallbackProposalDecided.Data.Status != "APPROVED" {
		t.Fatalf("evento: %+v", envelope)
	}
	if envelope.CallbackProposalDecided.Proposal.Id != "prop_1" {
		t.Fatalf("proposta: %+v", envelope.CallbackProposalDecided.Proposal)
	}
}

func TestAceitaOResultadoDaAutenticacaoFacialQueNaoTemProposta(t *testing.T) {
	updated := map[string]any{
		"id": "cb_2", "event": "face_authentication.updated", "occurredAt": "2026-10-09T11:59:58.000Z", "attempt": 1,
		"face_authentication": faceAnswer, "data": map[string]any{"status": "approved", "rejection_reason": nil},
	}
	body, _ := json.Marshal(updated)
	envelope, err := VerifyCallback(signedHeader(body, callbackNow), body, callbackSecret,
		VerifyOptions{Now: func() time.Time { return callbackNow }})
	if err != nil {
		t.Fatal(err)
	}
	event := envelope.CallbackFaceAuthenticationUpdated
	if event == nil || event.FaceAuthentication.ExternalId != "login-1" || event.Data.Status != "approved" {
		t.Fatalf("evento: %+v", envelope)
	}
	withProposal := maps.Clone(updated)
	delete(withProposal, "face_authentication")
	withProposal["proposal"] = summary
	raw, _ := json.Marshal(withProposal)
	var refusal *Error
	if err := verify(raw, signedHeader(raw, callbackNow)); !errors.As(err, &refusal) || refusal.Kind != KindInvalidRequest {
		t.Fatalf("esperava invalid_request, veio %v", err)
	}
}

func TestRecusaAssinaturaTimestampECorpoForaDoFormato(t *testing.T) {
	body, _ := json.Marshal(decidedBody())
	wrong := signedHeader(body, callbackNow)
	wrong.Set(CallbackSignatureHeader, "sha256=00")
	cases := map[string]func() error{
		"assinatura":      func() error { return verify(body, wrong) },
		"sem cabeçalho":   func() error { return verify(body, http.Header{}) },
		"timestamp velho": func() error { return verify(body, signedHeader(body, callbackNow.Add(-301*time.Second))) },
		"sem segredo": func() error {
			_, err := VerifyCallback(signedHeader(body, callbackNow), body, "", VerifyOptions{Now: func() time.Time { return callbackNow }})
			return err
		},
	}
	for _, change := range []func(map[string]any){
		func(b map[string]any) { b["data"] = map[string]any{} },
		func(b map[string]any) { b["event"], b["id"] = "proposal.renamed", 1 },
		func(b map[string]any) { b["event"], b["attempt"] = "proposal.renamed", "1" },
		func(b map[string]any) { b["event"], b["proposal"] = "proposal.renamed", map[string]any{} },
		func(b map[string]any) { b["event"], b["data"] = "proposal.renamed", []any{} },
		func(b map[string]any) { b["event"], b["data"] = "proposal.renamed", nil },
		func(b map[string]any) { delete(b, "occurredAt"); b["event"] = "proposal.renamed" },
		func(b map[string]any) { b["event"] = 7 },
	} {
		variant := maps.Clone(decidedBody())
		change(variant)
		raw, _ := json.Marshal(variant)
		cases["formato "+string(raw)] = func() error { return verify(raw, signedHeader(raw, callbackNow)) }
	}
	for _, raw := range []string{"[]", "1", "null", "texto", "{não é json", "\xff\xfe"} {
		cases["corpo "+raw] = func() error { return verify([]byte(raw), signedHeader([]byte(raw), callbackNow)) }
	}
	unicodeTimestamp := signedHeader(body, callbackNow)
	unicodeTimestamp.Set(CallbackTimestampHeader, "²")
	unicodeTimestamp.Set(CallbackSignatureHeader, SignCallback(callbackSecret, "²", body))
	cases["timestamp com dígito que não é ASCII"] = func() error { return verify(body, unicodeTimestamp) }
	for name, run := range cases {
		var refusal *Error
		if err := run(); !errors.As(err, &refusal) || refusal.Kind != KindInvalidRequest {
			t.Errorf("%s: esperava invalid_request, veio %v", name, err)
		}
	}
}

func TestRecusaMotivoSemCodigoOuComDescricaoForaDoTipoEEtapaQueNaoETexto(t *testing.T) {
	signed := func(event string, data map[string]any) []byte {
		variant := decidedBody()
		variant["event"], variant["data"] = event, data
		raw, _ := json.Marshal(variant)
		return raw
	}
	waitingData := func(reasons []any, steps []any) []byte {
		return signed("proposal.waiting_data", map[string]any{"status": "WAITING_DATA", "reasons": reasons, "steps": steps})
	}
	revoked := func(reasons []any) []byte {
		return signed("proposal.kyc_revoked", map[string]any{"reasons": reasons})
	}
	reasons := []any{map[string]any{"code": "50", "description": nil}}
	for _, body := range [][]byte{waitingData(reasons, []any{"DOCUMENTS"}), revoked(reasons)} {
		if err := verify(body, signedHeader(body, callbackNow)); err != nil {
			t.Errorf("recusou %s: %v", body, err)
		}
	}
	var malformed [][]byte
	for _, reason := range []any{
		nil,
		"50",
		map[string]any{},
		map[string]any{"description": "Documento ilegível"},
		map[string]any{"code": 50, "description": "Documento ilegível"},
		map[string]any{"code": nil, "description": "Documento ilegível"},
		map[string]any{"code": "50"},
		map[string]any{"code": "50", "description": 5},
	} {
		malformed = append(malformed, waitingData([]any{reason}, []any{"DOCUMENTS"}), revoked([]any{reason}))
	}
	malformed = append(malformed, waitingData([]any{}, []any{1}), waitingData([]any{}, []any{nil}))
	for _, body := range malformed {
		var refusal *Error
		if err := verify(body, signedHeader(body, callbackNow)); !errors.As(err, &refusal) || refusal.Kind != KindInvalidRequest {
			t.Errorf("%s: esperava invalid_request, veio %v", body, err)
		}
	}
}

func TestAceitaEventoQueEstaVersaoNaoConheceComDataComoChegou(t *testing.T) {
	variant := decidedBody()
	variant["event"] = "proposal.renamed"
	variant["data"] = map[string]any{"status": "WHATEVER", "nested": map[string]any{"value": 1.0}}
	body, _ := json.Marshal(variant)
	callback, err := VerifyCallback(signedHeader(body, callbackNow), body, callbackSecret,
		VerifyOptions{Now: func() time.Time { return callbackNow }})
	if err != nil {
		t.Fatalf("recusou: %v", err)
	}
	if callback.GetActualInstance() != nil || callback.Unknown == nil {
		t.Fatalf("esperava só Unknown: %+v", callback)
	}
	unknown := callback.Unknown
	if unknown.ID != "cb_1" || unknown.Event != "proposal.renamed" || unknown.Attempt != 1 || unknown.Proposal["id"] != "prop_1" {
		t.Fatalf("envelope: %+v", unknown)
	}
	if nested, _ := unknown.Data["nested"].(map[string]any); unknown.Data["status"] != "WHATEVER" || nested["value"] != 1.0 {
		t.Fatalf("data: %+v", unknown.Data)
	}
	wrong := signedHeader(body, callbackNow)
	wrong.Set(CallbackSignatureHeader, SignCallback("outro", strconv.FormatInt(callbackNow.Unix(), 10), body))
	if err := verify(body, wrong); err == nil {
		t.Fatal("aceitou evento desconhecido com a assinatura errada")
	}
}

func TestEventoDesconhecidoSoPassaComOccurredAtEmDataEHoraRFC3339(t *testing.T) {
	renamed := func(occurredAt string) []byte {
		variant := decidedBody()
		variant["event"], variant["occurredAt"] = "proposal.renamed", occurredAt
		raw, _ := json.Marshal(variant)
		return raw
	}
	for _, occurredAt := range []string{"2026-10-09T11:59:58Z", "2026-10-09T08:59:58.123456-03:00"} {
		body := renamed(occurredAt)
		callback, err := VerifyCallback(signedHeader(body, callbackNow), body, callbackSecret,
			VerifyOptions{Now: func() time.Time { return callbackNow }})
		if err != nil || callback.Unknown == nil || callback.Unknown.OccurredAt != occurredAt {
			t.Errorf("%q: esperava Unknown com occurredAt como chegou, veio %+v, %v", occurredAt, callback, err)
		}
	}
	for _, occurredAt := range []string{
		"invalido", "", "2026-10-09", "2026-10-09 11:59:58", "1760000000", "2026-13-45T25:61:61Z",
	} {
		body := renamed(occurredAt)
		var refusal *Error
		if err := verify(body, signedHeader(body, callbackNow)); !errors.As(err, &refusal) || refusal.Kind != KindInvalidRequest {
			t.Errorf("%q: esperava invalid_request, veio %v", occurredAt, err)
		}
	}
}
