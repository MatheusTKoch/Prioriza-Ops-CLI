# Prioriza Ops CLI

CLI em Go para operações Windows da Prioriza (PostgreSQL, Firebird, certificados, limpeza e monitor), com interface no terminal.

## Build (windows/amd64)

```bash
GOOS=windows GOARCH=amd64 go build -o prioriza-ops.exe ./cmd/prioriza-ops
```

O executável gerado é `prioriza-ops.exe`.

Instruções para testes automatizados, `go vet`, cross-compile e validação manual no Windows estão em [TESTE.md](TESTE.md).

## Uso

O CLI abre uma interface no terminal com 3 abas: **Utilitários Prioriza** (protegida por senha), **Bancos de Dados** e **Limpeza e Performance PC**. Navegue com `Tab`, setas e `Enter`. Ações que exigem Administrador são bloqueadas se o processo não estiver elevado.

Na aba **Utilitários Prioriza**, as ações executam os fluxos reais (Aplicar Config PG 17, firewall, certificados, monitor e otimização). A aba **Bancos de Dados** executa backup/restore do PostgreSQL e reparo/saneamento do Firebird; operações destrutivas pedem aviso e confirmação digitando o nome do banco. **Limpeza e Performance PC** pede a pasta dos executáveis Prioriza e executa a limpeza rápida em 5 etapas (temps, Prefetch/cache do Windows Update se houver Admin, DNS e `.exe` antigos enviados à Lixeira).

O backup da aplicação de config do PostgreSQL fica em `data/backup-prioriza-ops-YYYYMMDD-HHMMSS`. Cada execução grava um arquivo em `logs/`.

## Configuração

Na primeira execução, se `config.yaml` não existir, o app cria o arquivo ao lado do `.exe` com os valores padrão. Os caminhos, credenciais de banco e demais defaults podem ser editados nesse arquivo. A senha da aba Utilitários fica apenas como hash bcrypt no `config.yaml`.

Logs de execução ficam em `logs/` ao lado do `.exe`.
