# Rabello Multistream 0.2.0

Projeto experimental para OBS Studio 31+ no Windows x64. GPL-2.0-or-later. Leia o INICIO.html na raiz do pacote para configurar e remover o plugin.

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

