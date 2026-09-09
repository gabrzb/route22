# SSH Client

Cliente SSH e SFTP para terminal, escrito em Go com Bubble Tea, Bubbles e Lip Gloss. Cada aba mantém uma conexão independente e lembra a pasta que estava aberta.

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
| `Tab` / `Shift+Tab` | Alternar a conexão ativa |
| `s` | Abrir o shell da conexão ativa. Use `exit` para voltar ao navegador SFTP |
| `x` | Desconectar a aba ativa |
| `↑` / `↓` | Selecionar um item |
| `Enter` | Abrir pasta ou pré-visualizar texto UTF-8 |
| `←` / `Backspace` | Subir para a pasta pai |
| `g` / `r` | Ir para outra pasta / atualizar a lista |
| `m` | Criar pasta |
| `d` / `u` | Baixar / enviar arquivo |
| `F2` / `Delete` | Renomear / excluir item |
| `t` | Alternar entre Oceano, Âmbar e Claro |
| `?` / `q` | Ver atalhos / sair |

O download pede o caminho local completo, incluindo o nome do arquivo. Os envios usam o nome do arquivo local na pasta remota atual. As transferências são de arquivos individuais e preservam destinos existentes. A prévia exibe até 64 KiB de texto. A exclusão exige confirmação e só remove pastas vazias.

## Autenticação e preferências

- **Chave privada**. Preencha o caminho e, se a chave for criptografada, informe a passphrase.
- **Senha**. Deixe o campo de chave vazio e informe a senha SSH.
- **Agente SSH**. Deixe os dois campos vazios para usar as chaves do agente indicado por `SSH_AUTH_SOCK`.

O servidor precisa constar em `~/.ssh/known_hosts` ou em `/etc/ssh/ssh_known_hosts`. Para uma primeira conexão, confirme a impressão digital por um canal confiável, como o console do provedor ou o administrador, antes de registrar a chave no OpenSSH. O cliente recusa chaves desconhecidas, alteradas ou revogadas.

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
