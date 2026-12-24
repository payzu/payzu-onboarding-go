# payzu-onboarding (Go)

Use o SDK no servidor para criar propostas, iniciar autenticações faciais, acompanhar a análise e verificar callbacks. Guarde as credenciais no servidor. Entregue o link da jornada apenas ao cliente autenticado.

IA: leia o [AGENTS.md](AGENTS.md).

## Instalação

Use Go 1.23 ou superior. Na pasta do seu módulo, execute o comando abaixo. O SDK usa apenas a biblioteca padrão.

```sh
go get github.com/payzu/payzu-onboarding-go@v0.3.1
```

## Consultar uma proposta

No servidor, defina `PAYZU_ONBOARDING_AUDIENCE` com o identificador da organização, `PAYZU_ONBOARDING_TOKEN` com o `access_token` da API e `PAYZU_PROPOSAL_ID` com o ID que você guardou na criação.

```go
package exemplo

import (
	"context"
	"os"

	onboarding "github.com/payzu/payzu-onboarding-go"
)

func consultarStatus(ctx context.Context) (string, error) {
	api, err := onboarding.New(onboarding.Options{
		BaseURL:  "https://api.abrirconta.payzu.com.br",
		Audience: os.Getenv("PAYZU_ONBOARDING_AUDIENCE"),
		Auth:     onboarding.StaticToken{Source: onboarding.Token(os.Getenv("PAYZU_ONBOARDING_TOKEN"))},
	})
	if err != nil {
		return "", err
	}
	proposta, err := api.Proposals.Get(ctx, onboarding.ProposalLookup{ID: os.Getenv("PAYZU_PROPOSAL_ID")})
	if err != nil {
		return "", err
	}
	return proposta.Status, nil
}
```

Use o status da proposta para atualizar seu sistema. O retorno do site ou app, por si só, não confirma a aprovação.

| Segundo argumento de `api.Proposals.Get`             | Resultado                                                   |
| ---------------------------------------------------- | ----------------------------------------------------------- |
| `onboarding.ProposalLookup{ID: proposta.Id}`         | Proposta com o ID que a PayZu devolveu na criação.          |
| `onboarding.ProposalLookup{ClientCode: "erp:4471"}`  | Proposta com o código que você enviou na criação.           |
| `onboarding.ProposalLookup{TaxID: "11222333000181"}` | Proposta mais recente do CPF ou CNPJ, com ou sem pontuação. |

Informe exatamente um identificador por consulta. Se omitir o identificador ou combinar campos, o SDK retorna `KindInvalidRequest` antes de chamar a API. Se a proposta não existir, a API responde `404` com `proposal_not_found`.

Com `id` ou `clientCode`, o SDK usa `GET /v1/proposals/lookup`. Escolha um código sem dados pessoais, pois ele aparece na URL. Para consultar por documento, o SDK envia `taxId` apenas no corpo de `POST /v1/proposals/lookup`. Evite registrar corpos de requisição e resposta.

## Criar e acompanhar

Escolha um `clientCode` único por proposta. Se uma tentativa falhar sem resposta, repita o mesmo corpo com o mesmo código. Se a proposta já existir, a API a devolve sem gerar outro link. A API recusa o mesmo código com dados diferentes.

Os tipos de entrada e saída ficam no pacote `generated`. Passe o cliente já configurado para a função.

```go
package exemplo

import (
	"context"

	onboarding "github.com/payzu/payzu-onboarding-go"
	"github.com/payzu/payzu-onboarding-go/generated"
)

func criar(ctx context.Context, api *onboarding.Client) (*generated.ProposalCreated, error) {
	return api.Proposals.Create(ctx, generated.CreateProposalRequest{
		ClientCode: "erp:4471",
		Type:       "COMPANY",
		TaxId:      "11222333000181",
		Contact:    generated.PtrString("5511999990000"),
	})
}
```

Confira o erro antes de ler `GetJourneyUrl()` na resposta.

Guarde o ID e proteja o link. A consulta não devolve a URL. Se perder o link, use `api.Proposals.IssueLink(ctx, criada.Id, generated.IssueLinkRequest{})`. O anterior deixa de funcionar.

Para listar propostas em análise ou com pendências, use `api.Proposals.List(ctx, onboarding.ListOptions{Status: []string{"IN_ANALYSIS", "WAITING_DATA"}, Limit: 20})`. A API ordena da mais recente para a mais antiga. Se houver outra página, use `GetNextCursor()` como cursor da próxima consulta.

| Recurso               | Métodos                                                            |
| --------------------- | ------------------------------------------------------------------ |
| `Proposals`           | `Create`, `List`, `Get`, `Journey`, `Files`, `IssueLink`, `Cancel` |
| `FaceAuthentications` | `Create`, `List`, `Get`                                            |
| `Settings`            | `Embed`, `UpdateEmbed`, `Domain`, `UpdateDomain`, `DeleteDomain`   |

## Jornada embutida

Cadastre as origens do site e os endereços de retorno do app com uma conta autorizada para `settings:read` e `settings:write`. A atualização substitui as duas listas. Leia os destinos atuais e acrescente os novos sem duplicar entradas.

No mesmo pacote do exemplo anterior, use os mesmos imports. Cadastre os destinos uma vez e chame `criarEmbutida` quando o cliente iniciar o cadastro.

```go
func incluirDestino(atuais []string, novo string) []string {
	vistos := make(map[string]bool)
	destinos := make([]string, 0, len(atuais)+1)
	for _, destino := range append(atuais, novo) {
		if !vistos[destino] {
			vistos[destino] = true
			destinos = append(destinos, destino)
		}
	}
	return destinos
}

func cadastrarDestinos(ctx context.Context, api *onboarding.Client) error {
	atual, err := api.Settings.Embed(ctx)
	if err != nil {
		return err
	}
	_, err = api.Settings.UpdateEmbed(ctx, generated.UpdateEmbedSettingsRequest{
		AllowedOrigins: incluirDestino(atual.AllowedOrigins, "https://app.suaempresa.com.br"),
		ReturnUrls:     incluirDestino(atual.ReturnUrls, "suaempresa://abertura"),
	})
	return err
}

func criarEmbutida(ctx context.Context, api *onboarding.Client) (*generated.ProposalCreated, error) {
	return api.Proposals.Create(ctx, generated.CreateProposalRequest{
		ClientCode: "erp:4472",
		Type:       "PERSON",
		TaxId:      "52998224725",
		Contact:    generated.PtrString("5511999990000"),
		Embed:      &generated.ProposalEmbed{Origin: generated.PtrString("https://app.suaempresa.com.br")},
	})
}
```

Confira o erro antes de ler `GetEmbedUrl()` na resposta.

- No site, use uma origem cadastrada em `embed.origin` e abra a `embedUrl` com `@payzu/onboarding-web`.
- No app, substitua a origem por `"host": "app"` dentro de `embed` e use `@payzu/onboarding-react-native`. Na WebView, `returnUrl` é opcional. No navegador externo, use uma URL HTTPS cadastrada como Universal Link ou App Link.

Com `embed`, a resposta traz `delivery = EMBEDDED` e `embedUrl`. A PayZu não envia o link ao titular. Sem `embed`, a resposta traz `delivery = LINK` e `journeyUrl`. A modalidade fica fixa na criação. Ao emitir outro link embutido, você pode indicar outro destino autorizado.

## Autenticação facial

Confira pela face a identidade de quem já é seu cliente, sem criar proposta. A credencial precisa do escopo `face:write` para iniciar e de `face:read` para consultar.

```go
func iniciarFacial(ctx context.Context, api *onboarding.Client) (*generated.FaceAuthenticationCreated, error) {
	return api.FaceAuthentications.Create(ctx, generated.CreateFaceAuthenticationRequest{
		ExternalId: "login:8842",
		TaxId:      "52998224725",
		Embed:      &generated.FaceAuthenticationEmbed{Origin: generated.PtrString("https://app.suaempresa.com.br")},
	})
}
```

Confira o erro antes de ler `CaptureUrl` na resposta.

Entregue a `capture_url` pela sessão autenticada do cliente e mantenha o link fora de logs. Ele vale até `expires_at`. Na página, abra com `mountFaceVerification`, de `@payzu/onboarding-web`. No app, com `FaceVerificationView`, dos SDKs de React Native, iOS e Android.

| Onde a captura abre               | O que enviar                                                                                                 |
| --------------------------------- | ------------------------------------------------------------------------------------------------------------ |
| Por link, no navegador do cliente | Nada em `embed`.                                                                                             |
| Dentro do seu app                 | `embed.host` igual a `app` e, para mostrar **Voltar ao app**, `embed.return_url` cadastrada em `returnUrls`. |
| Dentro da sua página              | `embed.origin` com uma origem cadastrada em `allowedOrigins`.                                                |

- Escolha um `external_id` por tentativa. Enquanto ela está aberta, repetir o mesmo corpo devolve uma `capture_url` nova, e a anterior deixa de abrir. Mudar os dados ou repetir uma tentativa encerrada gera `409 face_authentication_conflict`.
- Com `company_tax_id`, a tentativa só é aprovada se a pessoa for sócia ou administradora da empresa.
- O resultado chega no callback `face_authentication.updated`, que traz `face_authentication` no lugar de `proposal`. Você também pode consultar com `api.FaceAuthentications.Get(ctx, face.Id)`. O `status` termina em `approved`, `rejected`, `expired` ou `canceled`. A tela fechada, por si só, não confirma a aprovação.

## Domínio próprio

Os links da abertura de conta e da autenticação facial podem sair no endereço da sua empresa. Peça um subdomínio seu com uma conta autorizada para `settings:write` e crie no DNS o CNAME que a resposta traz, sem proxy nem CDN na frente.

```go
func pedirDominio(ctx context.Context, api *onboarding.Client) (*generated.DomainSettings, error) {
	return api.Settings.UpdateDomain(ctx, generated.UpdateTenantDomainRequest{Host: "conta.suaempresa.com.br"})
}
```

O registro a criar está em `Pending.Get().Record`, com `Type`, `Name` e `Value`.

O serviço confere o registro, emite o certificado e passa a gerar os links nesse domínio. Você não muda nada na criação, na página nem no app. Até lá, os links saem no endereço em uso. `api.Settings.Domain(ctx)` mostra o domínio ativo, o que está em ativação e, em `pending.problem`, o que falta. Mantenha o CNAME enquanto houver link enviado. Para voltar ao endereço padrão, use `api.Settings.DeleteDomain(ctx)`.

## Autenticação

| Opção                                  | Quando usar                                                                |
| -------------------------------------- | -------------------------------------------------------------------------- |
| `onboarding.StaticToken{Source: ...}`  | Você já tem um token da API.                                               |
| `onboarding.IDToken{Source: ...}`      | Você obtém o ID token do Google por conta própria.                         |
| `onboarding.GoogleAuth{Audience: ...}` | O processo usa a conta de serviço no Google Cloud (Cloud Run, GKE ou GCE). |

Use `onboarding.Token(valor)` para uma fonte fixa ou forneça uma função `onboarding.TokenSource`.

O SDK troca o ID token do Google por um token da API e o renova antes do vencimento. Reutilize o cliente para compartilhar essa troca entre chamadas simultâneas. Se fornecer um token da API diretamente, cuide da renovação.

A audiência do ID token do Google é a que a PayZu informou para o ambiente. Já a audiência do cliente identifica a organização. Em produção, use `https://api.abrirconta.payzu.com.br` com credenciais e callbacks de produção.

## Erros

Use `errors.As` para obter um `*onboarding.Error` e trate o erro pelo campo `Code`. Confira `Kind` (`KindAPI`, `KindAuth`, `KindNetwork` ou `KindInvalidRequest`), `Status` e `RequestID`. Evite registrar `Problem`, que contém o corpo da resposta.

Se receber `proposal_expired`, crie outra proposta. Para `503 compliance_unavailable` na criação, tente novamente mais tarde com o mesmo corpo e `clientCode`.

## Callbacks

Confira a assinatura sobre os bytes recebidos antes de interpretar o JSON. O SDK recusa assinaturas inválidas, timestamps fora da janela de cinco minutos e eventos conhecidos com corpo inválido.

No seu handler HTTP, chame `verificar(w, req)`. O exemplo limita a leitura a 1 MiB. Ajuste `limiteCallback` para um valor acima do maior evento esperado.

```go
package exemplo

import (
	"io"
	"net/http"
	"os"

	onboarding "github.com/payzu/payzu-onboarding-go"
)

const limiteCallback = 1 << 20

func verificar(w http.ResponseWriter, req *http.Request) (*onboarding.Callback, error) {
	req.Body = http.MaxBytesReader(w, req.Body, limiteCallback)
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	return onboarding.VerifyCallback(req.Header, body, os.Getenv("PAYZU_CALLBACK_SECRET"), onboarding.VerifyOptions{})
}
```

Confira o erro antes de usar o evento. Apenas uma variante vem preenchida, como `CallbackProposalDecided` ou `Unknown` para eventos novos. Ajuste a janela de tempo com `VerifyOptions.Tolerance`.

Ignore eventos desconhecidos com assinatura válida e responda com HTTP 2xx. Descarte repetições pelo `id` do evento. Em `account_opening.delivered`, guarde os dados da conta na primeira entrega e confira também `data.account.providerAccountId`. Uma segunda via tem outro `id` e os mesmos dados. Consulte os [eventos e seus campos](https://docs.payzu.com.br/docs/onboarding/callbacks-eventos).

## Desenvolvimento

```sh
test -z "$(gofmt -l .)" && go vet ./... && go test -race ./...
```

`generated/` sai do contrato e nunca é editado à mão.
