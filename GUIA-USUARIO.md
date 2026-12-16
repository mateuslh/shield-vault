# Guia rápido do Mateus Hemkemeier Vaults

Abra o [painel do Vault](https://hemkemeier-vaults.vercel.app/) com o token individual fornecido pela sua equipe. No painel, você encontra os cofres, as credenciais e os campos liberados para você.

## 1. Instale a CLI uma vez no Windows

Baixe o executável na [página de releases](https://github.com/mateuslh/shield-vault/releases/latest). Escolha `shield-windows-amd64.exe` para Windows x64 ou `shield-windows-arm64.exe` para Windows ARM64. Abra o PowerShell na pasta do download e rode o comando da sua versão:

```powershell
.\shield-windows-amd64.exe install
```

```powershell
.\shield-windows-arm64.exe install
```

Depois, abra um novo PowerShell pelo menu Iniciar. O comando `shield` ficará disponível de qualquer pasta. Você pode apagar o arquivo baixado.

## 2. Configure o endereço e salve seu token

No PowerShell, rode:

```powershell
$env:SHIELD_URL = 'https://hemkemeier-vaults.vercel.app/'
[Environment]::SetEnvironmentVariable('SHIELD_URL', $env:SHIELD_URL, 'User')
shield configure
shield whoami
shield list
```

Ao rodar `shield configure`, cole seu token individual no prompt. A digitação fica oculta, e a CLI grava o token na variável de ambiente `SHIELD_USER_TOKEN` do seu perfil. `shield whoami` confirma a conta e `shield list` lista as credenciais liberadas. Rode `shield configure` de novo quando precisar trocar de token.

## 3. Rode a skill com a variável que ela precisa

Por exemplo, se o programa espera `VERCEL_PASSWORD` e a senha fica no campo `senha` de `financeiro/vercel`:

```powershell
shield exec --field senha VERCEL_PASSWORD financeiro vercel -- node .\scripts\sincronizar.mjs
```

A CLI busca o segredo e inicia o programa com `VERCEL_PASSWORD` no ambiente dele. Use o comando fornecido pela sua skill com os nomes corretos. Se a consulta falhar, o programa não inicia.

Se você precisar salvar o segredo como variável no seu perfil do Windows para outros programas, rode:

```powershell
shield env set --field senha VERCEL_PASSWORD financeiro vercel
```

Isso cria ou atualiza a variável no seu perfil. Abra um novo terminal para carregar o valor. Use `shield exec` quando a variável só for necessária durante a execução da skill. Guarde seu token e seus segredos fora de arquivos compartilhados, do código e das instruções da skill.
