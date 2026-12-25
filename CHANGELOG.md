# Changelog

## 0.4.0

### Mudanças incompatíveis

- Em `FaceAuthenticationPageItemsInner`, `CheckKind` passa de `string` para `NullableString`. `GetCheckKind()` continua devolvendo `string`, vazia quando a API manda nulo.

### Correções

- `check_kind` da lista de autenticações faciais aceita nulo no tipo.

## 0.3.1

### Correções

- Um campo novo na resposta da API não derruba mais a chamada. Antes, o cliente recusava qualquer campo que a versão dele não conhecia.

## 0.3.0

### Novo

- Autenticação facial avulsa, sem proposta. Os SDKs de servidor ganham `faceAuthentications` (`create`, `list` e `get`; `face_authentications` em Python e Ruby, `FaceAuthentications` em Go, `faceAuthentications()` em Java), sobre `POST` e `GET /v1/face/authentications` e `GET /v1/face/authentications/{id}`, com os escopos `face:write` e `face:read`. A `capture_url` abre no navegador, na página (`embed.origin`) ou no app (`embed.host = 'app'`).
- Callback `face_authentication.updated` nos tipos e nos verificadores de todas as linguagens. Ele traz `face_authentication` no lugar de `proposal`. A versão 0.2.0 recusa esse evento: atualize o SDK do servidor antes de usar a autenticação facial.
- Domínio próprio: `settings.domain`, `settings.updateDomain` e `settings.deleteDomain` (com o nome de cada linguagem) pedem, leem e removem o domínio em que os links saem. Os SDKs de página e de app abrem o link em qualquer domínio, sem opção nova.

### Mudanças incompatíveis

- `baseUrl` sai de `settings/embed` (leitura e gravação): o domínio dos links agora é pedido em `settings/domain`, que confere o DNS e emite o certificado. Mandar `baseUrl` responde `400`.

### Correções

- Com a depuração ligada, o cliente registra só operação, status HTTP e duração. Antes, cabeçalhos e corpos saíam inteiros no log, com o token de acesso e os dados do titular.
