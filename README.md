<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/nixdeck-logo-light.svg">
    <img src=".github/assets/nixdeck-logo-dark.svg" alt="Nixdeck logo" width="152">
  </picture>
</h1>
<p align="center">
  Manage your NixOS containers on the web, as Satan intended.<br />
  <a href="#what-it-does">What?</a>
  ·
  <a href="#install">How?</a>
  ·
  <a href="#why">Why?</a><br /><br />
</p>

I know the feeling. "Fuck it, Imma do it the Nix way"... and then realize you miss the things Nix is best at avoiding: moving fast, breaking configurations, being ephemeral.

Fear no more, brothers, sisters, cats, and everything in between; I present to you my problem to a perfectly fine solution: an app to manage your declared container stack right from your browser.\
Yes, super cool, I know. Smart, too.

Did I mention that you can actually *create*, *modify*, and *delete* them on the fly? No?\
Whoa, calm down! Nononono, don't hug me... yet.\
Wanna hear the coolest part?

*Beckons you closer*\
*Whispers* There's a built-in docker-compose-to-nix-magic-language converter.

*Takes a step back*\
*Spreads arms*\
*Nods*

Now you can hug me.

*What else does it do*, you say?\
Very smart question. Glad you asked.

## What it does

Nixdeck works with `virtualisation.oci-containers`, on Docker or Podman. Your Nix files stay the source of truth: the app starts, stops and restarts the systemd services NixOS makes from them, and its editor lets you create, change and delete the files themselves.

- **Containers**: their state, health, ports, live logs, networks and uptime, with start, stop and restart.
- **Usage**: CPU, memory, disk and network, for the machine and for each container, over the last hour.
- **Stack editor**: edit the containers' Nix files in the browser and rebuild the system. It also converts Docker Compose files and `docker run` commands to Nix.
- **Images**: find and install updates, and delete unused images, by hand or once a day.
- **Alerts**: get a message on your preferred channel thanks to [Shoutrrr](https://github.com/nicholas-fedor/shoutrrr).

To look around with sample data:

```sh
nix run github:zabriskije/nixdeck -- -demo
```

Then open <http://127.0.0.1:9898>. The code to choose a password is in the terminal.

> [!NOTE]
> Nixdeck is still in early development. Expect breaking changes between versions.

## Install

You need NixOS with flakes. To add Nixdeck to your flake:

```nix
{
  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    nixdeck = {
      url = "github:zabriskije/nixdeck";
      inputs.nixpkgs.follows = "nixpkgs"; # remove this if Nixdeck does not build with your nixpkgs version
    };
  };

  outputs = { nixpkgs, nixdeck, ... }: {
    nixosConfigurations.works-on-my-machine = nixpkgs.lib.nixosSystem {
      modules = [
        ./configuration.nix
        nixdeck.nixosModules.default
        { services.nixdeck.enable = true; }
      ];
    };
  };
}
```

Rebuild, then open <http://127.0.0.1:9898> on that machine. On the first visit you choose a password, with the one-time code from the log:

```sh
journalctl -u nixdeck
```

Only `enable` is required. Every other option is in [OPTIONS.md](OPTIONS.md).

### Reach it from other machines

Nixdeck listens only on the machine itself by default, and speaks plain HTTP. The safest way to reach it from elsewhere is a reverse proxy with HTTPS or a VPN.

On a network you trust, you can open it directly:

```nix
services.nixdeck = {
  listen = "0.0.0.0:9898";
  openFirewall = true;
};
```

### Sign in

| `services.nixdeck.auth` | How you sign in |
|---|---|
| `"password"` (default) | With a password chosen in the browser, or set with `passwordHashFile`. `nixdeck hash-password` makes the hash. |
| `"proxy"` | Through the proxy in front, such as Authelia or Authentik. |
| `"none"` | No sign-in. Anyone who reaches the app controls your containers. |

### Edit containers in the app

Keep the containers' Nix files in a folder of your flake, one container or group per file, and import it with `nixdeck.lib.stacks`:

```nix
{
  imports = [ (nixdeck.lib.stacks ./stacks) ];

  services.nixdeck = {
    user = "impure"; # the owner of the folder
    flake = "/home/impure/nixos"; # where the flake is on the machine
    dataDir = "/home/impure/data"; # where converted containers keep their data, default: "/srv"
  };
}
```

Every `.nix` file in the folder is imported. The file with these lines must be able to see `nixdeck`: write them in `flake.nix`, or pass it with `specialArgs`.

This lets the app, and that user, rebuild the system without a password. Whoever can sign in can therefore change the whole machine.

The app can also convert Docker Compose files and `docker run` commands to Nix. Nix needs full paths, so relative ones are replaced for you, starting from `dataDir`: in a stack named `jellyfin`, `./config` becomes `/home/impure/data/jellyfin/config`.

## Why

Asking the *real* questions, huh?

Docker and Docker Compose users have a plethora of options when it comes to container management, and for good reason: their containers aren't declared inside a flake that needs a rebuild every time, and nobody cares if they're git-tracked.

I was missing the ease of use of solutions like Dockge, and wanted a dedicated tool made just for containers, instead of something as broad as Cockpit.

I know this is Frankenstein territory, and it will probably bring down on me the combined wrath of NixOS, systemd, and Docker purists, but bear with me: I've done it already, and I would do it again >:D *Laughs evilly*

## Contributing and security

- To report a bug or change the code, see [CONTRIBUTING.md](CONTRIBUTING.md).
- To report a vulnerability, see [SECURITY.md](SECURITY.md). Please do not open a public issue.

## License

[AGPL-3.0](LICENSE.md).
