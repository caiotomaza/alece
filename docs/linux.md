O artefato oficial para Linux (AMD64) é `build/alece-v1.0.0d.AppImage` (`alece-<versão>.AppImage`). A [receita Linux](../packaging/linux/build.sh) empacota o servidor e o leitor. O usuário final precisa de navegador e de suporte a AppImage no sistema.

## Execução

Confira o hash e substitua o nome do exemplo pelo arquivo recebido.

```bash
chmod u+x alece-v1.0.0d.AppImage
./alece-v1.0.0d.AppImage
```

O servidor desktop abre em http://127.0.0.1:19761. Sem parâmetros, usa a pasta de configuração do usuário para localizar a raiz do aplicativo. A integração ao menu por um gerenciador de AppImage é opcional. Se iniciar pelo terminal, encerre com Ctrl+C e aguarde o backup antes de substituir o arquivo.
