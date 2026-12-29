O serviço usa Linux AMD64. O [Compose local](../docker/compose.yaml) compila o checkout e publica em loopback. O [modelo para NAS](../build/alece.yaml) usa uma imagem de registro e publica na rede. Confirme a imagem e restrinja o acesso à rede confiável antes de criar o administrador.

## Persistência

O volume em `/data` precisa permitir escrita pelo UID e GID 10001. O banco permanece em `/data/alece.db`. As pastas `backups`, `uploads`, `config`, `logs` e `temp` ficam no mesmo volume. No modelo NAS a origem é `/DATA/AppData/alece`. Guarde outra cópia protegida fora do volume.

## Ensaio de atualização

Em instalação descartável, crie um perfil, saldo e foto. Faça backup, recrie apenas o contêiner com o mesmo volume e confira login, foto, saldo e histórico. Teste também a restauração em volume vazio. Para reversão, preserve o volume atualizado e use uma cópia anterior compatível. Evite remover o volume ou abrir a mesma base simultaneamente por dois servidores.

## Hospedagem e clientes conectados

Em modo servidor/NAS (`docker-nas`), administradores têm acesso à aba **Configurações → Hospedagem**, que exibe a URL copiável do servidor e os endereços IP da rede local para configurar clientes desktop (Windows/Linux) em modo remoto, além da tabela de sessões ativas e recentes (usuário, IP, sistema operacional, tipo de cliente, última atividade e status) com ações para bloquear/desbloquear ou encerrar sessões remotamente.

## Acesso móvel e instalação como PWA

Quando acessado pelo navegador no celular ou tablet (em HTTPS ou `localhost`, exigência dos navegadores para Service Workers), o ALECE oferece instalação na tela inicial como **PWA (`standalone`)** via `/manifest.webmanifest` e ícones oficiais em `/icons/`. O Service Worker (`/sw.js`) armazena em cache exclusivamente o shell estático (HTML, CSS, JS, fontes e ícones) e **nunca** intercepta nem faz cache de `/api/*` ou `/healthz` (que permanecem com `Cache-Control: no-store`). Se a conexão com o NAS cair, a interface exibe um banner informando a indisponibilidade com botão **Tentar reconectar**. Em telas abaixo de `768 px`, a navegação usa barra inferior fixa na zona de polegar, bottom sheets para seletores e diálogos, e cards estruturados no lugar de tabelas horizontais.

## Compilação local de desenvolvimento

A partir da raiz do código-fonte, use `docker compose -f docker/compose.yaml up --build` em uma instalação de teste. O arquivo local usa loopback. O modelo NAS usa uma imagem externa e deve apontar para uma versão conferida. O diretório persistente precisa estar no disco local do NAS. Evite compartilhar o arquivo SQLite diretamente com clientes de rede.
