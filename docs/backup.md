O backup completo `.zip` inclui o snapshot SQLite (`VACUUM INTO`, sem sessões ativas), os emojis dos perfis financeiros (`profiles.emoji`), os avatares de usuário (tanto em `uploads/avatars/` quanto embutidos em `users.avatar_data` no SQLite), a pasta `config/` e o `manifest.json` com hashes SHA-256 de todos os arquivos. A cópia `.db` cobre apenas o banco. Proteja ambos como dados financeiros sensíveis; o CSV serve apenas para análise.

## Restaurar

1. Guarde uma cópia externa em outro dispositivo protegido.
2. Em instalação limpa, restaure primeiro em diretório vazio com uma versão compatível (veja o [roteiro de operação](operacao.md)).
3. Na restauração pela interface (**Configurações → Backup**), o ALECE valida zip-slip, links simbólicos, limites de tamanho, hashes SHA-256 e integridade SQLite (`PRAGMA integrity_check` e `foreign_key_check`), gera um backup preventivo automático antes de substituir os arquivos, executa rollback em caso de falha e invalida todas as sessões ativas (exigindo novo login).
4. Após entrar novamente, confira perfis financeiros (incluindo emojis), foto de perfil, saldos por conta, despesas, faturas e histórico.

## Retenção unificada

O ALECE aplica a mesma regra de retenção a **todos** os backups da pasta `backups/` (automáticos, manuais, preventivos e pré-atualização):

- Mantém **apenas 1 arquivo por dia** (sempre o backup mais recente daquele dia).
- Mantém apenas os **3 dias mais recentes** (máximo de **3 arquivos** no diretório `backups/`).
- Ao criar um novo backup em um dia posterior, o dia mais antigo fora da janela de 3 dias é removido automaticamente.

No modo desktop Windows, o banco e os arquivos em execução ficam em `%LOCALAPPDATA%\alece`, enquanto `backups\` e `logs\` permanecem em `C:\Program Files\alece`. O botão de pasta no **Registro de backups** abre diretamente `C:\Program Files\alece\backups` no Windows Explorer com o arquivo selecionado (`/select,"<caminho>"`). No modo NAS/Docker, a ação exibe download direto do arquivo `.zip`.
