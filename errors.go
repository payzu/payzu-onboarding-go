package onboarding

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/payzu/payzu-onboarding-go/generated"
)

// ErrorKind diz de onde veio a recusa.
type ErrorKind string

const (
	// KindAPI é uma recusa da API (Problem Details): Status e Code preenchidos.
	KindAPI ErrorKind = "api"
	// KindAuth é a troca de token recusada ou o ID token que não pôde ser obtido.
	KindAuth ErrorKind = "auth"
	// KindNetwork é a chamada que não chegou à API.
	KindNetwork ErrorKind = "network"
	// KindInvalidRequest é uma opção obrigatória ausente, uma consulta sem exatamente um identificador ou um callback
	// sem assinatura válida.
	KindInvalidRequest ErrorKind = "invalid_request"
)

// Error é toda recusa do SDK. Decida por Code (estável, em snake_case), nunca pela mensagem; Problem é o corpo como
// a API mandou.
type Error struct {
	Kind      ErrorKind
	Status    int
	Code      string
	RequestID string
	Problem   map[string]any
	Message   string
	Cause     error
}

func (e *Error) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("%s (%s %d %s)", e.Message, e.Kind, e.Status, e.Code)
	}
	return fmt.Sprintf("%s (%s)", e.Message, e.Kind)
}

func (e *Error) Unwrap() error { return e.Cause }

func problemOf(body []byte) map[string]any {
	var problem map[string]any
	if json.Unmarshal(body, &problem) != nil {
		return nil
	}
	return problem
}

func stringOf(problem map[string]any, key string) string {
	value, _ := problem[key].(string)
	return value
}

func errorFromProblem(status int, body []byte, cause error) *Error {
	problem := problemOf(body)
	message := stringOf(problem, "detail")
	if message == "" {
		message = fmt.Sprintf("A API respondeu %d.", status)
	}
	return &Error{
		Kind:      KindAPI,
		Status:    status,
		Code:      stringOf(problem, "code"),
		RequestID: stringOf(problem, "requestId"),
		Problem:   problem,
		Message:   message,
		Cause:     cause,
	}
}

// errorOf traduz o que o cliente gerado devolveu: resposta com status de erro vira KindAPI; sem resposta, KindNetwork.
func errorOf(response *http.Response, err error) error {
	var own *Error
	if errors.As(err, &own) {
		return own
	}
	var generatedError *generated.GenericOpenAPIError
	if response != nil && response.StatusCode >= http.StatusBadRequest {
		body := []byte(nil)
		if errors.As(err, &generatedError) {
			body = generatedError.Body()
		}
		return errorFromProblem(response.StatusCode, body, err)
	}
	return &Error{Kind: KindNetwork, Message: "A chamada não chegou à API.", Cause: err}
}
