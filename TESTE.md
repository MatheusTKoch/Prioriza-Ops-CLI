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

O arquivo `prioriza-ops.exe` pode ser copiado para a VM Windows. O build nativo Linux continua disponível com:

```bash
GOOS=linux GOARCH=amd64 go build -o prioriza-ops ./cmd/prioriza-ops
```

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

Copie `Z:\prioriza-ops.exe` para uma pasta local, por exemplo `C:\Prioriza\ops`, e execute o CLI a partir dessa pasta. Na primeira execução o programa cria `config.yaml` e a pasta `logs` ao lado do `.exe`.

Para encerrar a VM:

```bash
docker stop windows11
```

## 4. Checklist no PowerShell e no cmd.exe

Execute o mesmo roteiro duas vezes: uma no **PowerShell** e outra no **cmd.exe**. Repita as ações que exigem Administrador em um terminal elevado.

### Interface

- [ ] `prioriza-ops.exe` abre a TUI com as abas **Utilitários Prioriza**, **Bancos de Dados** e **Limpeza e Performance PC**.
- [ ] Acentos e cedilha aparecem corretamente (`Utilitários`, `Temporários`, `não`).
- [ ] Cores, bordas e seleção do item atual são visíveis.
- [ ] `Tab`, setas e `Enter` navegam; `q` ou `Ctrl+C` encerram.
- [ ] A aba Utilitários pede a senha configurada em `config.yaml`.

### Arquivos ao lado do executável

- [ ] `config.yaml` é criado com os padrões (`C:\Program Files\PostgreSQL\17\...`, Firebird, OpenSSL).
- [ ] Cada execução grava um arquivo em `logs\`.
- [ ] Caminhos colados com aspas, por exemplo `"C:\Prioriza\exe"`, são aceitos.

### Bancos de Dados

- [ ] **PostgreSQL Backup .dump** pede nome do banco, pasta, host, porta, usuário e senha.
- [ ] **PostgreSQL Backup .sql + .zip** usa a pasta de `sql_backup_dir` (padrão `C:\GEN\Backup`).
- [ ] **PostgreSQL Restaurar .dump** exige confirmação digitando o nome do banco de destino.
- [ ] **Firebird Reparar e Backup** exige o nome do arquivo `.FDB` antes do `gfix -mend`.
- [ ] **Firebird Saneamento/Rede** exige o nome do banco sem `.FDB`.

Sem PostgreSQL/Firebird instalados, o esperado é uma mensagem de erro clara (pasta `bin`/`data` ou ferramenta `.exe` ausente), sem travar a TUI.

### Utilitários Prioriza

Sem Administrador, estas ações devem ser bloqueadas:

- [ ] Aplicar Config PG 17
- [ ] Liberar PG no Firewall (Admin)
- [ ] Instalar Monitor (Admin)
- [ ] Otimizar e Atualizar Horário (Admin)

Com Administrador, só execute em um Windows de teste:

- [ ] **Aplicar Config PG 17** detecta a instalação, faz backup datado em `data\backup-prioriza-ops-YYYYMMDD-HHMMSS` e valida a porta.
- [ ] **Liberar PG no Firewall (Admin)** recria a regra `Postgre_entrada`.
- [ ] **Gerar PFX / CSR TXT** aceita pasta do certificado e caminho do OpenSSL.
- [ ] **Instalar Monitor (Admin)** pede a pasta do `monitor_de_apps.exe`.
- [ ] **Renovar Arquivos Boleto Sicoob** pede PFX, pasta de saída e senha.
- [ ] **Otimizar e Atualizar Horário (Admin)** percorre as 7 etapas e mostra data/hora.

### Limpeza e Performance PC

- [ ] **Executar limpeza rápida** pede a pasta dos executáveis Prioriza.
- [ ] Sem Administrador, a etapa de Prefetch/Windows Update fica **PULADO** e pede para reabrir como Admin.
- [ ] Com Administrador, as 5 etapas concluem e o resumo aparece na TUI.
- [ ] Executáveis antigos no padrão `[número]....exe` da empresa Prioriza vão para a Lixeira; a Lixeira em si não é esvaziada.

## 5. GitHub Actions

O workflow [`.github/workflows/ci.yml`](.github/workflows/ci.yml) roda em `push` e `pull_request`:

- matriz `ubuntu-latest` e `windows-latest`: `go vet ./...`, `go test ./...` e build do binário;
- job extra no Ubuntu: cross-compile `linux/amd64` e `windows/amd64`.

Para acompanhar:

1. Abra o repositório no GitHub.
2. Vá em **Actions**.
3. Abra a execução **CI** do commit ou do Pull Request.
4. Confira os jobs **Test (ubuntu-latest)**, **Test (windows-latest)** e **Cross-compile**.
5. Os três precisam ficar verdes antes do merge.

Se um job falhar, abra o log do passo (`Go vet`, `Go test` ou `Build`) e reproduza o mesmo comando na máquina local correspondente.
