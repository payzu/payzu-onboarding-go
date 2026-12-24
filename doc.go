// Package onboarding é o SDK de backend da abertura de conta PayZu: cria e acompanha propostas, emite links, inicia
// autenticações faciais, põe os links no domínio do integrador e verifica callbacks. Os modelos e as rotas vêm do contrato (pacote generated);
// este pacote cuida da troca de token, dos erros e dos callbacks.
//
//	client, err := onboarding.New(onboarding.Options{
//		BaseURL:  "https://api.abrirconta.payzu.com.br",
//		Audience: "seu-tenant",
//		Auth:     onboarding.GoogleAuth{},
//	})
package onboarding
