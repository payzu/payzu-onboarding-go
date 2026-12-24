package onboarding

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/payzu/payzu-onboarding-go/generated"
)

// Os tipos das respostas do contrato; esquema de resposta novo sem tipo aqui faz o teste falhar.
var responseTypes = map[string]func() any{
	"FaceAuthentication":        func() any { return new(generated.FaceAuthentication) },
	"FaceAuthenticationCreated": func() any { return new(generated.FaceAuthenticationCreated) },
	"FaceAuthenticationPage":    func() any { return new(generated.FaceAuthenticationPage) },
	"DomainSettings":            func() any { return new(generated.DomainSettings) },
	"EmbedSettings":             func() any { return new(generated.EmbedSettings) },
	"Jwks":                      func() any { return new(generated.Jwks) },
	"OauthToken":                func() any { return new(generated.OauthToken) },
	"ProposalCreated":           func() any { return new(generated.ProposalCreated) },
	"ProposalDetail":            func() any { return new(generated.ProposalDetail) },
	"ProposalFiles":             func() any { return new(generated.ProposalFiles) },
	"ProposalJourney":           func() any { return new(generated.ProposalJourney) },
	"ProposalLinkIssued":        func() any { return new(generated.ProposalLinkIssued) },
	"ProposalPage":              func() any { return new(generated.ProposalPage) },
	"ProposalSummary":           func() any { return new(generated.ProposalSummary) },
}

const contractPath = "openapi.json"

type contractDocument struct {
	Paths map[string]map[string]struct {
		OperationID string `json:"operationId"`
		Responses   map[string]struct {
			Content map[string]struct {
				Schema struct {
					Ref string `json:"$ref"`
				} `json:"schema"`
				Example json.RawMessage `json:"example"`
			} `json:"content"`
		} `json:"responses"`
	} `json:"paths"`
}

func TestExemploDeRespostaDoContratoViraOTipoDoSDK(t *testing.T) {
	raw, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatal(err)
	}
	var contract contractDocument
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, operations := range contract.Paths {
		for _, operation := range operations {
			for status, response := range operation.Responses {
				content, ok := response.Content["application/json"]
				if !ok || !strings.HasPrefix(status, "2") || content.Schema.Ref == "" || len(content.Example) == 0 {
					continue
				}
				schema := content.Schema.Ref[strings.LastIndex(content.Schema.Ref, "/")+1:]
				build, known := responseTypes[schema]
				if !known {
					t.Errorf("%s %s: esquema %s sem tipo no teste", operation.OperationID, status, schema)
					continue
				}
				if err := json.Unmarshal(content.Example, build()); err != nil {
					t.Errorf("%s %s: %v", operation.OperationID, status, err)
				}
				newer := append([]byte(`{"addedLater":true,`), bytes.TrimSpace(content.Example)[1:]...)
				if err := json.Unmarshal(newer, build()); err != nil {
					t.Errorf("%s %s com um campo que esta versão não conhece: %v", operation.OperationID, status, err)
				}
				checked++
			}
		}
	}
	if checked == 0 {
		t.Fatal("o contrato não tem exemplos de resposta")
	}
}
