# Options

Every option of `services.sysdeck`. Written by `just options` from [nix/module.nix](nix/module.nix): change them there.

## `enable`

Whether to enable Sysdeck, a web app to see and run the oci-containers containers.

- **Type:** boolean
- **Default:** `false`

## `auth`

How to sign in.

`password`: with the one `passwordHash` or `passwordHashFile` sets. With neither, it is
chosen in the browser on the first visit, with a one-time code the app writes to its log
(`journalctl -u sysdeck`), and changed later in Settings. To choose it again from the
start, delete `/var/lib/private/sysdeck/password` (`/var/lib/sysdeck/password` when it
edits the containers' files) and restart the service.

`proxy`: the sign-in of the proxy in front (Authelia, Authentik, oauth2-proxy behind
Caddy, Traefik or nginx), who passes on the user in a header (`proxyHeader`). The header
is believed only from `trustedProxies`, so the proxy must overwrite it, and nothing else
there may reach the app: keep `listen` where only the proxy reaches it.

`none`: no sign-in, for a machine where something in front already asks for one (a VPN).
Anyone who reaches the app has full control of the containers.

- **Type:** one of "password", "proxy", "none"
- **Default:** `"password"`

## `dataDir`

With `sysdeck.lib.stacks`: where a Docker Compose file converted in the app puts its
containers' data. Its relative paths start from `<dataDir>/<project>`, the project being
the file's `name`, or else the Nix file's.

- **Type:** string
- **Default:** `"/srv"`
- **Example:** `"/home/alice/containers"`

## `flake`

With `sysdeck.lib.stacks`: the folder of the flake to rebuild the system from.

- **Type:** null or string
- **Default:** `null`
- **Example:** `"/home/alice/nixos"`

## `forcedStopIsClean`

Count a container that had to be killed to stop (it ignored the stop signal, or died of
it) as stopped rather than failed. Killed without a stop, it still restarts.

- **Type:** boolean
- **Default:** `true`

## `host`

The flake's configuration to rebuild: `nixos-rebuild switch --flake <flake>#<host>`.

- **Type:** string
- **Default:** `config.networking.hostName`

## `listen`

Address and port to listen on. `0.0.0.0:9898` is every IPv4 address, `:9898` every IPv4
and IPv6 one.

- **Type:** string
- **Default:** `"127.0.0.1:9898"`

## `openFirewall`

Open the port of `listen` in the firewall, to reach the app from other machines without
a proxy on this one. Needs `listen` on an address they reach, like `0.0.0.0:9898`.

- **Type:** boolean
- **Default:** `false`

## `package`

The Sysdeck package to run.

- **Type:** package
- **Default:** `sysdeck.packages.${system}.default`

## `passwordHash`

The hash of the password to sign in with, as `sysdeck hash-password` prints it. It ends
up in the Nix store, which every user of the machine can read: to keep it out, use
`passwordHashFile`. Unset, with `auth = "password"`, the password is chosen in the
browser.

- **Type:** null or string
- **Default:** `null`
- **Example:** `"$argon2id$v=19$m=65536,t=3,p=4$..."`

## `passwordHashFile`

A file with the hash of the password to sign in with, as `sysdeck hash-password` prints
it. It can be readable by root only, for example a sops-nix or agenix secret.

- **Type:** null or string
- **Default:** `null`
- **Example:** `"/run/secrets/sysdeck-password"`

## `proxyHeader`

With `auth = "proxy"`, the header the proxy names the signed-in user in.

- **Type:** string
- **Default:** `"Remote-User"`

## `proxyLogoutUrl`

With `auth = "proxy"`, the proxy's page to sign out, which the app's Sign out opens.
Unset, the app shows no Sign out.

- **Type:** null or string
- **Default:** `null`
- **Example:** `"https://auth.example.com/logout"`

## `proxyUsers`

With `auth = "proxy"`, the users let in. Empty, anyone the proxy lets through.

- **Type:** list of string
- **Default:** `[ ]`
- **Example:** `[ "alice" ]`

## `settings`

The app's settings, named as in its `settings.yaml`; what is not set is the default. Set,
even to `{ }`, they are all managed here: the app shows them without changing them, and
neither makes nor reads `settings.yaml`. Unset, they are changed in the app or in that
file.

A secret never goes here, as it would end up in the Nix store: only its file's path, which
can be readable by root only, for example a sops-nix or agenix secret.

- **Type:** null or (attribute set of (JSON value))
- **Default:** `null`
- **Example:**

  ```nix
  {
    sessions.timeout = "1d";
    images.update = { on = true; at = "05:00"; };
    containers.links.jellyfin = { url = "https://watch.example.com"; text = "Watch"; };
    alerts = {
      events.cpu = { on = true; above = 90; minutes = 5; };
      muted = [ "jellyfin" ];
      channels.Phone = {
        service = "telegram";
        tokenFile = "/run/secrets/telegram-token";
        chats = "123456789";
      };
    };
  }
  ```

## `trustedProxies`

Addresses and networks of the proxies in front of the app. Only from them does the app
believe the visitor's address they pass on (`X-Forwarded-For`) and, with
`auth = "proxy"`, the user, since anyone else could write them. For a proxy in a Docker container, add Docker's network.

- **Type:** list of string
- **Default:** `[ "127.0.0.1" "::1" ]`
- **Example:** `[ "172.17.0.0/16" ]`

## `user`

With `sysdeck.lib.stacks`: the user the app runs as, the folder's owner, so the files it writes
stay theirs. That user can then also start, stop and restart the containers and rebuild
the system without a password, as the app can.

- **Type:** null or string
- **Default:** `null`
- **Example:** `"alice"`
