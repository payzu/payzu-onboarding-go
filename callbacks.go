package onboarding

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/payzu/payzu-onboarding-go/generated"
)

const (
	CallbackSignatureHeader = "X-Callback-Signature"
	CallbackTimestampHeader = "X-Callback-Timestamp"
	CallbackEventHeader     = "X-Callback-Event"
	CallbackIDHeader        = "X-Callback-Id"
	signaturePrefix         = "sha256="
	defaultTolerance        = 5 * time.Minute
)

// VerifyOptions ajusta a verificação: Tolerance (padrão 5 min) e Now (o relógio, para testes).
type VerifyOptions struct {
	Tolerance time.Duration
	Now       func() time.Time
}

// Callback é uma entrega verificada: um evento conhecido preenchido no envelope (CallbackProposalDecided...) ou, se
// esta versão ainda não conhece o evento, Unknown, com o envelope todo vazio.
type Callback struct {
	generated.CallbackEnvelope
	Unknown *UnknownCallback
}

// UnknownCallback é um evento que esta versão ainda não conhece (eventos novos podem chegar a qualquer momento):
// assinatura e envelope conferidos, Event como chegou e Data sem tipo. Ignore-o e responda 2xx.
type UnknownCallback struct {
	ID         string
	Event      string
	OccurredAt string
	Attempt    int
	Proposal   map[string]any
	Data       map[string]any
}

// SignCallback é o que a API manda em X-Callback-Signature: sha256= + HMAC-SHA256 de "<timestamp>.<corpo>".
func SignCallback(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)
	return signaturePrefix + hex.EncodeToString(mac.Sum(nil))
}

// VerifyCallback confere a assinatura sobre o corpo cru (antes de qualquer parse), recusa timestamp fora da janela e
// devolve a entrega com exatamente um evento preenchido (CallbackProposalDecided, CallbackProposalClosed... ou
// Unknown). Toda recusa é *Error com KindInvalidRequest.
func VerifyCallback(header http.Header, body []byte, secret string, options VerifyOptions) (*Callback, error) {
	if secret == "" {
		return nil, &Error{Kind: KindInvalidRequest, Message: "Informe o segredo do callback."}
	}
	timestamp := header.Get(CallbackTimestampHeader)
	signature := header.Get(CallbackSignatureHeader)
	if timestamp == "" || signature == "" {
		return nil, &Error{Kind: KindInvalidRequest, Message: "Callback sem assinatura ou sem timestamp."}
	}
	issued, err := strconv.ParseInt(timestamp, 10, 64)
	now := time.Now
	if options.Now != nil {
		now = options.Now
	}
	tolerance := defaultTolerance
	if options.Tolerance > 0 {
		tolerance = options.Tolerance
	}
	if err != nil || now().Sub(time.Unix(issued, 0)).Abs() > tolerance {
		return nil, &Error{Kind: KindInvalidRequest, Message: "Callback com timestamp fora da janela aceita."}
	}
	if !hmac.Equal([]byte(SignCallback(secret, timestamp, body)), []byte(signature)) {
		return nil, &Error{Kind: KindInvalidRequest, Message: "Assinatura do callback não confere."}
	}
	var envelope generated.CallbackEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, &Error{Kind: KindInvalidRequest, Message: malformedCallback, Cause: err}
	}
	if envelope.GetActualInstance() != nil {
		if !keepsItems(body) {
			return nil, &Error{Kind: KindInvalidRequest, Message: malformedCallback}
		}
		return &Callback{CallbackEnvelope: envelope}, nil
	}
	// The generated envelope fills nothing for an event it does not know: that one only has to keep the envelope.
	unknown, err := unknownOf(body)
	if err != nil {
		return nil, &Error{Kind: KindInvalidRequest, Message: malformedCallback, Cause: err}
	}
	return &Callback{Unknown: unknown}, nil
}

const malformedCallback = "Corpo do callback fora do formato."

// keepsItems checks the lists of a known event: every reason carries its code in text and its description, text or
// null; every step is text. The generated models decode a null code or step as "" and would let it through.
func keepsItems(body []byte) bool {
	var raw struct {
		Data struct {
			Reasons []map[string]any `json:"reasons"`
			Steps   []any            `json:"steps"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &raw) != nil {
		return false
	}
	for _, reason := range raw.Data.Reasons {
		_, textCode := reason["code"].(string)
		description, hasDescription := reason["description"]
		_, textDescription := description.(string)
		if !textCode || !hasDescription || (description != nil && !textDescription) {
			return false
		}
	}
	for _, step := range raw.Data.Steps {
		if _, text := step.(string); !text {
			return false
		}
	}
	return true
}

func unknownOf(body []byte) (*UnknownCallback, error) {
	var raw struct {
		ID         *string         `json:"id"`
		Event      *string         `json:"event"`
		OccurredAt *string         `json:"occurredAt"`
		Attempt    *int            `json:"attempt"`
		Proposal   map[string]any  `json:"proposal"`
		Data       *map[string]any `json:"data"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	_, hasProposalID := raw.Proposal["id"].(string)
	if raw.ID == nil || raw.Event == nil || raw.OccurredAt == nil || raw.Attempt == nil || !hasProposalID ||
		raw.Data == nil || *raw.Data == nil {
		return nil, errors.New("envelope incompleto")
	}
	// A known event decodes occurredAt into a time.Time, which only takes RFC 3339: the unknown one is held to it too.
	if err := new(time.Time).UnmarshalText([]byte(*raw.OccurredAt)); err != nil {
		return nil, err
	}
	return &UnknownCallback{
		ID: *raw.ID, Event: *raw.Event, OccurredAt: *raw.OccurredAt, Attempt: *raw.Attempt,
		Proposal: raw.Proposal, Data: *raw.Data,
	}, nil
}
