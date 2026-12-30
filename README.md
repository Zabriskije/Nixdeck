# Sysdeck

A web app to see and run the containers your NixOS configuration declares.

Sysdeck works with `virtualisation.oci-containers`, on Docker or Podman. Your Nix files stay the source of truth: the app starts, stops and restarts the systemd services NixOS makes from them, and can edit the files for you.

> [!NOTE]
> Sysdeck is in early development. Expect options to change without notice and breaking changes.

## What it does

- **Containers**: their state, health, ports, live logs, networks and uptime, with start, stop and restart.
- **Usage**: CPU, memory, disk and network, for the machine and for each container, over the last hour.
- **Stack editor**: edit the containers' Nix files in the browser and rebuild the system. It also converts Docker Compose files and `docker run` commands to Nix.
- **Images**: find and install updates, and delete unused images, by hand or once a day.
- **Alerts**: get a message on your preferred channel thanks to [Shoutrrr](https://github.com/nicholas-fedor/shoutrrr).

To look around with sample data, on Linux or macOS with Nix:

```sh
nix run github:zabriskije/sysdeck -- -demo
```

Then open <http://127.0.0.1:9898>. The code to choose a password is in the terminal.

## Install

You need NixOS with flakes. Add Sysdeck to your flake:

```nix
{
  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    sysdeck.url = "github:zabriskije/sysdeck";
  };

  outputs = { nixpkgs, sysdeck, ... }: {
    nixosConfigurations.my-server = nixpkgs.lib.nixosSystem {
      modules = [
        ./configuration.nix
        sysdeck.nixosModules.default
        { services.sysdeck.enable = true; }
      ];
    };
  };
}
```

Rebuild, then open <http://127.0.0.1:9898> on that machine. On the first visit you choose a password, with the one-time code from the log:

```sh
journalctl -u sysdeck
```

Only `enable` is required. Every other option is in [OPTIONS.md](OPTIONS.md).

### Reach it from other machines

Sysdeck listens only on the machine itself by default, and speaks plain HTTP. The safest way to reach it from elsewhere is a reverse proxy with HTTPS or a VPN.

On a network you trust, you can open it directly:

```nix
services.sysdeck = {
  listen = "0.0.0.0:9898";
  openFirewall = true;
};
```

### Sign in

| `services.sysdeck.auth` | How you sign in |
|---|---|
| `"password"` (default) | With a password chosen in the browser, or set with `passwordHashFile`. `sysdeck hash-password` makes the hash. |
| `"proxy"` | Through the proxy in front, such as Authelia or Authentik. |
| `"none"` | No sign-in. Anyone who reaches the app controls your containers. |

### Edit containers in the app

Keep the containers' Nix files in a folder of your flake, one container or group per file, and import it with `sysdeck.lib.stacks`:

```nix
{
  imports = [ (sysdeck.lib.stacks ./stacks) ];

  services.sysdeck = {
    user = "bobbytables"; # the owner of the folder
    flake = "/home/bobbytables"; # where the flake is on the machine
    dataDir = "/home/bobbytables/data"; # where converted containers keep their data, default: "/srv"
  };
}
```

Every `.nix` file in the folder is imported. The file with these lines must be able to see `sysdeck`: write them in `flake.nix`, or pass it with `specialArgs`.

This lets the app, and that user, rebuild the system without a password. Whoever can sign in can therefore change the whole machine.

The app can also convert Docker Compose files and `docker run` commands to Nix. Nix needs full paths, so relative ones are replaced for you, starting from `dataDir`: in a stack named `jellyfin`, `./config` becomes `/home/bobbytables/data/jellyfin/config`.

## Contributing and security

- To report a bug or change the code, see [CONTRIBUTING.md](CONTRIBUTING.md).
- To report a vulnerability, see [SECURITY.md](SECURITY.md). Please do not open a public issue.

## License

[AGPL-3.0](LICENSE.md).
