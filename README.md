# Route22

Cliente SSH e SFTP para terminal, escrito em Go com Bubble Tea, Bubbles e Lip Gloss. A barra lateral lista as sessões SSH pelo alias, quando definido. Cada sessão abre na própria tela de conexão. Ao abrir o SFTP, os painéis Local e Remoto mostram as pastas disponíveis para navegação e transferência.

## Executar

Requer Go 1.26 ou superior e um terminal interativo no macOS, no Linux ou no Windows. No Windows, use o Windows Terminal ou outro terminal com suporte a sequências VT.

```sh
go run ./cmd/route22
```

Para gerar um binário local, use `go build -o route22 ./cmd/route22` (ou `go build -o route22.exe ./cmd/route22` no Windows). A nave sobe até sair pelo topo da tela. A abertura dura cerca de 2,4 segundos. Use `Esc` para pular a animação.

## Conexões e arquivos

| Atalho | Ação |
| --- | --- |
| `n` | Criar conexão |
| `p` | Abrir servidores salvos. Digite para buscar por alias, host, usuário ou porta, sem diferenciar maiúsculas nem acentos. Use `Enter` para carregar o perfil selecionado, `Delete` para esquecê-lo e `Esc` para limpar a busca ou fechar a lista |
| `Tab` / `Shift+Tab` | Selecionar a próxima sessão ou a anterior |
| `←` / `→` | Mover o foco entre a barra lateral e as ações da sessão |
| `F6` | Alternar o foco na tela de sessão ou entre os painéis do SFTP |
| `1` / `2` / `3` | Focar Conexões, Local ou Remoto |
| `[` / `]` | Selecionar a sessão anterior ou a próxima |
| `F5` | Enviar o arquivo selecionado no painel Local ou baixar o selecionado no Remoto |
| `s` | Abrir ou retomar o shell SSH no painel principal |
| `Ctrl+]` | Voltar à sessão sem encerrar o shell SSH. Use `s` para retomá-lo ou `exit` no shell para encerrá-lo |
| `f` / `Esc` | Abrir o SFTP da sessão ou voltar à tela de sessão |
| `l` | Abrir ou encerrar o túnel TCP na tela da sessão |
| `e` | Editar a configuração da sessão selecionada |
| `Delete` na barra lateral | Excluir a sessão selecionada e seu perfil salvo |
| `x` | Desconectar a sessão selecionada e manter a aba |
| `↑` / `↓` | Selecionar um item |
| `Enter` | Abrir pasta ou pré-visualizar texto UTF-8 |
| `←` / `Backspace` | Subir para a pasta pai |
| `g` / `r` | Ir para outra pasta / atualizar a lista |
| `m` | Criar pasta |
| `d` / `u` | Baixar / enviar arquivo |
| `F2` / `Delete` | Renomear / excluir item |
| `t` | Alternar entre Sem tema, Oceano, Âmbar e Claro |
| `?` / `q` | Ver atalhos / sair |

Na barra lateral, `●` indica uma sessão conectada, `◌` indica conexão em andamento e `○` indica sessão desconectada. Use `↑` e `↓` ou clique para selecionar uma sessão. As abas são restauradas desconectadas ao reabrir o aplicativo. Pressione `Enter` ou selecione **Reconectar** para usar os dados salvos de uma aba inativa. Se necessário, o aplicativo pede apenas a senha ou a passphrase. Em uma aba conectada, `Enter` abre ou retoma o terminal SSH pelo canal já autenticado. Na tela da sessão, pressione `→` para focar as ações, use `↑` e `↓` e pressione `Enter` para executar a ação selecionada. O campo **Alias** é o primeiro na criação e na edição. Alterar apenas o alias mantém a conexão aberta. Alterar host, porta, usuário ou chave encerra a conexão atual ao salvar. Nos painéis de arquivos, o mouse seleciona itens e a roda percorre a lista. Tamanho, data de modificação e permissões octais aparecem em colunas conforme a largura do painel, nessa ordem de prioridade. A data segue o `ls`: hora para os últimos seis meses e ano para datas anteriores. Em painéis estreitos, o tamanho e as permissões do item selecionado aparecem na linha de detalhes. O tamanho de uma pasta corresponde à entrada do diretório informada pelo sistema de arquivos.

O shell usa um PTY remoto dentro da interface e acompanha o redimensionamento do painel. A barra lateral continua disponível enquanto o shell está aberto. O painel interpreta sequências comuns de terminal. Aplicativos remotos de tela cheia podem precisar de recursos adicionais.

O download sugere a pasta aberta no painel Local e permite editar o destino antes de confirmar. O envio usa o nome do arquivo local na pasta aberta no painel Remoto. As transferências são de arquivos individuais e preservam destinos existentes. A prévia exibe até 64 KiB de texto. A exclusão exige confirmação e só remove pastas vazias.

Nos diálogos de confirmação, **Não** começa selecionado. Use `←`, `→` ou `Tab` para escolher um botão e `Enter` para executar a opção. Também é possível clicar nos botões ou pressionar `Esc` para cancelar.

Os formulários também abrem sobre a tela atual. Use `Tab` e `Shift+Tab` para navegar entre campos e botões. As setas `↑` e `↓` mudam de campo, e `↓` no último campo leva ao botão de envio. `←` e `→` alternam entre os botões quando um deles está em foco. **Cancelar** e **Não** aparecem em vermelho em todos os temas. `Enter` aciona o botão em foco ou envia o formulário quando o foco está em um campo. Botões e campos também aceitam cliques: clicar num campo leva o foco até ele, e clicar em **Salvar senha** marca ou desmarca a opção. `Esc` cancela.

## Túnel TCP local

Selecione uma sessão já salva e escolha **Abrir túnel TCP** ou pressione `l`. Para reproduzir o encaminhamento `ssh -N -L 3030:127.0.0.1:3030`, preencha **Porta local** com `3030`, **Host de destino** com `127.0.0.1` e **Porta de destino** com `3030`. O Route22 usa o host, a porta SSH e a autenticação da sessão selecionada. Se a sessão estiver conectada, o túnel usa a conexão existente. O encaminhamento usa uma porta TCP local acessível em `127.0.0.1`, e o host de destino é interpretado pelo servidor SSH.

O indicador `⇢` na barra lateral mostra que a porta está ativa. A tela da sessão mostra o endereço local e o destino. Use **Encerrar túnel TCP** ou pressione `l` novamente para parar o encaminhamento e liberar a porta enquanto mantém a sessão SSH. Cada sessão pode ter um túnel ativo. Os túneis são encerrados quando a conexão cai, a sessão é desconectada ou o aplicativo é fechado.

## Autenticação e preferências

- **Chave privada**. Preencha o caminho e, se a chave for criptografada, informe a passphrase.
- **Senha**. Deixe o campo de chave vazio e informe a senha SSH.
- **Agente SSH**. Deixe os dois campos vazios para usar as chaves do agente indicado por `SSH_AUTH_SOCK`. No Windows, sem essa variável, o aplicativo usa o agente do OpenSSH do sistema (serviço `ssh-agent`, pipe `\\.\pipe\openssh-ssh-agent`).

O servidor precisa constar em `~/.ssh/known_hosts` ou em `/etc/ssh/ssh_known_hosts` (`%ProgramData%\ssh\ssh_known_hosts` no Windows). Para uma primeira conexão, confirme a impressão digital por um canal confiável, como o console do provedor ou o administrador, antes de registrar a chave no OpenSSH. O cliente recusa chaves desconhecidas, alteradas ou revogadas.

A aplicação preserva o fundo do terminal em todos os temas. Os temas aplicam cores ao texto, às bordas e aos indicadores. Uma borda mais destacada identifica o painel com foco, e o indicador de atividade só anima durante operações em andamento. O rodapé centraliza os atalhos da área com foco. Avisos e erros aparecem no canto inferior direito do painel principal e somem após três segundos, exceto enquanto uma operação está em andamento. Use `?` para abrir a ajuda completa ou `F1` enquanto edita um formulário. Ao trocar de tema com `t`, o nome do tema aparece num aviso, e a escolha é lembrada nas próximas execuções.

O arquivo `ssh-client/settings.sqlite` fica no diretório de configuração do usuário (`os.UserConfigDir`). Ele armazena o tema, as abas de sessão e os perfis salvos com alias, host, porta, usuário e caminho da chave. Na primeira abertura após a atualização, os servidores já salvos aparecem como abas inativas. Senhas, passphrases e conteúdo das chaves privadas ficam fora do banco. Com **Salvar senha** marcado, que é o padrão, a senha ou passphrase digitada vai para o chaveiro do sistema depois que a conexão dá certo. Ao desmarcar, a senha salva desse servidor é apagada. O chaveiro fica sob o serviço `Route22`: o Keychain no macOS, o Secret Service no Linux, via `secret-tool`, ou o Gerenciador de Credenciais no Windows, com entradas `Route22:usuário@host:porta`. Use `Espaço` para marcar ou desmarcar a opção. O aplicativo só volta a pedi-la quando o servidor ou a chave recusa a senha salva, que então é apagada. Esquecer o servidor, excluir a sessão ou mudar host, porta ou usuário também apaga a senha salva. Sem `secret-tool` no Linux, o aplicativo pede a senha a cada conexão.

## Estrutura e validação

- `cmd/route22` inicia a aplicação.
- `internal/tui` contém as abas, os formulários e a interface.
  - `internal/tui/theme` define os temas e os estilos derivados deles.
  - `internal/tui/shellkeys` converte as teclas nas sequências enviadas ao terminal remoto.
  - `internal/tui/filelist` formata tamanho, data e permissões nas colunas dos painéis de arquivos.
  - `internal/tui/form` guarda o estado e o teclado dos formulários e das confirmações. O desenho deles fica em `internal/tui`.
- `internal/remote` cuida do transporte SSH, do shell e das transferências.
- `internal/sftp` implementa as operações SFTP v3 usadas pelo navegador.
- `internal/settings` persiste perfis e preferências no SQLite.
- `internal/keychain` guarda senhas e passphrases no chaveiro do sistema.

```sh
go test ./...
go vet ./...
```

O teste de integração SFTP usa o `sftp-server` do OpenSSH, quando disponível. A listagem tem limite de 20 mil entradas por pasta. Se o servidor SFTP passar 30 segundos sem responder, só o canal SFTP é encerrado. A conexão SSH, o shell e os túneis continuam, e o SFTP pode ser aberto de novo na tela da sessão. Uma interrupção de rede pode deixar um arquivo temporário oculto no servidor.

O workflow `.github/workflows/ci.yml` roda `go vet`, o build e os testes no Linux, no Windows e no macOS a cada push na `main` e em pull requests. No Linux, ele também confere o `gofmt` e se o `go.mod` e o `go.sum` estão organizados.
