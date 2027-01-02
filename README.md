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

Ao abrir, o `.exe` solicita **Administrador** pelo UAC (`runas`). Aceite a solicitação para liberar as ações de Admin. Se clicar em **Não**, o aplicativo abre sem elevação e essas ações permanecem bloqueadas. O binário não usa manifesto `requireAdministrator` e não clica em **Sim** no UAC automaticamente.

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

Depois execute `./prioriza-ops-linux-amd64`. No Linux o aplicativo não tenta elevar privilégios.

## Atualização automática ao abrir

Builds com versão SemVer consultam a última GitHub Release ao abrir. A tela de verificação dura cerca de 3 segundos. Se a máquina estiver offline ou a consulta falhar, o menu abre na versão atual.

Quando existe uma versão mais nova para a plataforma:

1. O CLI baixa o asset correspondente.
2. Confere o SHA-256 com o digest da API do GitHub.
3. Renomeia o executável atual para `.old`.
4. Coloca o arquivo novo no lugar e reabre o aplicativo.
5. Na próxima abertura bem-sucedida, apaga o `.old`.

A aba **Sistema / Configuração** mostra a versão local, a versão remota, as notas da release e permite **Verificar e Atualizar Agora**. Builds `dev` podem consultar a versão remota, mas não são substituídas. No Windows, a reabertura após a atualização volta a solicitar Administrador na inicialização.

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

O CLI abre uma interface no terminal com 4 abas: **Utilitários Prioriza** (protegida por senha), **Bancos de Dados**, **Limpeza e Performance PC** e **Sistema / Configuração**. Navegue com `Tab`, setas e `Enter`. Ações que exigem Administrador são bloqueadas se o processo não estiver elevado.

Na aba **Utilitários Prioriza**, as ações executam os fluxos reais (Aplicar Config PG 17, firewall, certificados, monitor e otimização). A aba **Bancos de Dados** executa backup/restore do PostgreSQL e reparo/saneamento do Firebird; operações destrutivas pedem aviso e confirmação digitando o nome do banco.

**Limpeza e Performance PC** tem três ações:

- **Executar limpeza rápida** pede a pasta dos executáveis Prioriza e executa a limpeza em 5 etapas (temps, Prefetch/cache do Windows Update se houver Admin, DNS e `.exe` antigos enviados à Lixeira). Sem Administrador, a etapa de Prefetch e cache do Windows Update fica **PULADO**, porque o aplicativo solicita essa elevação na inicialização.
- **Desativar UAC (Admin)** pede confirmação e define o Controle de Conta de Usuário para **Nunca notificar** (`ConsentPromptBehaviorAdmin=0`, `PromptOnSecureDesktop=0`). `EnableLUA` não é alterado. O Windows pode pedir para encerrar a sessão.
- **Ajustar Opções de Energia (Admin)** pede confirmação e, no plano atual, em AC e DC, define suspensão, hibernação e desligamento do disco em **Nunca**, desativa a suspensão seletiva USB e o PCI Express Link State. O tempo de desligamento do monitor permanece como está.

No Linux, **Desativar UAC** e **Ajustar Opções de Energia** informam que só funcionam no Windows.

**Sistema / Configuração** mostra a versão local, a versão remota, as notas da release e os logs recentes. Os itens da aba são **Editar configuração** e **Verificar e Atualizar Agora**. **Verificar e Atualizar Agora** baixa, confere o SHA-256, troca o executável e reabre o aplicativo. Builds `dev` podem consultar a versão remota, mas não são substituídas.

O backup da aplicação de config do PostgreSQL fica na pasta `data` do PostgreSQL, em `backup-prioriza-ops-YYYYMMDD-HHMMSS`.

## Configuração

Os valores padrão ficam no binário. O aplicativo não cria `config.yaml` ao lado do `.exe`.

Na primeira execução, se o arquivo ainda não existir, o app grava `config.yaml` na pasta de dados do usuário:

- Windows: `%APPDATA%\PriorizaOps\config.yaml`
- Linux: `~/.config/PriorizaOps/config.yaml`

Um `config.yaml` antigo ao lado do executável é ignorado: não é importado e não é apagado.

**Editar configuração**, na aba **Sistema / Configuração**, altera todos os parâmetros atuais, inclusive as senhas de banco. As senhas aparecem mascaradas. O hash da senha da aba Utilitários não entra nesse formulário.

Logs de execução ficam em:

- Windows: `%APPDATA%\PriorizaOps\prioriza_ops_log`
- Linux: `~/.config/PriorizaOps/prioriza_ops_log`

A pasta `logs/` antiga ao lado do `.exe` permanece no lugar. Um `logs_dir` relativo fica dentro da pasta `PriorizaOps`. Um caminho absoluto é usado como está.
