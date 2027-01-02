# Testes do Prioriza Ops CLI

Este guia descreve como validar o CLI em Linux e Windows: suíte automatizada, geração do `.exe` a partir do Ubuntu, teste manual em uma VM Windows 11 e acompanhamento no GitHub Actions.

O módulo exige a versão de Go declarada em `go.mod`.

## 1. Testes automatizados locais

Na raiz do repositório:

### Linux (Ubuntu)

```bash
go vet ./...
go test ./...
go build -o prioriza-ops ./cmd/prioriza-ops
```

### Windows (PowerShell ou cmd.exe)

```powershell
go vet ./...
go test ./...
go build -o prioriza-ops.exe ./cmd/prioriza-ops
```

Builds locais sem `-ldflags` ficam com versão `dev`. Para testar a atualização automática, gere o binário com a versão SemVer:

```bash
go build -ldflags "-X main.version=0.1.0" -o prioriza-ops ./cmd/prioriza-ops
```

```powershell
go build -ldflags "-X main.version=0.1.0" -o prioriza-ops.exe ./cmd/prioriza-ops
```

A versão embutida deve ser igual à tag da release, sem o `v` inicial (`v0.1.0` → `0.1.0`).

Os testes usam pastas temporárias e comandos falsos (`FakeCommander`). Eles não param serviços, não alteram o firewall e não exigem PostgreSQL, Firebird ou OpenSSL instalados.

Para um pacote específico:

```bash
go test ./internal/runner ./internal/winops ./internal/config ./internal/tui
```

## 2. Gerar o executável Windows no Ubuntu

Cross-compile a partir do Linux:

```bash
GOOS=windows GOARCH=amd64 go build -o prioriza-ops.exe ./cmd/prioriza-ops
```

Para um binário de release com versão:

```bash
GOOS=windows GOARCH=amd64 go build -ldflags "-X main.version=0.1.0" -o prioriza-ops-windows-amd64.exe ./cmd/prioriza-ops
GOOS=linux GOARCH=amd64 go build -ldflags "-X main.version=0.1.0" -o prioriza-ops-linux-amd64 ./cmd/prioriza-ops
```

O arquivo `prioriza-ops.exe` pode ser copiado para a VM Windows. O build nativo Linux continua disponível com:

```bash
GOOS=linux GOARCH=amd64 go build -o prioriza-ops ./cmd/prioriza-ops
```

## 2.1 Download da GitHub Release

Os assets publicados usam nomes fixos e o repositório é público (sem token).

Windows (PowerShell):

```powershell
Invoke-WebRequest -Uri "https://github.com/MatheusTKoch/Prioriza-Ops-CLI/releases/latest/download/prioriza-ops-windows-amd64.exe" -OutFile "prioriza-ops-windows-amd64.exe"
```

O Windows pode mostrar o aviso do SmartScreen porque o `.exe` não tem assinatura comercial. Em **Mais informações**, escolha **Executar assim mesmo**. Ao abrir, o `.exe` solicita Administrador pelo UAC. Se a solicitação for recusada, o aplicativo abre sem elevação e as ações de Admin ficam bloqueadas.

Linux:

```bash
curl -L -o prioriza-ops-linux-amd64 https://github.com/MatheusTKoch/Prioriza-Ops-CLI/releases/latest/download/prioriza-ops-linux-amd64
chmod +x prioriza-ops-linux-amd64
```

```bash
wget -O prioriza-ops-linux-amd64 https://github.com/MatheusTKoch/Prioriza-Ops-CLI/releases/latest/download/prioriza-ops-linux-amd64
chmod +x prioriza-ops-linux-amd64
```

Ao abrir um build SemVer, o CLI mostra uma tela de verificação de cerca de 3 segundos, consulta a última release, e se houver versão mais nova baixa o asset, confere o SHA-256 do digest da API do GitHub, renomeia o executável atual para `.old`, reabre o aplicativo e apaga o `.old` na próxima abertura bem-sucedida. Sem rede, o menu abre na versão atual. No Linux o aplicativo não tenta elevar privilégios.

## 3. Teste manual em VM Windows 11 no Ubuntu

O host precisa de KVM (`/dev/kvm`). Confirme com `kvm-ok` (pacote `cpu-checker`).

Crie uma pasta compartilhada, gere o `.exe` e suba o Windows 11 com [dockur/windows](https://github.com/dockur/windows):

```bash
mkdir -p "$HOME/windows-share" "$HOME/windows-vm"
GOOS=windows GOARCH=amd64 go build -o "$HOME/windows-share/prioriza-ops.exe" ./cmd/prioriza-ops

docker run -d --name windows11 \
  -e VERSION=11 \
  -e RAM_SIZE=4G \
  -e CPU_CORES=2 \
  -p 8006:8006 \
  -p 3389:3389/tcp \
  -p 3389:3389/udp \
  --device=/dev/kvm \
  --device=/dev/net/tun \
  --cap-add NET_ADMIN \
  -v "$HOME/windows-vm:/storage" \
  -v "$HOME/windows-share:/shared" \
  --stop-timeout 120 \
  docker.io/dockurr/windows
```

Abra [http://127.0.0.1:8006](http://127.0.0.1:8006) e aguarde a instalação. Depois do desktop, a pasta compartilhada aparece como `Shared` na área de trabalho e como unidade `Z:`.

Copie `Z:\prioriza-ops.exe` para uma pasta local, por exemplo `C:\Prioriza\ops`, e execute o CLI a partir dessa pasta. Na primeira execução o programa cria `%APPDATA%\PriorizaOps\config.yaml` e a pasta `%APPDATA%\PriorizaOps\prioriza_ops_log`. Não deve aparecer `config.yaml` nem `logs` novos ao lado do `.exe`.

Para encerrar a VM:

```bash
docker stop windows11
```

## 4. Checklist no PowerShell e no cmd.exe

Execute o mesmo roteiro duas vezes: uma no **PowerShell** e outra no **cmd.exe**. Na abertura, aceite o UAC quando quiser testar ações de Administrador. Para o caso sem elevação, recuse o UAC e confirme que o menu ainda abre.

### Interface

- [ ] Ao abrir `prioriza-ops.exe`, o Windows mostra o UAC pedindo Administrador.
- [ ] Aceitar o UAC abre a TUI elevada. Recusar o UAC abre a TUI sem Administrador.
- [ ] `prioriza-ops.exe` abre a TUI com as abas **Utilitários Prioriza**, **Bancos de Dados**, **Limpeza e Performance PC** e **Sistema / Configuração**.
- [ ] Acentos e cedilha aparecem corretamente (`Utilitários`, `Temporários`, `não`).
- [ ] Cores, bordas e seleção do item atual são visíveis.
- [ ] `Tab`, setas e `Enter` navegam; `q` ou `Ctrl+C` encerram.
- [ ] A aba Utilitários pede a senha configurada em `%APPDATA%\PriorizaOps\config.yaml`.

### Configuração e logs na pasta do usuário

- [ ] `config.yaml` é criado em `%APPDATA%\PriorizaOps\` com os padrões (`C:\Program Files\PostgreSQL\17\...`, Firebird, OpenSSL).
- [ ] Nenhum `config.yaml` novo aparece ao lado do `.exe`.
- [ ] Um `config.yaml` antigo ao lado do `.exe` permanece no lugar, não é lido e não é apagado.
- [ ] Cada execução grava um arquivo em `%APPDATA%\PriorizaOps\prioriza_ops_log\`.
- [ ] A pasta `logs\` antiga ao lado do `.exe` permanece no lugar.
- [ ] Caminhos colados com aspas, por exemplo `"C:\Prioriza\exe"`, são aceitos.

### Bancos de Dados

- [ ] **PostgreSQL Backup .dump** pede nome do banco, pasta, host, porta, usuário e senha.
- [ ] **PostgreSQL Backup .sql + .zip** usa a pasta de `sql_backup_dir` (padrão `C:\GEN\Backup`).
- [ ] **PostgreSQL Restaurar .dump** exige confirmação digitando o nome do banco de destino.
- [ ] **Firebird Reparar e Backup** exige o nome do arquivo `.FDB` antes do `gfix -mend`.
- [ ] **Firebird Saneamento/Rede** exige o nome do banco sem `.FDB`.

Sem PostgreSQL/Firebird instalados, o esperado é uma mensagem de erro clara (pasta `bin`/`data` ou ferramenta `.exe` ausente), sem travar a TUI.

### Utilitários Prioriza

Sem Administrador (UAC recusado), estas ações devem ser bloqueadas. A mensagem informa que o aplicativo já solicita Administrador na inicialização:

- [ ] Aplicar Config PG 17
- [ ] Liberar PG no Firewall (Admin)
- [ ] Instalar Monitor (Admin)
- [ ] Otimizar e Atualizar Horário (Admin)

Com Administrador (UAC aceito), só execute em um Windows de teste:

- [ ] **Aplicar Config PG 17** detecta a instalação, faz backup datado em `data\backup-prioriza-ops-YYYYMMDD-HHMMSS` e valida a porta.
- [ ] **Liberar PG no Firewall (Admin)** recria a regra `Postgre_entrada`.
- [ ] **Gerar PFX / CSR TXT** aceita pasta do certificado e caminho do OpenSSL.
- [ ] **Instalar Monitor (Admin)** pede a pasta do `monitor_de_apps.exe`.
- [ ] **Renovar Arquivos Boleto Sicoob** pede PFX, pasta de saída e senha.
- [ ] **Otimizar e Atualizar Horário (Admin)** percorre as 7 etapas e mostra data/hora.

### Limpeza e Performance PC

- [ ] **Executar limpeza rápida** pede a pasta dos executáveis Prioriza.
- [ ] Sem Administrador, a etapa de Prefetch/Windows Update fica **PULADO** e informa que o aplicativo solicita Administrador na inicialização e que essa etapa precisa da elevação.
- [ ] Com Administrador, as 5 etapas concluem e o resumo aparece na TUI.
- [ ] Executáveis antigos no padrão `[número]....exe` da empresa Prioriza vão para a Lixeira; a Lixeira em si não é esvaziada.
- [ ] **Desativar UAC (Admin)** pede confirmação. Com Administrador, define Nunca notificar (`ConsentPromptBehaviorAdmin=0`, `PromptOnSecureDesktop=0`) e não altera `EnableLUA`. O Windows pode pedir para encerrar a sessão.
- [ ] **Ajustar Opções de Energia (Admin)** pede confirmação. No plano atual, em AC e DC: suspensão, hibernação e disco em Nunca; suspensão seletiva USB desativada; PCI Express Link State desativado. O tempo do monitor não muda.
- [ ] Sem Administrador, as duas ações de Admin desta aba ficam bloqueadas.

### Sistema / Configuração

- [ ] A aba mostra a versão local, a versão remota (ou a falha da consulta) e as notas da release quando existirem.
- [ ] Os itens da aba são **Editar configuração** e **Verificar e Atualizar Agora**.
- [ ] **Editar configuração** mostra os parâmetros atuais, inclusive senhas de PostgreSQL e Firebird mascaradas, e não edita o hash da senha da aba Utilitários.
- [ ] Salvar a configuração grava `%APPDATA%\PriorizaOps\config.yaml`.
- [ ] Um `logs_dir` relativo permanece dentro de `%APPDATA%\PriorizaOps`. Um caminho absoluto é aceito.
- [ ] Os logs recentes de `%APPDATA%\PriorizaOps\prioriza_ops_log\` aparecem; se a pasta estiver vazia, a TUI informa isso.
- [ ] **Verificar e Atualizar Agora** em um build `dev` é recusado e o binário local permanece.
- [ ] Em um build com versão SemVer, a ação baixa, confere o SHA-256, troca o `.exe` e reabre o aplicativo quando houver release mais nova.
- [ ] Ao abrir um build SemVer, a tela de verificação aparece por cerca de 3 segundos; sem internet o menu abre na versão atual.
- [ ] Depois de uma atualização, o arquivo `.old` some na abertura seguinte.
- [ ] O SmartScreen pode avisar que o `.exe` não está assinado; **Executar assim mesmo** permite abrir.
- [ ] Ações de Administrador, com o UAC recusado, informam que o aplicativo já solicita Administrador na inicialização.

## 5. GitHub Actions

O workflow [`.github/workflows/ci.yml`](.github/workflows/ci.yml) roda em `push` e `pull_request`:

- matriz `ubuntu-latest` e `windows-latest`: `go vet ./...`, `go test ./...` e build do binário;
- job extra no Ubuntu: cross-compile `linux/amd64` e `windows/amd64`.

O workflow [`.github/workflows/release.yml`](.github/workflows/release.yml) publica os assets da tag `vX.Y.Z`. Ele gera `prioriza-ops-windows-amd64.exe` e `prioriza-ops-linux-amd64` com `-ldflags "-X main.version=X.Y.Z"` e cria ou atualiza a GitHub Release.

A primeira versão `v0.1.0` é publicada de forma explícita: o `push` da tag inicia o workflow **Release**. Depois disso, [`.github/workflows/auto-release.yml`](.github/workflows/auto-release.yml) lê Conventional Commits no `push` para `main`: `feat` sobe MINOR, `fix` sobe PATCH, `BREAKING CHANGE` ou `tipo!:` sobe MAJOR. Sem esses commits, nenhuma tag nova é criada. Quando cria a tag, o **Auto Release** chama o workflow **Release** com `workflow_call`. O `push` da tag feito com `GITHUB_TOKEN` não inicia outro workflow.

Se a publicação falhar depois que a tag já existir, recupere em **Actions → Release → Run workflow** (`workflow_dispatch`) informando a tag `vX.Y.Z`.

Para acompanhar:

1. Abra o repositório no GitHub.
2. Vá em **Actions**.
3. Abra a execução **CI** do commit ou do Pull Request.
4. Confira os jobs **Test (ubuntu-latest)**, **Test (windows-latest)** e **Cross-compile**.
5. Os três precisam ficar verdes antes do merge.
6. Depois de `v0.1.0` explícita, confira o workflow **Release**. Depois de um bump em `main`, confira **Auto Release** e o **Release** chamado por ele, além dos dois assets na página da release.
7. Se a tag existir e os assets faltarem, rode **Release** manualmente com `workflow_dispatch` e a tag `vX.Y.Z`.

Se um job falhar, abra o log do passo (`Go vet`, `Go test` ou `Build`) e reproduza o mesmo comando na máquina local correspondente.

A validação manual em VM Windows fica a cargo do Matheus.
