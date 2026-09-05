# AGENTS.md

Guidance for anyone, human or agent, changing this repository.

## Project

A terminal SSH and SFTP client written in Go. The executable lives in `cmd/`
and everything else in `internal/`, one package per concern.

## Before every commit

```sh
gofmt -l .        # must print nothing
go vet ./...
go test ./...
```

## Conventions

- Commit subjects follow Conventional Commits (`feat:`, `fix:`, `refactor:`,
  `docs:`, `test:`, `chore:`), in the imperative and in lower case.
- Each change gets its own branch, merged into `main` with `--no-ff`.
- Every commit builds and passes the tests on its own.
- Comments explain why, not what. Remove the ones the code already says.
- Tests sit next to the code they cover, in `*_test.go` files.
- Never weaken host key verification or log secrets to make something work.
