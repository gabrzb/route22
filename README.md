# SSH Client

Cliente SSH e SFTP para terminal, escrito em Go com Bubble Tea, Bubbles e Lip Gloss. A barra lateral lista as sessões SSH. Cada sessão aberta mantém a própria pasta remota. O painel Local mostra a pasta do computador usada para navegar e transferir arquivos.

## Executar

Requer Go 1.26 ou superior e um terminal interativo no macOS ou Linux.

```sh
go run ./cmd/ssh-client
```

Para gerar um binário local, use `go build -o ssh-client ./cmd/ssh-client`.

## Conexões e arquivos

| Atalho | Ação |
| --- | --- |
| `n` | Criar conexão |
| `p` | Abrir servidores salvos. Use `Enter` para carregar um perfil ou `Delete` para esquecê-lo |
| `Tab` / `Shift+Tab` | Mover o foco entre Conexões, Local e Remoto |
| `1` / `2` / `3` | Focar Conexões, Local ou Remoto |
| `[` / `]` | Selecionar a sessão anterior ou a próxima |
| `F5` | Enviar o arquivo selecionado no painel Local ou baixar o selecionado no Remoto |
| `s` | Abrir o shell da conexão ativa. Use `exit` para voltar ao navegador SFTP |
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

Na barra lateral, `●` indica uma sessão conectada, `◌` indica conexão em andamento e `○` indica sessão desconectada. Use `↑` e `↓` ou clique para selecionar uma sessão. Pressione `Enter` para reconectar uma aba inativa e `Delete` para remover uma aba. Nos painéis de arquivos, o mouse seleciona itens e a roda percorre a lista.

O download sugere a pasta aberta no painel Local e permite editar o destino antes de confirmar. O envio usa o nome do arquivo local na pasta aberta no painel Remoto. As transferências são de arquivos individuais e preservam destinos existentes. A prévia exibe até 64 KiB de texto. A exclusão exige confirmação e só remove pastas vazias.

## Autenticação e preferências

- **Chave privada**. Preencha o caminho e, se a chave for criptografada, informe a passphrase.
- **Senha**. Deixe o campo de chave vazio e informe a senha SSH.
- **Agente SSH**. Deixe os dois campos vazios para usar as chaves do agente indicado por `SSH_AUTH_SOCK`.

O servidor precisa constar em `~/.ssh/known_hosts` ou em `/etc/ssh/ssh_known_hosts`. Para uma primeira conexão, confirme a impressão digital por um canal confiável, como o console do provedor ou o administrador, antes de registrar a chave no OpenSSH. O cliente recusa chaves desconhecidas, alteradas ou revogadas.

A primeira abertura usa as cores do terminal. Um tema escolhido com `t` é lembrado nas próximas execuções.

O arquivo `ssh-client/settings.sqlite` fica no diretório de configuração do usuário (`os.UserConfigDir`). Ele armazena o tema e os dados dos servidores autenticados (host, porta, usuário e caminho de chave). Senhas, passphrases e conteúdo das chaves privadas ficam fora do banco.

## Estrutura e validação

- `cmd/ssh-client` inicia a aplicação.
- `internal/tui` contém as abas, os formulários e a interface.
- `internal/remote` cuida do transporte SSH, do shell e das transferências.
- `internal/sftp` implementa as operações SFTP v3 usadas pelo navegador.
- `internal/settings` persiste perfis e preferências no SQLite.

```sh
go test ./...
go vet ./...
```

O teste de integração SFTP usa o `sftp-server` do OpenSSH, quando disponível. A listagem tem limite de 20 mil entradas por pasta. Cada transferência tem um prazo de dez minutos, e uma interrupção de rede pode deixar um arquivo temporário oculto no servidor.

## Git local

O histórico local está no diretório `.git-data`. Na raiz do projeto, use `git --git-dir=.git-data --work-tree=. status` e `git --git-dir=.git-data --work-tree=. log --oneline`.
