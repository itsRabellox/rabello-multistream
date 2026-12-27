# Rabello Multistream

Escolha os canais da sua live em um painel do OBS Studio. O Rabello permite transmitir a mesma cena para Twitch, TikTok, Kick e YouTube, com uma etapa de revisão antes de iniciar os envios.

**Versão 0.2.0 experimental** · Windows x64 · OBS Studio 31 ou posterior · Interface em português

[**Baixar o plugin para Windows**](./Rabello-Multistream-0.2.0-Windows-x64.zip) · [Verificar SHA-256](./SHA256SUMS.txt) · [Compilar e testar](src/README.md)

<p align="center">
  <img src="docs/painel.png" width="330" alt="Painel do Rabello com a Twitch e o TikTok selecionados">
  <img src="docs/revisao.png" width="330" alt="Janela de revisão com o nome dos dois canais, um botão para transmitir e outro para voltar">
</p>

As imagens mostram o simulador com dados fictícios. Ele não enviou vídeo para as plataformas.

## Instalar ou atualizar

1. Abra o [arquivo ZIP para Windows](./Rabello-Multistream-0.2.0-Windows-x64.zip) e selecione **Download raw file** no GitHub. Extraia o pacote inteiro, abra a pasta `RabelloMultistream` e feche o OBS.
2. Para uma instalação nova, execute **Instalar.cmd**. Se você já usa a versão 0.1.0, execute **Atualizar.cmd** para manter as conexões e o painel.
3. Na primeira instalação, abra o OBS e vá a **Ferramentas → Rabello Multistream • Parear painel**. Anote o código e copie o endereço.
4. Em **Painéis → Painéis personalizáveis com URL**, crie o painel **Rabello Multistream** com o endereço `http://127.0.0.1:18376/`. Clique em **Aplicar** e digite o código no painel. Ele vale por três minutos.
5. Clique em **Contas**, configure seus canais e marque os destinos. Clique em **Revisar live**. Para testar a seleção sem transmitir, clique em **Voltar**.

O guia ilustrado **INICIO.html** e o desinstalador estão dentro do ZIP. O pacote inclui o código-fonte e binários sem assinatura digital. A opção **Code → Download ZIP** do GitHub baixa o repositório completo, com o instalador compactado dentro de `./`.

## Conectar os canais

| Plataforma | Opções de conexão |
| --- | --- |
| Twitch | Perfil principal do OBS, chave do canal ou importação pelo login da Twitch |
| TikTok | URL e chave do LIVE Center. O login opcional importa o nome do perfil e a permissão de transmissão continua dependendo do TikTok |
| Kick | URL e chave do painel do criador ou importação pela conta da Kick |
| YouTube | Perfil principal do OBS, chave do Studio ou seleção de uma transmissão reutilizável pelo Google |
| Restream | Integração opcional em **Contas**, com aplicativo pessoal e rascunho Encoder RTMP para a combinação escolhida |

A importação pelo navegador exige um aplicativo cadastrado no respectivo provedor. É possível usar chaves oficiais sem cadastrar um aplicativo. Uma única conexão por plataforma pode ficar selecionada de cada vez.

## Durante a live

- Confirme a cena do programa, o áudio e a privacidade nas plataformas antes de clicar em **Iniciar transmissão** no Rabello.
- As saídas adicionais compartilham vídeo H.264 e áudio AAC da faixa 1. Cada conexão direta consome upload. O perfil principal do OBS usa o próprio codificador.
- **Enviando** indica o estado da saída local. Confira a publicação em cada plataforma. A queda de uma conexão pode deixar as outras ativas.
- Para parar todos os envios do Rabello, use **Encerrar saídas** no painel ou **Ferramentas → Rabello Multistream • Encerrar saídas**. O botão padrão do OBS controla apenas o perfil principal.

## Desenvolvimento e privacidade

O módulo nativo usa C++ e a API do OBS. O auxiliar em Go atende o painel apenas no endereço de loopback. O perfil local usa a proteção de dados do Windows para o usuário atual. Nunca publique chaves de transmissão, códigos de pareamento, segredos de aplicativos ou o arquivo `perfil.dat`.

Os testes com dados fictícios cobrem o painel, as importações, a seleção de destinos, o encerramento e a compatibilidade de perfis. A validação de transmissões reais no Windows continua pendente. Veja as [instruções de desenvolvimento](src/README.md) e o [histórico de versões](CHANGELOG.md).

Projeto independente. Licença [GPL-2.0 ou posterior](LICENSE.txt). O auxiliar inclui o runtime do Go sob [licença própria](GO-LICENSE.txt).
