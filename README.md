# Prioriza Ops CLI

CLI em Go para operações Windows da Prioriza (PostgreSQL, Firebird, certificados, limpeza e monitor), com interface no terminal.

## Download

Os binários publicados ficam nas [GitHub Releases](https://github.com/MatheusTKoch/Prioriza-Ops-CLI/releases). O repositório é público; o download não usa token. A página de download é https://matheustkoch.github.io/Prioriza-Ops-CLI-Site/.

Os arquivos de cada release têm nomes fixos:

- Windows: `prioriza-ops-windows-amd64.exe`
- Linux: `prioriza-ops-linux-amd64`

### Windows (PowerShell)

```powershell
Invoke-WebRequest -Uri "https://github.com/MatheusTKoch/Prioriza-Ops-CLI/releases/latest/download/prioriza-ops-windows-amd64.exe" -OutFile "prioriza-ops-windows-amd64.exe"
```

O Windows pode exibir o aviso do **SmartScreen** porque o `.exe` não tem assinatura comercial. Em **Mais informações**, escolha **Executar assim mesmo**.

Ações que exigem Administrador devem ser executadas em um PowerShell ou Prompt aberto **como Administrador**.

### Linux

```bash
curl -L -o prioriza-ops-linux-amd64 https://github.com/MatheusTKoch/Prioriza-Ops-CLI/releases/latest/download/prioriza-ops-linux-amd64
chmod +x prioriza-ops-linux-amd64
```

ou

```bash
wget -O prioriza-ops-linux-amd64 https://github.com/MatheusTKoch/Prioriza-Ops-CLI/releases/latest/download/prioriza-ops-linux-amd64
chmod +x prioriza-ops-linux-amd64
```

Depois execute `./prioriza-ops-linux-amd64`.

## Atualização automática ao abrir

Builds com versão SemVer consultam a última GitHub Release ao abrir. A tela de verificação dura cerca de 3 segundos. Se a máquina estiver offline ou a consulta falhar, o menu abre na versão atual.

Quando existe uma versão mais nova para a plataforma:

1. O CLI baixa o asset correspondente.
2. Confere o SHA-256 com o digest da API do GitHub.
3. Renomeia o executável atual para `.old`.
4. Coloca o arquivo novo no lugar e reabre o aplicativo.
5. Na próxima abertura bem-sucedida, apaga o `.old`.

A aba **Sistema / Atualização** mostra a versão local, a versão remota, as notas da release e permite **Verificar e Atualizar Agora**. Builds `dev` podem consultar a versão remota, mas não são substituídas.

## Build

Build local sem `-ldflags` permanece `dev` e não aplica atualização automática.

```bash
GOOS=windows GOARCH=amd64 go build -o prioriza-ops.exe ./cmd/prioriza-ops
GOOS=linux GOARCH=amd64 go build -o prioriza-ops ./cmd/prioriza-ops
```

Para embutir a versão da release (sem o `v` da tag):

```bash
GOOS=windows GOARCH=amd64 go build -ldflags "-X main.version=0.1.0" -o prioriza-ops-windows-amd64.exe ./cmd/prioriza-ops
GOOS=linux GOARCH=amd64 go build -ldflags "-X main.version=0.1.0" -o prioriza-ops-linux-amd64 ./cmd/prioriza-ops
```

A versão gravada no binário precisa ser igual à versão da tag (`v0.1.0` → `0.1.0`). Se o binário publicado ficasse com uma versão menor que a tag, a atualização automática reabriria o aplicativo em ciclo.

Instruções para testes automatizados, `go vet`, cross-compile e validação manual no Windows estão em [TESTE.md](TESTE.md).

## Uso

O CLI abre uma interface no terminal com 4 abas: **Utilitários Prioriza** (protegida por senha), **Bancos de Dados**, **Limpeza e Performance PC** e **Sistema / Atualização**. Navegue com `Tab`, setas e `Enter`. Ações que exigem Administrador são bloqueadas se o processo não estiver elevado.

Na aba **Utilitários Prioriza**, as ações executam os fluxos reais (Aplicar Config PG 17, firewall, certificados, monitor e otimização). A aba **Bancos de Dados** executa backup/restore do PostgreSQL e reparo/saneamento do Firebird; operações destrutivas pedem aviso e confirmação digitando o nome do banco. **Limpeza e Performance PC** pede a pasta dos executáveis Prioriza e executa a limpeza rápida em 5 etapas (temps, Prefetch/cache do Windows Update se houver Admin, DNS e `.exe` antigos enviados à Lixeira). **Sistema / Atualização** mostra a versão local, a versão remota, as notas da release e os logs recentes; **Verificar e Atualizar Agora** baixa, confere o SHA-256, troca o executável e reabre o aplicativo. Builds `dev` podem consultar a versão remota, mas não são substituídas.

O backup da aplicação de config do PostgreSQL fica em `data/backup-prioriza-ops-YYYYMMDD-HHMMSS`. Cada execução grava um arquivo em `logs/`.

## Configuração

Na primeira execução, se `config.yaml` não existir, o app cria o arquivo ao lado do `.exe` com os valores padrão. Os caminhos, credenciais de banco e demais defaults podem ser editados nesse arquivo. A senha da aba Utilitários fica apenas como hash bcrypt no `config.yaml`.

Logs de execução ficam em `logs/` ao lado do `.exe`.
