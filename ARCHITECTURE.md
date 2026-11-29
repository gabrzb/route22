# Arquitetura do Route22

O Route22 é um cliente SSH e SFTP de terminal escrito em Go. Este documento explica como o código está dividido, como os dados circulam e quais regras mantêm essa divisão. O que o aplicativo faz para o usuário está no [README](README.md) e no [guia](docs/GUIDE.md).

## Visão geral

```mermaid
graph TD
    cmd[cmd/route22] --> tui
    cmd --> settings
    cmd --> keychain
    cmd --> profile

    tui[internal/tui] --> remote
    tui --> localfs
    tui --> settings
    tui --> profile[internal/profile]
    tui --> lockpass[internal/lockpass]
    tui --> terminal
    tui --> components[tui/components]
    tui --> form[tui/form]
    tui --> theme[tui/theme]
    tui --> shellkeys[tui/shellkeys]
    tui --> filelist[tui/filelist]

    components --> form
    components --> theme
    components --> filelist
    form --> theme

    remote[internal/remote] --> sftp[internal/sftp]
    remote --> localfs[internal/localfs]
    filelist --> sftp
    filelist --> profile
    profile --> remote
    profile --> settings
```

As setas indicam importações. O grafo não tem ciclos, e os pacotes de baixo não conhecem os de cima: `sftp`, `localfs`, `terminal`, `settings`, `keychain` e `lockpass` não importam nada do projeto.

## Pacotes

| Pacote | Responsabilidade | Não faz |
| --- | --- | --- |
| `cmd/route22` | Lê a linha de comando (`--version`, `--help`), confere se há um terminal interativo, abre o `settings` e inicia o programa Bubble Tea. | Não tem lógica de aplicação. |
| `internal/tui` | Guarda o estado do aplicativo (`Model`) e as abas, trata teclado e mouse, decide o que cada tela mostra e dispara o trabalho em segundo plano. | Não desenha componentes nem fala SSH diretamente. |
| `internal/tui/components` | Desenha painéis, barra lateral, painéis de arquivos, diálogos, rodapé, toasts e animação de abertura. Recebe dados simples e a paleta e devolve texto ou camadas Lip Gloss. | Nunca importa `internal/tui` e não guarda estado. |
| `internal/tui/form` | Estado e teclado dos formulários e confirmações: campos, checkbox, botões, foco e envio. | Não desenha; `components.FormBody` e `components.Dialog` fazem isso. |
| `internal/tui/theme` | Tokens de cor, temas embutidos, leitura e escrita dos temas TOML do usuário e o cálculo de contraste. | Não sabe nada da tela. |
| `internal/tui/shellkeys` | Converte uma tecla do Bubble Tea na sequência de bytes que o terminal remoto espera. | |
| `internal/tui/filelist` | Filtra e ordena as listagens dos painéis de arquivos e formata tamanho, data e permissões das colunas. | |
| `internal/remote` | Transporte SSH: resolve `~/.ssh/config`, verifica a chave do servidor, autentica, atravessa `ProxyJump`, abre shells, túneis e o canal SFTP, faz download e upload. | Não acessa arquivos locais por conta própria; usa `localfs`. |
| `internal/sftp` | Cliente mínimo de SFTP v3: só as operações que o navegador usa, com leituras e escritas em paralelo. | Não é seguro para uso concorrente: quem chama serializa as operações. |
| `internal/localfs` | Acesso a arquivos locais: listar pastas, abrir somente arquivos regulares, prévia de texto, expansão de `~` e o comando do editor local (`$VISUAL`, `$EDITOR` ou o do sistema). | |
| `internal/terminal` | Emulador de terminal: interpreta a saída do shell remoto numa grade de células e guarda até mil linhas de histórico. | Não repassa sequências de controle ao terminal real. |
| `internal/profile` | Confere e normaliza um `settings.Profile` (host, porta, túneis, variáveis e comando inicial) para o formulário e o `route22 import`, nomeia o perfil por `user@host:porta` e faz a busca dos servidores salvos, sem diferenciar maiúsculas nem acentos. | Não salva nada; quem chama usa o `settings`. |
| `internal/settings` | Persistência em SQLite: abas, perfis salvos e o tema escolhido. | Nunca guarda senhas. |
| `internal/lockpass` | Gera e confere o hash Argon2id da senha de bloqueio. | Não guarda o hash; o `tui` salva no `settings`. |
| `internal/keychain` | Senhas e passphrases no cofre do sistema: Keychain no macOS, `secret-tool` no Linux e Credential Manager no Windows. | |
| `tools/thirdparty` | Gera `THIRD_PARTY_LICENSES` com a licença de cada módulo que entra no binário. | Não faz parte do binário. |

## Conceitos centrais

- **Perfil** (`settings.Profile`): alias, host, porta, usuário e caminho da chave. Porta e usuário vazios são preenchidos pelo `~/.ssh/config` ou pelos padrões no momento da conexão, então o perfil acompanha mudanças posteriores na configuração.
- **Aba** (`tui.tab`): a sessão como aparece na interface. Existe mesmo desconectada e é persistida como `settings.Session`.
- **Conexão** (`remote.Connection`): o transporte SSH de uma aba conectada. Os terminais (até nove), o canal SFTP e os túneis usam o mesmo transporte. Fechar um deles não fecha os outros; desconectar a aba fecha todos.

## Fluxo de eventos

O `internal/tui` segue a arquitetura do Bubble Tea, derivada de Elm:

1. `Update` recebe uma mensagem (tecla, clique, redimensionamento ou o resultado de um trabalho) e altera o `Model`.
2. Trabalho demorado, como conectar, listar uma pasta, transferir ou ler o shell, é devolvido como um `tea.Cmd`. A função roda fora do laço de eventos e devolve uma mensagem com o resultado.
3. `View` transforma o `Model` em texto. Ela só lê o estado e entrega os dados aos `components`.

Regras que mantêm isso correto:

- **Só o `Update` altera o `Model`.** Um `tea.Cmd` captura em variáveis locais o que vai usar (a conexão, o caminho, o número da geração) e não toca no `Model`.
- **Gerações descartam respostas antigas.** Cada tentativa de conexão recebe um número novo (`tab.generation`), que volta a 0 ao desconectar. Toda mensagem de resultado carrega esse número, e `Model.find` só devolve a aba se ele ainda for o atual. Assim, uma resposta atrasada de uma conexão já encerrada não reativa a aba.
- **Contextos encerram o trabalho.** Cada conexão tem um `context` próprio (`tab.ctx`), cancelado ao desconectar, que fecha o socket, os shells e os túneis.
- **Reconexão automática.** Uma conexão que cai sozinha guarda o que tinha aberto (`restoreState`) e tenta de novo com espera crescente (`reconnect.go`). Qualquer ação do usuário na aba cancela as tentativas, porque `connect` e `disconnect` zeram `tab.reconnect`.
- **Uma operação SFTP por vez.** `tab.busy` bloqueia novas operações enquanto outra roda. As transferências entram numa fila de até cinco (`tab.queue`) e rodam em ordem.
- **Mensagens entre goroutines passam por canais.** As perguntas de login interativo (código de segundo fator, por exemplo) vão de `remote.Dial` para a interface pelo canal de `authPrompt`, e a resposta volta por outro canal.

### Sobreposições

Ajuda, formulário, snippets, prévia, editor de tema, gerenciador de temas, perfis salvos e `known_hosts` são sobreposições (`overlay.go`). As três listas com busca desenham com `components.SearchList` e criam o campo com `newSearch`. A tela de bloqueio fica acima de tudo: enquanto `Model.locked` está ligado, `View` e as entradas de teclado e mouse não chegam ao resto. A ordem entre elas é definida num único lugar, `overlayOrder`. A sobreposição do topo recebe o teclado. O formulário aparece como diálogo por cima do painel; as demais ocupam o painel principal.

## Conexão SSH

`remote.Dial` executa estas etapas:

1. **Resolver o destino** (`resolve.go`, `sshconfig.go`): o que o usuário digitou tem prioridade, depois vem o `~/.ssh/config` (`Host`, `Include`, `HostName`, `User`, `Port`, `IdentityFile`, `ProxyJump`) e por fim os padrões do OpenSSH.
2. **Verificar o servidor** (`knownhosts.go`): consulta os `known_hosts` do usuário e do sistema. Um servidor desconhecido gera `UnknownHostError`, e a interface pede confirmação antes de gravar a chave. Uma chave diferente da salva é sempre recusada.
3. **Autenticar** (`client.go`, `interactive.go`): chave informada, senha, agente SSH e chaves padrão, além de perguntas `keyboard-interactive`. Os erros `ErrPasswordRequired`, `ErrPassphraseRequired` e `ErrSecretRejected` fazem a interface pedir o segredo.
4. **Chegar ao servidor**: direto, por `ProxyCommand` (`proxycommand.go`, com o shell do sistema) ou por saltos (`dialJumps`), em que cada `ProxyJump` é resolvido e verificado como qualquer servidor.
5. **Abrir o SFTP**, exceto quando a conexão serve só para um túnel. Se o servidor não oferecer SFTP, o SSH continua utilizável.
6. **Manter viva**: um keepalive a cada `ServerAliveInterval` fecha a conexão que para de responder, o que dispara a reconexão.

O `~/.ssh/config` é lido em `sshconfig.go`: cada linha vira uma entrada do bloco `Host` ou `Match` em que aparece, e `lookupFor` aplica as entradas que valem num `matchContext`. Como no OpenSSH, `resolveTarget` consulta duas vezes: a segunda já com o `HostName` e o `User` conhecidos.

As senhas e passphrases digitadas vão para o `keychain` só depois de uma conexão bem-sucedida e só se o usuário marcar **Save password**. Uma senha salva que o servidor recusa é apagada.

## Dados persistidos

| Onde | O quê |
| --- | --- |
| `<config>/route22/settings.sqlite` | Tabelas `settings` (tema escolhido), `profiles` (servidores salvos) e `sessions` (abas). Somente metadados. |
| `<config>/route22/themes/*.toml` | Temas criados pelo usuário. |
| `<config>/route22/logs/*.log` | Logs de terminal, em texto puro, gravados com `Ctrl+]` `l`. |
| Tabela `snippets` e chaves da tabela `settings` | Comandos salvos, preferências e o hash Argon2id da senha de bloqueio. |
| Cofre do sistema, serviço `Route22` | Senhas e passphrases, com o nome `user@host:port`. |
| `~/.ssh/known_hosts` | Chaves de servidores que o usuário confirmou. |

`<config>` é o `os.UserConfigDir()`. A migração da pasta antiga `ssh-client/`, da coluna `alias` e dos nomes de tema em português existe para não perder dados de instalações anteriores. Não remova esse código sem uma versão de transição.

## Limites deliberados

- Listagens de pasta param em 20 mil entradas, tanto locais quanto remotas.
- A prévia mostra no máximo 64 KiB de texto UTF-8.
- Uma resposta SFTP que demora mais de 30 segundos fecha só o canal SFTP. O SSH, os terminais e o túnel continuam funcionando.
- Abrir um shell ou um canal SFTP tem limite de 15 segundos.
- Uma transferência de pasta para em 100 mil entradas; o histórico do terminal fica entre 100 e 100 mil linhas.
- `Match exec` e outros critérios que o Route22 não avalia fazem o bloco não valer.

## Dependências

| Módulo | Uso |
| --- | --- |
| `charm.land/bubbletea`, `bubbles`, `lipgloss` | Laço de eventos, campos de texto e viewport, layout e estilos. |
| `github.com/charmbracelet/ultraviolet`, `x/ansi` | Grade de células e parser ANSI do emulador de terminal. |
| `github.com/charmbracelet/x/term` | Detecta se a entrada e a saída são um terminal. Já vem com o Bubble Tea. |
| `golang.org/x/crypto/ssh`, `argon2` | Protocolo SSH, `known_hosts`, agente e o hash da senha de bloqueio. |
| `golang.org/x/sys` | Credential Manager e pipe do agente no Windows, flags `O_NONBLOCK` e `O_DIRECTORY` no Unix. |
| `modernc.org/sqlite` | SQLite em Go puro, o que permite binários estáticos sem cgo. É a dependência mais pesada; trocá-la por um arquivo JSON exigiria migrar os bancos existentes. |
| `github.com/BurntSushi/toml` | Leitura dos temas do usuário. |

O SFTP não usa biblioteca externa: `internal/sftp` implementa só o subconjunto de SFTP v3 que o navegador usa, com o timeout de resposta descrito acima.

## Como estender

- **Nova ação na interface**: trate a tecla em `input.go` (ou no `*Key` da tela), faça o trabalho num `tea.Cmd` que devolva uma mensagem com `id` igual à geração da aba, e trate essa mensagem em `Model.update`.
- **Novo elemento visual**: crie a função em `components` recebendo `theme.Palette` e dados simples. O `tui` monta esses dados.
- **Nova cor**: acrescente um `theme.Token` em `tokens.go`, depois do token pai e junto dos outros do mesmo grupo, e o campo correspondente em `Palette`.
- **Nova operação SFTP**: implemente em `internal/sftp` e exponha pela `remote.Connection` só se precisar combinar várias chamadas.

## Verificação

```sh
gofmt -l .
go vet ./...
go test ./...
go run ./tools/thirdparty   # depois de mudar dependências
```

O CI (`.github/workflows/ci.yml`) roda esses passos em Linux, Windows e macOS.
