# Mateus Hemkemeier Vaults

Gerenciador de credenciais para skills. A API Go e o painel web são compilados no mesmo binário. O PostgreSQL armazena cofres, credenciais, colaboradores, tokens e permissões.

**Vai usar a CLI?** Abra o [guia rápido do usuário](GUIA-USUARIO.md).


## Usar o Vault em uma skill

1. O administrador cria a credencial no [painel](https://hemkemeier-vaults.vercel.app), publica e libera acesso pelo setor ou diretamente para a pessoa.
2. O consumidor baixa e instala a CLI uma vez seguindo [Instalar a CLI no Windows](#instalar-a-cli-no-windows). Depois, roda `shield configure` para validar e salvar o token individual no perfil. Em runners, injete `SHIELD_USER_TOKEN` pelo mecanismo de segredos do ambiente.
3. Confirme a conta e as credenciais disponíveis de qualquer pasta.

```powershell
shield whoami
shield list
```

Para uma skill que precisa de `VERCEL_PASSWORD`, rode o exemplo abaixo substituindo o caminho do script pelo comando que a sua skill executa.

```powershell
shield exec --field senha VERCEL_PASSWORD financeiro vercel -- node .\scripts\sincronizar.mjs
```

A CLI busca `financeiro/vercel`, pega o campo `senha` e inicia o programa com `VERCEL_PASSWORD` no ambiente. Se a variável já existir, o processo iniciado recebe o valor atual do Vault. Se a busca falhar, o programa não começa. A skill distribuída contém o nome da variável e esse comando. Quem executa a skill fornece o token e o Vault fornece o segredo em tempo de execução.

### Skill para quem cria skills

A skill [`vault-consumer`](.agents/skills/vault-consumer/SKILL.md) orienta o Codex a escrever esse tipo de integração. Neste repositório ela já fica em `.agents/skills/`. Para usar em outro projeto, copie a pasta inteira `.agents/skills/vault-consumer` para o mesmo caminho na raiz do projeto de destino e abra uma sessão do Codex nele. [Documentação de skills do Codex](https://developers.openai.com/blog/skills-agents-sdk).

Exemplo de pedido no Codex:

> Use `$vault-consumer` para criar uma skill que executa `node scripts/sincronizar.mjs`. O programa lê `VERCEL_PASSWORD`, que vem do campo `senha` da credencial `vercel` no cofre `financeiro`. Inclua o comando de execução e explique o que ele faz.

Para compilar a CLI em macOS ou Linux, rode `go build -trimpath -o bin/shield ./apps/cli` na raiz e use `./bin/shield` no lugar de `shield`.

## Executar localmente

Requisitos: Go 1.26.5 ou superior, OpenSSL e Docker Compose. Também é possível usar um PostgreSQL existente apontando a variável `DATABASE_URL` para ele.

Gere a configuração uma vez na raiz do projeto. Guarde a chave e o token administrativo em local seguro.

```bash
(
  umask 077
  set -C
  db_password=$(openssl rand -hex 24)
  {
    printf 'POSTGRES_PASSWORD=%s\n' "$db_password"
    printf 'DATABASE_URL=postgres://shield:%s@127.0.0.1:55432/shield?sslmode=disable\n' "$db_password"
    printf 'VAULT_KEY=%s\n' "$(openssl rand -base64 32 | tr '+/' '-_' | tr -d '=\n')"
    printf 'ADMIN_TOKEN=%s\n' "$(openssl rand -hex 32)"
  } > .env
)
docker compose up -d --wait
set -a
. ./.env
set +a
go run ./apps/api
```

Abra http://127.0.0.1:8080 e entre com o valor de `ADMIN_TOKEN`. O servidor cria as tabelas na inicialização. Para compilar, execute `go build -o bin/shield-vault ./apps/api`.

## Compartilhar uma credencial com uma skill

1. Crie um cofre e cadastre uma credencial. Senhas, chaves de API e outros valores usam a mesma estrutura. O tipo funciona como etiqueta no painel.
2. Publique a credencial. Cada credencial nova começa como rascunho.
3. Cadastre o colaborador e conceda acesso às credenciais específicas na tela **Permissões**.
4. Emita o token com prazo de validade, copie-o na hora e entregue-o pelo canal seguro da empresa.
5. Configure a skill com o endereço do serviço, os identificadores de cofre e credencial e o token do colaborador. Injete o token em tempo de execução pelo ambiente da skill. Mantenha o código compartilhado livre de tokens.

```bash
curl --fail --silent --show-error \
  -H "Authorization: Bearer ${SHIELD_USER_TOKEN}" \
  "${SHIELD_URL}/v1/vaults/financeiro/secrets/api-pagamentos"
```

O GET retorna `{"value":"<segredo>"}`. Um token ausente, vencido ou revogado recebe `401`. Uma credencial inexistente, despublicada ou fora das permissões recebe `404`. `GET /v1/secrets` lista somente os metadados publicados e liberados para o colaborador.

Cada colaborador tem um token vigente por vez. A emissão de outro substitui o anterior e preserva as permissões do usuário. Revogar um token, revogar uma permissão ou despublicar uma credencial afeta as próximas consultas ao banco. Editar o valor mantém o estado de publicação e os acessos atuais. A exclusão de uma credencial elimina suas permissões.

## API administrativa

Todas as rotas abaixo começam com `/v1/admin` e exigem o token administrativo. Identificadores, tipos e nomes de campos têm de 1 a 64 caracteres. O primeiro é uma letra minúscula de a a z ou um dígito. Os demais também podem ser hífen ou sublinhado. Use, por exemplo, `api-pagamentos` ou `client_id`. Cofres e colaboradores têm identificadores únicos em suas listas. Uma credencial tem identificador único dentro do cofre, e cada campo tem nome único dentro da credencial.

| Método | Caminho | Corpo JSON |
| --- | --- | --- |
| GET | `/state` | |
| PUT | `/vaults/{vault}` | `{"description":"Integrações"}` |
| DELETE | `/vaults/{vault}` | |
| PUT | `/secrets/{vault}/{name}` | `{"kind":"api-key","value":"..."}` |
| PATCH | `/secrets/{vault}/{name}` | `{"published":true}` |
| DELETE | `/secrets/{vault}/{name}` | |
| PUT | `/members/{member}` | `{"label":"Ana"}` |
| DELETE | `/members/{member}` | |
| POST | `/members/{member}/token` | `{"hours":168}` |
| DELETE | `/members/{member}/token` | |
| PUT, DELETE | `/grants/{member}/{vault}/{name}` | |

## Operação

O GET de segredo usa uma consulta parametrizada com chaves indexadas e descriptografa somente o valor autorizado. O pool aceita até 12 conexões ao PostgreSQL. O processo Go serve os arquivos estáticos diretamente e usa AES-256-GCM para os valores armazenados. O banco guarda somente o hash SHA-256 dos tokens aleatórios de colaboradores. O token administrativo gerencia metadados e permissões e é recusado pelo endpoint de leitura.

Para acesso pela empresa, sirva a aplicação atrás de um proxy HTTPS que preserve o cabeçalho Authorization e omita tokens e valores dos logs. Configure a conexão com um PostgreSQL remoto para verificar o TLS. Guarde `VAULT_KEY` separadamente do banco. Restaurar os dados criptografados requer a chave original. O painel troca o token por uma sessão de navegador com cookie HttpOnly, Secure e SameSite, válida por até 12 horas. Recarregar a página mantém a sessão. Sair revoga a sessão no servidor. A API das skills continua usando o token individual.

A interface de gerenciamento pode atribuir permissões a colaboradores. Proteja o token administrativo como uma credencial privilegiada. Esta versão usa uma chave de dados configurada externamente e um token administrativo único. Auditoria persistente, SSO e rotação da chave de dados ainda não estão implementados.

Referência de segurança para privilégios mínimos e armazenamento de segredos. [OWASP Secrets Management Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Secrets_Management_Cheat_Sheet.html)

## Instalar a CLI no Windows

Baixe uma vez em [GitHub Releases](https://github.com/mateuslh/shield-vault/releases/latest). Escolha `shield-windows-amd64.exe` para Windows x64 ou `shield-windows-arm64.exe` para ARM64. Abra o PowerShell na pasta em que baixou o arquivo e rode um destes comandos:

```powershell
.\shield-windows-amd64.exe install
# Em Windows ARM64, use .\shield-windows-arm64.exe install
```

A CLI é copiada para `%LOCALAPPDATA%\Programs\HemkemeierVaults\bin\shield.exe`. A instalação adiciona a pasta ao PATH do usuário e configura a URL de produção quando o perfil ainda não tem uma URL. Você pode apagar o arquivo baixado após a instalação. Para atualizar, use `install` no executável de uma versão nova. As variáveis persistidas do usuário são carregadas por novas sessões do Windows. [Microsoft Learn](https://learn.microsoft.com/en-us/dotnet/api/system.environment.setenvironmentvariable).

Abra um PowerShell novo pelo menu Iniciar e execute:

```powershell
shield configure
shield whoami
```

`configure` pede seu token com entrada oculta, valida a conta e grava `SHIELD_USER_TOKEN` no perfil. Rode de novo quando precisar trocar o token. A CLI usa primeiro as variáveis do processo atual, quando definidas, ou os valores do perfil do Windows.

Para compilar a partir do código-fonte em PowerShell:

```powershell
$env:GOOS = 'windows'
$env:GOARCH = 'amd64' # Use 'arm64' em Windows ARM64.
$env:CGO_ENABLED = '0'
go build -trimpath -o bin/shield.exe ./apps/cli
```

Injete `SHIELD_USER_TOKEN` pelo ambiente do processo. Use o endereço HTTPS da empresa em `SHIELD_URL`. HTTP funciona apenas em loopback para desenvolvimento.

```powershell
$env:SHIELD_URL = 'https://vault.empresa.example'
shield whoami
shield list
shield get financeiro api-pagamentos
shield get --raw financeiro api-pagamentos
```

`get` retorna JSON por padrão. `--raw` envia somente o valor a stdout, preservando quebras de linha do próprio segredo. Use JSON para transportar valores multilinha por pipelines PowerShell que tratam saída nativa como texto linha a linha. Falhas retornam código de saída 1 e uma mensagem em stderr. A CLI lê o token do ambiente e recusa redirecionamentos.

As telas de criação enviam `If-None-Match: *` nos cadastros de cofres, credenciais e colaboradores. A API retorna `412` se o identificador já existir.

### Injetar ou atualizar variáveis de ambiente

Para uma skill, prefira buscar o segredo ao iniciar o processo:

```powershell
shield exec PAYMENT_API_KEY financeiro api-pagamentos -- .\minha-skill.exe
```

O valor do Vault substitui qualquer valor anterior de `PAYMENT_API_KEY` no ambiente do programa e é herdado pelos subprocessos. A CLI inicia o executável diretamente, encaminha a entrada e a saída e preserva o código de saída do programa. Se a consulta falhar, o programa não é iniciado.

Para configurar o perfil do usuário Windows e disponibilizar o valor em novas sessões:

```powershell
shield env set PAYMENT_API_KEY financeiro api-pagamentos
```

O comando cria ou sobrescreve a variável após uma consulta bem-sucedida. Reabra o terminal para carregar a atualização. O valor persistido fica legível no perfil do usuário. Revogar acesso no Vault impede novas consultas e não apaga cópias já gravadas. Para remover a variável persistida, use `[Environment]::SetEnvironmentVariable('PAYMENT_API_KEY', $null, 'User')`.

Para atualizar somente o terminal PowerShell 7 já aberto:

```powershell
$result = shield get financeiro api-pagamentos
if ($LASTEXITCODE -eq 0) {
    $env:PAYMENT_API_KEY = ($result | ConvertFrom-Json -ErrorAction Stop).value
}
```

## Deploy

O workflow [Build Mateus Hemkemeier Vaults](.github/workflows/build.yml) testa e compila o projeto. Tags `v*` publicam os binários da API Linux e da CLI Windows no GitHub Releases com hashes SHA-256. O deploy da API na juridiques-vm usa a unidade [shield-vault.service](deploy/shield-vault.service). A configuração e a chave de criptografia ficam em `/etc/shield-vault/service.env`, legível por root.

Em produção, o [painel da Vercel](https://hemkemeier-vaults.vercel.app) usa [rewrites](apps/web/vercel.json) para encaminhar `/v1/*` pela origem HTTPS `shield-api.mateuslh.com`. O serviço ocupa a porta local 8020 que era usada pela recording-api do Tá Gravando. O alias `recording-api.mateuslh.com` continua com a política anterior do Cloudflare Access. A API escuta no loopback da VM e usa o banco dedicado `shield_vault` na instância PostgreSQL existente. O GitHub Actions gera os builds sem receber os segredos da VM.

## Credenciais com vários campos

Em **Nova credencial**, adicione campos como `username`, `senha` e `url`. A política de acesso vale para a credencial inteira. Um colaborador autorizado pode consultar todos os campos ou solicitar um campo específico.

| Operação | Resultado |
| --- | --- |
| GET `/v1/vaults/{vault}/secrets/{name}` | `{"fields":{"username":"mateus","senha":"…"}}` |
| GET `/v1/vaults/{vault}/secrets/{name}?field=senha` | `{"value":"…"}` |

O corpo administrativo de criação usa `{"kind":"login","fields":{"username":"mateus","senha":"…"}}`. Ao editar, um campo com `null` preserva seu valor existente. Omitir um campo o remove. O painel apresenta campos existentes com valores em branco para permitir substituição sem revelar o conteúdo. A API aceita até 1000 campos, até 8192 bytes por valor e 1 MiB no objeto JSON dos campos.

Segredos existentes de valor único continuam aceitando o corpo com `value` e retornando `{"value":"…"}`. Se você adicionar campos a um segredo antigo, mantenha o campo `value` para preservar as integrações que leem o valor de sempre.

```powershell
shield get financeiro vercel
shield get --raw --field senha financeiro vercel
shield exec --field senha VERCEL_PASSWORD financeiro vercel -- .\minha-skill.exe
shield env set --field senha VERCEL_PASSWORD financeiro vercel
```

## Setores e validade do token

Em **Setores**, crie um setor e escolha quais credenciais ele pode acessar. Associe o colaborador a quantos setores precisar na tela **Colaboradores**. O token individual passa a acessar a união das credenciais publicadas de todos os seus setores e das concedidas diretamente à pessoa. Ao remover alguém do setor, a pessoa perde o acesso herdado. As permissões individuais continuam vigentes.

Na emissão, escolha uma duração de 1 a 2160 horas ou **Sem expiração**. Um token sem expiração continua válido até ser revogado ou substituído. O token identifica uma única pessoa, independentemente do setor.

| Método | Rota sob `/v1/admin` | Corpo JSON |
| --- | --- | --- |
| PUT | `/sectors/{sector}` | `{"label":"Engenharia"}` |
| DELETE | `/sectors/{sector}` | |
| PUT, DELETE | `/sector-grants/{sector}/{vault}/{name}` | |
| PUT | `/members/{member}` | `{"label":"Ana","sectors":["engenharia","design"]}` |
| POST | `/members/{member}/token` | `{"permanent":true}` ou `{"hours":168}` |

Na atualização do colaborador, envie `"sectors":[]` para remover todas as associações. Omitir a propriedade preserva as associações anteriores. O formato antigo `"sector":"engenharia"` continua aceito para configurar um único setor.

## Navegação de catálogos grandes

Escolha um cofre na lista de **Cofres** e use **Nova credencial** dentro dele. Para cadastrar centenas de campos juntos, selecione **Importar campos em JSON** e cole um objeto de chaves e valores de texto. Abra a credencial para buscar, adicionar, atualizar ou remover um campo por vez. Na tela do colaborador, apenas o campo selecionado é revelado.

O painel pede 20 itens por página. As consultas de catálogo aceitam `q`, `offset` e `limit` (de 1 a 100), e retornam `{"items":[...],"more":true}` quando existe uma próxima página. Use `GET /v1/catalog` para o catálogo do colaborador e `GET /v1/vaults/{vault}/secrets/{name}/fields` para os nomes dos campos. `GET /v1/secrets` e a leitura de uma credencial inteira continuam disponíveis para integrações existentes.

### Publicar várias credenciais

Abra um cofre para marcar os rascunhos e usar **Publicar selecionados**. A seleção permanece quando você troca de página. Use **Publicar todos os rascunhos** para publicar de uma vez todos os rascunhos daquele cofre, inclusive os de outras páginas. Confirme a operação para liberar novas consultas pelos colaboradores que já têm acesso à credencial.

### Liberar um cofre inteiro

Em **Colaboradores → Permissões**, marque **Cofre inteiro** ao lado do cofre que deseja liberar. Para compartilhar com um setor, use **Setores → Credenciais do setor**. A regra cobre as credenciais publicadas e as que forem publicadas no futuro. Expanda um cofre para ajustar o acesso a credenciais específicas, com busca e paginação dentro do cofre. Desmarcar o cofre remove essa regra. Permissões avulsas e acessos herdados continuam valendo.

| Método | Rota sob `/v1/admin` |
| --- | --- |
| PUT, DELETE | `/member-vault-grants/{member}/{vault}` |
| PUT, DELETE | `/sector-vault-grants/{sector}/{vault}` |
| GET | `/browse/permission-vaults?scope=member&id={member}` |
| GET | `/browse/permissions?scope=member&id={member}&vault={vault}` |
