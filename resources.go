package onboarding

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/payzu/payzu-onboarding-go/generated"
)

// ProposalsService cria, acompanha, emite links e cancela propostas.
type ProposalsService struct{ client *Client }

// Create é idempotente por clientCode: o mesmo corpo devolve a existente (sem link); outro corpo é recusado. Com
// Embed, a jornada é embutida e o link vem em EmbedUrl; sem ele, em JourneyUrl.
func (s *ProposalsService) Create(ctx context.Context, request generated.CreateProposalRequest) (*generated.ProposalCreated, error) {
	return call(s.client, ctx, func(ctx context.Context) (*generated.ProposalCreated, *http.Response, error) {
		return s.client.API.ProposalsAPI.CreateProposal(ctx).CreateProposalRequest(request).Execute()
	})
}

// ListOptions filtra a listagem, que traz todas as propostas, mais novas primeiro; Status aceita um ou vários valores.
type ListOptions struct {
	Status []string
	Limit  int32
	Cursor string
}

func (s *ProposalsService) List(ctx context.Context, options ListOptions) (*generated.ProposalPage, error) {
	return call(s.client, ctx, func(ctx context.Context) (*generated.ProposalPage, *http.Response, error) {
		request := s.client.API.ProposalsAPI.ListProposals(ctx)
		if len(options.Status) > 0 {
			request = request.Status(options.Status)
		}
		if options.Limit > 0 {
			request = request.Limit(options.Limit)
		}
		if options.Cursor != "" {
			request = request.Cursor(options.Cursor)
		}
		return request.Execute()
	})
}

// ProposalLookup diz qual proposta Get consulta, por exatamente um campo: o ID, o seu ClientCode ou o CPF ou CNPJ do
// titular em TaxID (com ou sem pontuação; vale a proposta mais recente do documento).
type ProposalLookup struct {
	ID         string
	ClientCode string
	TaxID      string
}

func (lookup ProposalLookup) valid() bool {
	count := 0
	for _, value := range []string{lookup.ID, lookup.ClientCode, lookup.TaxID} {
		if value == "" {
			continue
		}
		if strings.TrimSpace(value) == "" {
			return false
		}
		count++
	}
	return count == 1
}

// Get consulta por ID ou ClientCode. Com TaxID, a API devolve a proposta mais recente
// do CPF ou CNPJ. O documento segue apenas no corpo do POST.
func (s *ProposalsService) Get(ctx context.Context, lookup ProposalLookup) (*generated.ProposalDetail, error) {
	if !lookup.valid() {
		return nil, &Error{Kind: KindInvalidRequest, Message: "Informe só um entre id, clientCode e taxId."}
	}
	return call(s.client, ctx, func(ctx context.Context) (*generated.ProposalDetail, *http.Response, error) {
		api := s.client.API.ProposalsAPI
		if lookup.TaxID != "" {
			body := generated.LookupProposalRequest{TaxId: &lookup.TaxID}
			return api.LookupProposal(ctx).LookupProposalRequest(body).Execute()
		}
		if lookup.ID != "" {
			return api.GetProposal(ctx).Id(lookup.ID).Execute()
		}
		return api.GetProposal(ctx).ClientCode(lookup.ClientCode).Execute()
	})
}

func (s *ProposalsService) Journey(ctx context.Context, proposalID string) (*generated.ProposalJourney, error) {
	return call(s.client, ctx, func(ctx context.Context) (*generated.ProposalJourney, *http.Response, error) {
		return s.client.API.ProposalsAPI.GetProposalJourney(ctx, proposalID).Execute()
	})
}

func (s *ProposalsService) Files(ctx context.Context, proposalID string) (*generated.ProposalFiles, error) {
	return call(s.client, ctx, func(ctx context.Context) (*generated.ProposalFiles, *http.Response, error) {
		return s.client.API.ProposalsAPI.ListProposalFiles(ctx, proposalID).Execute()
	})
}

// IssueLink emite um link novo, sem mensagem: o anterior deixa de abrir. Na jornada embutida, Embed muda o destino
// para outra página ou app cadastrado. Guarde a URL; nenhuma leitura a devolve.
func (s *ProposalsService) IssueLink(ctx context.Context, proposalID string, request generated.IssueLinkRequest) (*generated.ProposalLinkIssued, error) {
	return call(s.client, ctx, func(ctx context.Context) (*generated.ProposalLinkIssued, *http.Response, error) {
		return s.client.API.ProposalsAPI.IssueProposalLink(ctx, proposalID).IssueLinkRequest(request).Execute()
	})
}

func (s *ProposalsService) Cancel(ctx context.Context, proposalID string, request generated.ProposalActionRequest) (*generated.ProposalSummary, error) {
	return call(s.client, ctx, func(ctx context.Context) (*generated.ProposalSummary, *http.Response, error) {
		return s.client.API.ProposalsAPI.CancelProposal(ctx, proposalID).ProposalActionRequest(request).Execute()
	})
}

// FaceAuthenticationsService cuida da autenticação facial avulsa: um CPF conferido pela face, sem proposta.
type FaceAuthenticationsService struct{ client *Client }

// Create é idempotente por ExternalId: com a tentativa aberta, o mesmo corpo a devolve com CaptureUrl nova (a anterior
// deixa de abrir); outro corpo, ou tentativa encerrada, é recusado. Abra a CaptureUrl na sua página ou no seu app.
func (s *FaceAuthenticationsService) Create(ctx context.Context, request generated.CreateFaceAuthenticationRequest) (*generated.FaceAuthenticationCreated, error) {
	return call(s.client, ctx, func(ctx context.Context) (*generated.FaceAuthenticationCreated, *http.Response, error) {
		return s.client.API.FaceAuthenticationsAPI.CreateFaceAuthentication(ctx).CreateFaceAuthenticationRequest(request).Execute()
	})
}

// FaceAuthenticationListOptions filtra a listagem, que traz todas as tentativas, mais novas primeiro.
type FaceAuthenticationListOptions struct {
	Status       string
	TaxID        string
	CompanyTaxID string
	CreatedFrom  time.Time
	CreatedTo    time.Time
	Limit        int32
	Cursor       string
}

func (s *FaceAuthenticationsService) List(ctx context.Context, options FaceAuthenticationListOptions) (*generated.FaceAuthenticationPage, error) {
	return call(s.client, ctx, func(ctx context.Context) (*generated.FaceAuthenticationPage, *http.Response, error) {
		request := s.client.API.FaceAuthenticationsAPI.ListFaceAuthentications(ctx)
		if options.Status != "" {
			request = request.Status(options.Status)
		}
		if options.TaxID != "" {
			request = request.TaxId(options.TaxID)
		}
		if options.CompanyTaxID != "" {
			request = request.CompanyTaxId(options.CompanyTaxID)
		}
		if !options.CreatedFrom.IsZero() {
			request = request.CreatedFrom(options.CreatedFrom)
		}
		if !options.CreatedTo.IsZero() {
			request = request.CreatedTo(options.CreatedTo)
		}
		if options.Limit > 0 {
			request = request.Limit(options.Limit)
		}
		if options.Cursor != "" {
			request = request.Cursor(options.Cursor)
		}
		return request.Execute()
	})
}

func (s *FaceAuthenticationsService) Get(ctx context.Context, authenticationID string) (*generated.FaceAuthentication, error) {
	return call(s.client, ctx, func(ctx context.Context) (*generated.FaceAuthentication, *http.Response, error) {
		return s.client.API.FaceAuthenticationsAPI.GetFaceAuthentication(ctx, authenticationID).Execute()
	})
}

// SettingsService lê e grava a configuração do tenant: as páginas e os apps em que a jornada pode ser embutida
// (UpdateEmbed troca a seção inteira) e o domínio próprio em que os links abrem.
type SettingsService struct{ client *Client }

func (s *SettingsService) Embed(ctx context.Context) (*generated.EmbedSettings, error) {
	return call(s.client, ctx, func(ctx context.Context) (*generated.EmbedSettings, *http.Response, error) {
		return s.client.API.TenantSettingsAPI.GetEmbedSettings(ctx).Execute()
	})
}

func (s *SettingsService) UpdateEmbed(ctx context.Context, request generated.UpdateEmbedSettingsRequest) (*generated.EmbedSettings, error) {
	return call(s.client, ctx, func(ctx context.Context) (*generated.EmbedSettings, *http.Response, error) {
		return s.client.API.TenantSettingsAPI.UpdateEmbedSettings(ctx).UpdateEmbedSettingsRequest(request).Execute()
	})
}

// Domain devolve o domínio em uso (Active) e o que está em ativação (Pending), com o registro de DNS a criar.
func (s *SettingsService) Domain(ctx context.Context) (*generated.DomainSettings, error) {
	return call(s.client, ctx, func(ctx context.Context) (*generated.DomainSettings, *http.Response, error) {
		return s.client.API.TenantSettingsAPI.GetDomainSettings(ctx).Execute()
	})
}

// UpdateDomain pede um domínio. Com o CNAME criado, os links passam a sair nele sozinhos; repetir o pedido confere o
// registro na hora.
func (s *SettingsService) UpdateDomain(ctx context.Context, request generated.UpdateTenantDomainRequest) (*generated.DomainSettings, error) {
	return call(s.client, ctx, func(ctx context.Context) (*generated.DomainSettings, *http.Response, error) {
		return s.client.API.TenantSettingsAPI.UpdateDomainSettings(ctx).UpdateTenantDomainRequest(request).Execute()
	})
}

// DeleteDomain devolve os próximos links ao endereço padrão. Mantenha o CNAME enquanto houver link enviado no domínio.
func (s *SettingsService) DeleteDomain(ctx context.Context) error {
	_, err := call(s.client, ctx, func(ctx context.Context) (struct{}, *http.Response, error) {
		response, err := s.client.API.TenantSettingsAPI.DeleteDomainSettings(ctx).Execute()
		return struct{}{}, response, err
	})
	return err
}
