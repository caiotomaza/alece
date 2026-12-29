# Segurança e privacidade

O ALECE trata dados financeiros, credenciais e documentos pessoais. Um relato público pode expor informações mesmo quando o defeito parece simples.

## Comunicar uma falha em privado

Na [área de segurança do projeto](https://github.com/caiotomaza/alece/security), procure **Report a vulnerability**. Se a opção estiver indisponível, solicite um canal privado à manutenção pelo [perfil do responsável](https://github.com/caiotomaza). Uma solicitação pública deve conter apenas o pedido de contato. Aguarde um canal confirmado para compartilhar detalhes.

Informe a versão ou o commit, o cenário de execução (`windows-desktop`, `linux-appimage` ou `docker-nas`), o sistema operacional, o tipo de usuário e o efeito observado. Use um perfil fictício para demonstrar o problema. Indique se o defeito permite ler outro perfil, duplicar uma operação ou alterar uma instalação. Não anexe a base, cookies, códigos de recuperação, senhas de app, extratos ou logs sem revisão.

## Escopo e resposta

A triagem foca na árvore principal em Go, SQLite, Vue e Python (`alece_importador`). A manutenção confirma o recebimento em privado, avalia impacto, reproduz com dados sintéticos e coordena a divulgação com a pessoa que relatou.

Uma correção inclui teste de regressão e orientação para instalações afetadas. Se credenciais tiverem sido expostas, revogue-as no serviço de origem e encerre sessões comprometidas.

## Arquitetura de segurança por cenário

- **Windows Desktop (`alece-windows.exe`) e Linux Desktop (`alece-linux.AppImage`):** projetados exclusivamente para execução **local na própria máquina**, escutando estritamente em loopback (`127.0.0.1:19761`). Nenhuma porta é aberta para a rede local ou internet.
- O ALECE usa a [GNU GPL versão 3](LICENSE). Consulte o [handbook](HANDBOOK.md) para conferir a origem dos binários e reproduzir a compilação.
- **NAS / Docker (`linux/amd64`):** o contêiner roda como usuário não-root (`10001:10001`), sistema de arquivos raiz somente leitura (`read_only: true`), `cap_drop: [ALL]`, `no-new-privileges:true` e volume isolado em `/data`. Não exponha a porta diretamente na internet sem proxy reverso com TLS e autenticação adequada.
- **Cabeçalhos e sessões:** todas as respostas HTTP aplicam `Content-Security-Policy`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `Permissions-Policy`, cookies `HttpOnly` + `SameSite=Strict` e proteção contra CSRF (`http.NewCrossOriginProtection`).
- **Backups e importação:** backups automáticos (rotação das 3 cópias mais recentes) contêm dados sensíveis e devem ser protegidos. A prévia de importação valida os documentos antes de gravar no banco; trate arquivos de origem desconhecida com cautela. Consulte o [procedimento de restauração](docs/operacao.md).
