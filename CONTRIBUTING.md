# Contributing

Thank you for wanting to help out.

If you have a small fix, it can go straight to a pull request. For anything larger, please open an issue first so we can agree on it before you spend time on the code.

New features always start with [an issue](https://github.com/zabriskije/sysdeck/issues/new?template=proposal.yml), even small ones, and each feature gets its own. Wait for the `accepted` label before you write the code.

## Report a bug

Open an issue with the [Bug form](https://github.com/zabriskije/sysdeck/issues/new?template=bug.yml). For a vulnerability, follow [SECURITY.md](SECURITY.md) instead.

## Set up

You need Go (the version in `go.mod`), Node 24 or later, pnpm, `just` and `golangci-lint`. With Nix, `nix develop` gives you all of them.

```sh
just install
just dev
```

Open <http://localhost:5173>. Away from Linux the app shows sample data. To change how you sign in while developing, copy `.env.example` to `.env`.

`just` lists every other command. How the code is laid out, and the rules it follows, are in [AGENTS.md](AGENTS.md).

## Test your change

Add a test for what you change: [AGENTS.md](AGENTS.md) says which kind goes where. Then run what your change needs:

| If you changed | Run |
|---|---|
| Anything | `just check` and `just test` |
| The interface | `just test-e2e` |
| The NixOS module, or how the app talks to the system | `just test-vm` |
| An option of the NixOS module | `just options` |
| A dependency | `just licenses` and `just deps-hash` |

- `just test-e2e` needs its browsers: `cd web && pnpm exec playwright install chromium webkit`.
- `just test-vm` and `just deps-hash` need Linux with Nix, `just options` only Nix. From another system, add an SSH host: `just test-vm <host>`.

## Open a pull request

1. Work on a branch, and open the pull request to `main`.
2. Keep each pull request to one fix or one feature.
3. Write commit messages as [Conventional Commits](https://www.conventionalcommits.org).

By contributing, you agree that your work is released under the project's license, [AGPL-3.0](LICENSE.md).
