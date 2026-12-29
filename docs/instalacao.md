O ALECE tem três destinos AMD64. Escolha [Windows](windows.md), [Linux](linux.md) ou [NAS](nas.md). Os artefatos de build e distribuição ficam exclusivamente em `build/` (`alece-v1.0.0d.exe`, `alece-v1.0.0d.AppImage` e `alece.yaml`), sem arquivos extras ou pastas temporárias. O ZIP de código-fonte requer compilação.

## Antes de começar

Confira a versão, a arquitetura e o SHA-256 na origem confiável da distribuição. No PowerShell, use `Get-FileHash -Algorithm SHA256 -LiteralPath caminho`. No Linux, use `sha256sum arquivo`. Consulte o [estado da validação](validacao.md).

## Primeiro uso

Crie o administrador, guarde os códigos fora da instalação e crie o perfil financeiro. Abra **Visão geral → Ver saldos → Novo**. Com R$ 500 iniciais e uma despesa paga de R$ 120, confira R$ 380. Reinicie e confira o mesmo saldo. Faça um [backup](backup.md) e restaure em uma pasta separada antes de adotar a versão.
