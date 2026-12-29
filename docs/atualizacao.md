A versão de desenvolvimento aparece como `dev`. Uma distribuição deve usar a mesma versão no servidor, no instalador e na imagem. Veja o [processo de versão](../HANDBOOK.md).

## Atualizar com segurança

Antes da troca, faça um [backup verificado](backup.md). No Windows, a consulta de versão pode ocorrer ao encerrar. Aplique a versão pelo assistente. No Linux, encerre o servidor e substitua o AppImage. No NAS, fixe uma versão ou digest e recrie o contêiner sem remover o volume.

Se a nova versão apresentar divergências, suspenda as gravações. Preserve a base atual e abra uma cópia anterior em outra pasta com a versão correspondente. Confira os lançamentos posteriores antes de retomar.
