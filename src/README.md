# Rabello Multistream 0.3.0

Projeto experimental para OBS Studio 31+ no Windows x64. GPL-2.0-or-later. Leia o INICIO.html na raiz do pacote para configurar e remover o plugin.

## Atualizador em 0.3.0

O painel pede um token fine-grained de leitura de Contents para `itsRabellox/rabello-multistream`. Ele é opcional e fica no perfil protegido com DPAPI. A consulta usa a [árvore de main](https://docs.github.com/en/rest/git/trees#get-a-tree) e baixa o [objeto Git](https://docs.github.com/en/rest/git/blobs#get-a-blob) pelo identificador retornado. O cliente aceita apenas o endereço fixo da API do GitHub e rejeita redirecionamentos. Ele não abre links do ZIP.

- `updates.go` coordena a consulta em segundo plano e o início do instalador ao fechar o canal de comunicação com o OBS. A verificação nunca dispara comandos de transmissão.
- `release.go` compara versões numéricas estáveis e valida o tamanho, o objeto Git, o arquivo de versão, os hashes SHA-256 internos e os cabeçalhos Windows x64. O ZIP pode ter até 32 MiB. Somente os dois binários e os dois idiomas conhecidos entram na instalação.
- `install.go` prepara uma cópia do auxiliar já instalado em `data\RabelloAplicar.exe` e guarda o pacote em `%LOCALAPPDATA%\RabelloMultistream`. O processo aguarda até 90 segundos pela saída do OBS e do auxiliar original. Verifica o SHA-256 do pacote novamente, prepara cópias de segurança e troca o auxiliar por último. Em caso de falha ao mover, tenta restaurar os arquivos já trocados. O código não eleva privilégios. Se o processo for interrompido à força durante a troca, pode ser necessário reinstalar.
- O repositório é a fonte de confiança. Quem pode enviar um ZIP para a `main` pode distribuir código para os usuários que ativaram esta função. Proteja o acesso de escrita. Os hashes não comprovam a autoria do pacote.

## Preparar uma atualização

1. Altere `src/version.txt` para o próximo número estável no formato `MAIOR.MENOR.CORREÇÃO`. Por exemplo, use `0.3.1` depois de `0.3.0`. Mantenha a quebra de linha final. Atualize também a documentação da versão.
2. No Linux com as ferramentas de compilação abaixo e Python 3.10+, entre em `src` e execute `sh build.sh` seguido de `python3 pacote.py`. Para uma alteração apenas no auxiliar, pode-se conservar a DLL distribuída anteriormente, desde que o código nativo permaneça idêntico. A 0.3.0 conserva a DLL original das versões 0.1.0 e 0.2.0 para compatibilidade com o assistente de migração.
3. O script gera o ZIP na raiz e testa o resultado com o próprio leitor do atualizador. Confira o arquivo e teste em uma instalação descartável antes de publicar. Faça o commit do ZIP na raiz de `main` junto com o código e `SHA256SUMS.txt`. Para instalação automática, apenas o ZIP é necessário. Uma versão ainda maior é necessária para corrigir uma versão que já foi instalada.
4. No painel com uma versão anterior, use **Verificar agora**, aguarde o aviso e feche o OBS. Aguarde a saída do processo `RabelloAplicar.exe`, reabra o OBS e confira a nova versão e os canais. Teste também o cancelamento e a falta de permissão de gravação.

## Mudanças em 0.2.0

Cada plataforma tem sua própria tela e abre somente o respectivo site oficial. Restream continua no menu Contas. O atualizador confere a DLL e a versão anterior, substitui apenas RabelloHost.exe e mantém o arquivo de perfil. A DLL distribuída é a mesma da versão 0.1.0. O script de build recompila os dois binários para instalações novas.

- `providers.go` implementa a importação via OAuth com PKCE e retorno local específico por plataforma. O código de autorização é de uso único. Não há aplicativo de desenvolvedor de terceiros embutido no pacote.
- Twitch e Kick usam as permissões de leitura de chave do usuário. O YouTube filtra o canal autorizado na primeira página de até 50 transmissões reutilizáveis. O Login Kit do TikTok obtém o nome de exibição do perfil. O operador precisa informar os dados do LIVE Center antes de poder ativar a saída.
- O operador confirma qual canal deseja salvar. O perfil guarda a identificação e as configurações de transmissão selecionadas, sem guardar o token OAuth da importação ou o segredo do desenvolvedor. A renovação de tokens do Restream continua separada. Chaves locais precisam ser cadastradas novamente se forem trocadas.
- As entradas legadas de 0.1.0 mantêm o formato anterior. O novo campo Imported é falso por padrão em registros antigos.
- Os testes de `providers_test.go` substituem o transporte HTTP por respostas locais. O simulador usa valores fictícios e jamais deve ser exposto à rede. A simulação não confirma a autorização real do provedor ou a transmissão física.

## Compilar

O script usa Linux com Go 1.25 ou superior, g++ com C++17 e Zig 0.14.1 disponíveis no PATH. A compilação de distribuição foi feita com Go 1.26.4. Execute dentro de src.

```sh
sh build.sh
go test -buildvcs=false -race ./...
```

A DLL e o auxiliar ficam em `../plugin/rabello-multistream/bin/64bit/`. As entradas do OBS são resolvidas em tempo de execução. A compilação cruzada não requer o SDK do Windows nem bibliotecas de importação do OBS. O script roda testes em Linux e o vet para Windows. O teste de corrida exige CGO no Linux. A versão Linux contém apenas substitutos para os recursos específicos do Windows e serve para testes.

## Teste opcional do painel

Use um ambiente isolado com a porta local 18376 livre, Python, Playwright e Chromium. O simulador usa código fixo e servidores fictícios. Não use dados reais, não rode o teste junto com o plugin e não distribua o simulador como programa de produção.

```sh
set -e
tmpdir=$(mktemp -d)
go test -c -buildvcs=false -o "$tmpdir/simulador"
RABELLO_SIM=1 "$tmpdir/simulador" -test.run=TestSimulator -test.timeout=100s &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
sleep 1
CHROME=/usr/bin/chromium SCREENSHOTS="$tmpdir" python3 testes/painel.py
```

## Componentes

- `native/plugin.cpp` carrega a API do OBS, cria os comandos de menu e inicia o processo auxiliar por pipes locais. `obsabi.hpp` contém as declarações públicas usadas. Compare as assinaturas e os valores do enum de eventos ao atualizar a versão alvo.
- `native/engine.hpp` coordena a saída principal e as conexões RTMP/RTMPS adicionais com vídeo H.264 compartilhado e áudio AAC da primeira faixa. Um envio que falha não cancela os demais.
- `main.go`, `model.go` e `platform_windows.go` implementam a API em loopback, pareamento, autorização local, revisão antes de iniciar e armazenamento por usuário via DPAPI. `web/` é incorporado ao auxiliar durante o build.
- `restream.go` implementa autorização OAuth 2.0 para o aplicativo pessoal do operador, sincronização de canais e seleção de rascunhos já existentes. O aplicativo não armazena credenciais de desenvolvedor do distribuidor nem recria a autenticação privada das plataformas.
- `app_test.go` e `testes/` usam dados sintéticos. Os testes não validam a execução da DLL em um OBS real, a proteção DPAPI, a instalação, os provedores de login reais ou a ingestão de mídia.

## Verificação em Windows

1. Em um perfil descartável do OBS, use uma cena sintética sem microfone ou captura de tela. Confirme os dois itens do menu e adicione o painel. Pareie e reinicie o OBS.
2. Para testar o transporte em ambiente controlado, use dois receptores RTMP locais de teste, com chaves descartáveis. Cadastre um sob cada rótulo de plataforma. Verifique primeiro cada destino isolado, depois ambos em conjunto. Confirme que Voltar na tela de revisão não abre conexões.
3. Confira o áudio da faixa 1 e vídeo em ambos. Desconecte um receptor e verifique o outro. Interrompa pelo painel e repita com o menu de emergência. Verifique que os receptores deixaram de receber e o auxiliar termina ao fechar o OBS.
4. Valide separadamente a autorização do Restream e um destino privado antes de usar contas de produção. Remova os dados descartáveis.

## Referências

- [OBS Frontend API](https://docs.obsproject.com/reference-frontend-api)
- [OBS Output API](https://docs.obsproject.com/reference-outputs)
- [Código público do OBS](https://github.com/obsproject/obs-studio)
- [Aplicativos do Restream](https://developers.restream.io/guide/getting-started)
- [Consulta dos próximos eventos](https://developers.restream.io/events/upcoming-events)
- [Acesso do TikTok via Restream](https://support.restream.io/en/articles/6721574-stream-to-tiktok)

