---
name: vault-consumer
description: Escreve instruções para skills e automações que precisam receber uma variável de ambiente via CLI do Mateus Hemkemeier Vaults. Use ao criar ou revisar uma skill que consome um segredo do Vault, ou quando pedirem o comando para injetar uma credencial em um processo.
---

# Consumir um segredo do Vault

Ao criar uma skill, use apenas os identificadores do cofre, da credencial e do campo, o nome da variável que o programa espera e o comando que vai executar. Se faltar um identificador ou o comando do programa, peça esse dado ou marque-o como placeholder explícito. Mantenha a variável como requisito de execução. Deixe o valor e o token fora do `SKILL.md`, de arquivos do projeto, dos argumentos do programa e dos logs.

## Instrução que deve aparecer na skill resultante

Escreva uma frase que diga qual variável o programa precisa, um comando copiável e o que acontece ao executá-lo. Exemplo para uma automação que lê `VERCEL_PASSWORD` do ambiente:

```powershell
shield exec --field senha VERCEL_PASSWORD financeiro vercel -- node .\scripts\sincronizar.mjs
```

Explique que a CLI busca o campo `senha` da credencial `vercel` no cofre `financeiro`, inicia o Node com `VERCEL_PASSWORD` no ambiente e substitui qualquer valor anterior dessa variável no processo iniciado. Se o Vault negar ou falhar, a CLI não inicia o programa. Para uma credencial de valor único, omita `--field senha`. No Windows, execute `install` no binário baixado uma vez para disponibilizar `shield` no PATH do usuário. Em macOS ou Linux, use `shield` pelo PATH ou `./shield` na pasta do binário.

O executor precisa da CLI, de `SHIELD_URL` apontando para `https://shield-api.mateuslh.com` (ou para o Vault indicado pelo usuário) e de `SHIELD_USER_TOKEN` fornecido pelo ambiente de execução. No Windows, a pessoa pode usar `shield configure` uma vez para salvar seu token individual no perfil. Em runners, injete o token pelo mecanismo de segredos do ambiente. Cada pessoa usa seu token individual com acesso à credencial. A CLI resolve o segredo na hora de executar. Para conferir a conta e os acessos disponíveis, use `shield whoami` e `shield list`.

Use `exec` como padrão, inclusive para documentação. Reserve `env set` para quando o usuário quiser gravar explicitamente a variável no perfil do Windows. Durante a autoria, valide a sintaxe com `shield help` ou com credenciais de teste. Preserve segredos reais para a execução autorizada do programa e evite executar `get --raw` como demonstração, pois ele escreve o segredo em stdout.
