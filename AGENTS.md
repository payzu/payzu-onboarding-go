# PayZu Onboarding for Go: guide for AI agents

Official Go SDK to open accounts and to check a person by the face, for code that runs on a server. The server creates a proposal and gets a link, and the person fills in the registration in that link.

## Install

```bash
go get github.com/payzu/payzu-onboarding-go@v0.3.1
```

Go 1.23 or later, with only the standard library.

## Credentials and environments

| | Sandbox | Production |
|---|---|---|
| Address of the API | `https://api.onboarding.sandbox.payzu.dev` | `https://api.abrirconta.payzu.com.br` |
| Audience | `sandbox` | ID of the organization, given by PayZu |
| Google service account | Any | The one PayZu authorized |

The SDK trades the identity of the service account for an access token and renews it. Create one client and reuse it.

In the sandbox no account is opened and nobody gets a message. Open the link, confirm the contact with the code `000000` and finish. The CPF `000.000.001-91` is refused, `390.533.447-05` stays in analysis and any other valid one is approved. The face authentication and the custom domain only exist in production.

`GoogleAuth` works inside Google Cloud. Outside it, use `IDToken` with `google.golang.org/api/idtoken`, or `StaticToken` with an access token of the API.

## First proposal

```go
package main

import (
	"context"
	"fmt"
	"log"

	onboarding "github.com/payzu/payzu-onboarding-go"
	"github.com/payzu/payzu-onboarding-go/generated"
)

func main() {
	api, err := onboarding.New(onboarding.Options{
		BaseURL:  "https://api.onboarding.sandbox.payzu.dev",
		Audience: "sandbox",
		Auth:     onboarding.GoogleAuth{},
	})
	if err != nil {
		log.Fatal(err)
	}

	proposal, err := api.Proposals.Create(context.Background(), generated.CreateProposalRequest{
		ClientCode: "account:42:1",
		Type:       "COMPANY", // or "PERSON"
		TaxId:      "12345678000195",
		Contact:    generated.PtrString("5511999990000"), // receives the confirmation code
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(proposal.Id)
	link := proposal.GetJourneyUrl() // send it to the person, never to a log
	_ = link
}
```

## Where the person fills it in

- **By link**: send the `journeyUrl` to the person.
- **Inside a page**: register the origin of the page with `Settings.UpdateEmbed`, create with `embed.origin` and give the `embedUrl` to [payzu-onboarding-web](https://github.com/payzu/payzu-onboarding-web).
- **Inside an app**: create with `embed.host` equal to `app` and give the `embedUrl` to the package of [React Native](https://github.com/payzu/payzu-onboarding-react-native), [iOS](https://github.com/payzu/payzu-onboarding-ios) or [Android](https://github.com/payzu/payzu-onboarding-android).

To check by the face someone who already is a client, use `FaceAuthentications.Create` with `external_id` and `tax_id`. It returns a `capture_url` for the browser. To open it in a page or an app, send `embed` as above.

## Rules for the code you write

1. **The credential stays on the server.** Never put the service account or the token in a page or an app.
2. **The links are secret.** `journeyUrl`, `embedUrl` and `capture_url` open the registration of a person. Send them only to that person, and keep them out of logs, analytics and the addresses of your own pages.
3. **Save the ID and the link when you create.** No read returns the link. `Proposals.IssueLink` makes another one and the previous stops working.
4. **One `clientCode` per attempt.** The same value with the same data returns the same proposal, without the link. With other data it is refused.
5. **`Settings.UpdateEmbed` replaces both lists.** Read `Settings.Embed` first and keep what is there.
6. **The screen does not decide.** The end of the registration in the page or the app is not an approval. Read the decision by the callback or by a read of the proposal.
7. **Check every callback** with `onboarding.VerifyCallback`, on the raw body, before any parse. Answer 2xx also to an event you do not know, and ignore one with an `id` already handled.
8. **The CPF and the CNPJ never go in a URL.** Search with `Proposals.Get(ctx, onboarding.ProposalLookup{TaxID: document})`, which sends it in the body.

## Following a proposal

| Status | Meaning |
|---|---|
| `CREATED`, `IN_PROGRESS` | The person has not finished filling it in. |
| `SUBMITTED`, `IN_ANALYSIS` | Sent. Wait for the callback `proposal.decided`. |
| `WAITING_DATA` | The person has to correct something, in the same proposal. |
| `APPROVED`, `REPROVED` | Decided. Callbacks may arrive out of order: read the proposal before telling the person. |
| `EXPIRED`, `CANCELED` | It ended. Create another one, with another `clientCode`. |

A face authentication ends in `approved`, `rejected`, `expired` or `canceled`, with the callback `face_authentication.updated`.

## Errors

A refused call returns `*onboarding.Error`, with `Kind`, `Status`, `Code` and `RequestID`. Get it with `errors.As` and decide by `Code`, not by the message.

| Code | What to do |
|---|---|
| `validation_failed` | Fix the fields listed. |
| `client_code_conflict` | Use another `clientCode`, or repeat with the same data. |
| `embed_origin_not_allowed`, `embed_return_url_not_allowed` | Register the address with `Settings.UpdateEmbed`. |
| `face_authentication_conflict` | The attempt ended, was sent with other data, or there is another one open for this session. Read it. To start again, use another `external_id`. |
| `proposal_expired` | Create another proposal. |
| `proposal_not_open` | It was decided or canceled. Read the status. |
| `version_conflict` | Read the proposal again. |
| `rate_limited`, `too_many_requests` | Wait for `Retry-After`. |
| `sandbox_not_simulated` | This operation only exists in production. |

Every code: https://docs.payzu.com.br/docs/onboarding/catalogo-de-erros.md

## Read more

- Onboarding in one file: https://docs.payzu.com.br/onboarding/llms-full.txt
- OpenAPI: https://docs.payzu.com.br/openapi/onboarding.yaml
- Any page of the documentation as Markdown: add `.md` to its address
- Support: https://suporte.payzu.com.br
- To act on proposals without writing code, use the MCP server: https://github.com/payzu/payzu-onboarding-mcp

## Working on this code

- `go vet ./...`, `go test ./...`.
- `generated` comes from `openapi.json`. Do not edit it.
- This repository receives one release at a time and does not take issues or pull requests.
