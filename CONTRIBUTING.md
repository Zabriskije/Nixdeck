# Contributing

Thank you for helping. For anything larger than a small fix, please open an issue first, so we can agree on it before you spend time on the code.

## Report a bug

Open an issue with:

- what you did, what you expected and what happened
- the version, from Settings, About
- the log, from `journalctl -u sysdeck`, with anything private removed

For a vulnerability, follow [SECURITY.md](SECURITY.md) instead.

## Set up

You need Go (the version in `go.mod`), Node 24 or later, pnpm, `just` and `golangci-lint`. With Nix, `nix develop` gives you all of them.

```sh
just install
just dev
```

Open <http://localhost:5173>. Away from Linux the app shows sample data. To change how you sign in while developing, copy `.env.example` to `.env`.

`just` lists every other command. How the code is laid out, and the rules it follows, are in [AGENTS.md](AGENTS.md).

## Open a pull request

1. Work on a branch, and open the pull request to `main`.
2. Add a test for what you change. AGENTS.md says which kind goes where.
3. Before each commit, run `just check` and `just test`.
4. If you changed a dependency, run `just licenses`. If `go.mod` or `web/pnpm-lock.yaml` changed, also run `just deps-hash`, which needs Linux with Nix.
5. Write commit messages as [Conventional Commits](https://www.conventionalcommits.org), such as `fix: keep the log open after a restart`.

The browser and NixOS tests take longer, so you can leave them to the pull request, where everything runs.

By contributing, you agree that your work is released under the project's license, [AGPL-3.0](LICENSE.md).
