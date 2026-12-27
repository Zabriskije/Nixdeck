# The NixOS module: `services.sysdeck.enable = true;`.
self:
{
  config,
  options,
  lib,
  pkgs,
  ...
}@args:
let
  cfg = config.services.sysdeck;
  oci = config.virtualisation.oci-containers;
  # The services oci-containers makes, one per container: the only ones the app shows and runs.
  units = map (name: "${oci.backend}-${name}.service") (lib.attrNames oci.containers);
  # What each container's service needs (dependsOn), for the app: unit=needed+needed.
  needs = lib.mapAttrsToList (name: c: "${oci.backend}-${name}.service=${lib.concatMapStringsSep "+" (d: "${oci.backend}-${d}.service") c.dependsOn}") (
    lib.filterAttrs (_: c: c.dependsOn != [ ]) oci.containers
  );
  # Each container's image, kept by a prune and checked for updates: unit=image.
  images = lib.mapAttrsToList (name: c: "${oci.backend}-${name}.service=${c.image}") oci.containers;
  # The containers whose image Nix builds: a rebuild updates it, not a pull.
  built = map (name: "${oci.backend}-${name}.service") (
    lib.attrNames (lib.filterAttrs (_: c: c.imageFile != null || (c.imageStream or null) != null) oci.containers)
  );
  # The containers a user's own Podman runs (`podman.user`), by name, and those users. A machine's Docker
  # has none.
  rootless = lib.filterAttrs (_: user: user != "root") (
    lib.mapAttrs (_: c: if oci.backend == "podman" then c.podman.user or "root" else "root") oci.containers
  );
  rootlessUsers = lib.unique (lib.attrValues rootless);
  # A socket of the system for each one's Podman: the user's own is in a folder only they may open, and
  # there only while their systemd runs.
  podmanOf = user: "sysdeck-podman-${user}";
  podmanSocket = user: "/run/sysdeck-podman/${user}.sock";
  # The registries' logins the containers declare, one per registry, each password passed to the
  # app as a credential: registry=user=file.
  logins = lib.imap0 (i: l: l // { credential = "registry-${toString i}"; }) (
    lib.attrValues (
      lib.listToAttrs (
        map (c: lib.nameValuePair c.login.registry c.login) (
          lib.filter (c: c.login.registry != null && c.login.username != null && c.login.passwordFile != null) (
            lib.attrValues oci.containers
          )
        )
      )
    )
  );
  # The settings the configuration sets, for the app to read in place of its `settings.yaml`. The files
  # of the channels' secrets (`tokenFile`) reach it as credentials, so only root needs to read them.
  managed = cfg.settings != null;
  secretFiles =
    channel:
    lib.optionalAttrs (lib.isAttrs channel) (
      lib.filterAttrs (
        key: v: lib.hasSuffix "File" key && (lib.isString v || lib.isPath v) && lib.hasPrefix "/" (toString v)
      ) channel
    );
  channels =
    let
      set = cfg.settings.alerts.channels or null;
    in
    if lib.isAttrs set then set else { };
  secrets = lib.imap0 (i: s: s // { credential = "alert-${toString i}"; }) (
    lib.concatLists (
      lib.mapAttrsToList (
        channel: c: lib.mapAttrsToList (key: file: { inherit channel key file; }) (secretFiles c)
      ) channels
    )
  );
  settingsText = builtins.toJSON (
    lib.foldl' (
      all: s:
      lib.recursiveUpdate all {
        alerts.channels.${s.channel}.${s.key} = "/run/credentials/sysdeck.service/${s.credential}";
      }
    ) cfg.settings secrets
  );
  # Checked by the app as the system builds, so what is wrong stops the rebuild. JSON is YAML.
  settingsFile =
    pkgs.runCommand "sysdeck-settings.json"
      {
        text = settingsText;
        passAsFile = [ "text" ];
      }
      ''
        ${lib.optionalString (pkgs.stdenv.buildPlatform.canExecute pkgs.stdenv.hostPlatform) ''
          ${lib.getExe cfg.package} check-settings "$textPath"
        ''}
        cp "$textPath" "$out"
      '';
  declared = cfg.passwordHash != null || cfg.passwordHashFile != null;
  passwordFile =
    if cfg.passwordHash != null then
      pkgs.writeText "sysdeck-password-hash" cfg.passwordHash
    else
      cfg.passwordHashFile;

  # The port of `listen`, after its last `:` (`127.0.0.1:9898`, `[::]:9898`, `:9898`).
  port = builtins.match ".*:([0-9]+)" cfg.listen;

  manages = cfg.stacksDir != null;
  # The user the app runs as: the folder's owner when it edits files there, else one of its own.
  user = if manages then cfg.user else "sysdeck";
  # The definitions in the configuration's files, but those of `sysdeck.lib.stacks` itself
  # (Manual).
  definitions = opt: lib.filter (d: d.file != "sysdeck containers") opt.definitionsWithLocations;
  ociDefs = definitions options.virtualisation.oci-containers.containers;
  targetDefs = definitions options.systemd.targets;
  sysdeckLib = import ./lib.nix { inherit lib; };
  # Where each container is declared.
  defined = name: lib.unique (map (d: toString d.file) (lib.filter (d: lib.elem name (sysdeckLib.names d.value)) ociDefs));
  # A path in the flake's copy in the store, from where the copy starts: the app finds it on disk
  # from there (the top of the flake's git repository, or the flake).
  inSource =
    path:
    let
      inFlake = builtins.match "${builtins.storeDir}/[^/]+/(.*)" (toString path);
    in
    if inFlake == null then null else lib.head inFlake;
  dir = inSource cfg.stacksDir;
  # Compared whole: another copy in the store (nixpkgs') has paths of the same shape.
  inFolder = file: lib.hasPrefix "${toString cfg.stacksDir}/" file;
  # A file of the folder by its name there, when it is one.
  folderName = file: if file != null && inFolder file then lib.removePrefix "${toString cfg.stacksDir}/" file else null;
  # The file of the folder each container is declared in, the first when more.
  unitFiles = lib.filterAttrs (_: file: file != null) (
    lib.mapAttrs' (
      name: _:
      lib.nameValuePair "${oci.backend}-${name}.service" (
        let
          inside = lib.filter inFolder (defined name);
        in
        if inside == [ ] then null else inSource (lib.head inside)
      )
    ) oci.containers
  );

  # What each file the folder's function imports declares, and whether the app may change its
  # state: a container alone, or a group (a target with its containers, all in the file). When
  # not, what stops it, with the names to show.
  imported =
    file: inFolder file && !(lib.hasInfix "/" (lib.removePrefix "${toString cfg.stacksDir}/" file));
  folderFiles = lib.unique (lib.filter imported (map (d: toString d.file) (ociDefs ++ targetDefs)));
  describe =
    file:
    let
      here = lib.filter (d: toString d.file == file);
      inFile = lib.unique (lib.concatMap (d: sysdeckLib.names d.value) (here ociDefs));
      targets = lib.unique (lib.concatMap (d: sysdeckLib.names d.value) (here targetDefs));
      group = lib.head targets;
      attached =
        name:
        let
          s = config.systemd.services.${oci.containers.${name}.serviceName};
        in
        lib.elem "${group}.target" (s.wantedBy ++ s.partOf);
      outside = name: lib.subtractLists inFile oci.containers.${name}.dependsOn;
      dependsOutside = lib.unique (lib.concatMap outside inFile);
      first = lib.findFirst (_: true) null;
      # The configuration has them applied already: the file itself says.
      declared = sysdeckLib.declares args file;
      wrapped = declared.wrapper;
      shared = first (lib.filter (name: lib.length (defined name) > 1) inFile);
      needing = first (lib.filter (name: outside name != [ ]) inFile);
      loose = first (lib.filter (name: !(attached name)) inFile);
    in
    {
      containers = inFile;
      units = map (name: "${oci.containers.${name}.serviceName}.service") inFile;
      group = if lib.length targets == 1 then group else null;
      # When the file says whether its containers start at boot: what it says, which the app
      # leaves be (Autostart when one does).
      ownStart =
        if declared.startSet == [ ] then
          null
        else if lib.any (name: oci.containers.${name}.autoStart) inFile then
          "autostart"
        else
          "manual";
      inherit dependsOutside;
      # Declared elsewhere and needing one of these: they would be left without it.
      dependents = map (name: {
        inherit name;
        file = folderName (first (defined name));
      }) (lib.filter (name: !(lib.elem name inFile) && outside name != oci.containers.${name}.dependsOn) (lib.attrNames oci.containers));
      unmanaged =
        if wrapped != null then
          {
            reason = "conditional";
            mk = wrapped;
          }
        else if shared != null then
          {
            reason = "shared";
            container = shared;
            file = folderName (first (lib.filter (f: f != file) (defined shared)));
          }
        else if needing != null then
          let
            needs = lib.head (outside needing);
          in
          {
            reason = "dependsOutside";
            container = needing;
            inherit needs;
            file = folderName (first (defined needs));
          }
        else if lib.length targets > 1 then
          { reason = "groups"; }
        else if targets != [ ] && loose != null then
          {
            reason = "notInGroup";
            container = loose;
            inherit group;
          }
        else if targets == [ ] && lib.length inFile > 1 then
          { reason = "noGroup"; }
        else
          null;
    };
  folder = lib.listToAttrs (map (file: lib.nameValuePair (inSource file) (describe file)) folderFiles);
  files = {
    units = unitFiles;
    inherit folder;
  };
  # The groups' targets the app may start, stop and restart: those of the files it manages.
  groups = lib.mapAttrsToList (_: f: "${f.group}.target") (
    lib.filterAttrs (_: f: f.group != null && f.unmanaged == null) folder
  );
in
{
  options.services.sysdeck = {
    enable = lib.mkEnableOption "Sysdeck, a web app to see and run the oci-containers containers";

    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.default;
      defaultText = lib.literalExpression "sysdeck.packages.\${system}.default";
      description = "The Sysdeck package to run.";
    };

    listen = lib.mkOption {
      type = lib.types.str;
      default = "127.0.0.1:9898";
      description = ''
        Address and port to listen on. `0.0.0.0:9898` is every IPv4 address, `:9898` every IPv4
        and IPv6 one.
      '';
    };

    openFirewall = lib.mkOption {
      type = lib.types.bool;
      default = false;
      description = ''
        Open the port of `listen` in the firewall, to reach the app from other machines without
        a proxy on this one. Needs `listen` on an address they reach, like `0.0.0.0:9898`.
      '';
    };

    auth = lib.mkOption {
      type = lib.types.enum [
        "password"
        "proxy"
        "none"
      ];
      default = "password";
      description = ''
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
      '';
    };

    proxyHeader = lib.mkOption {
      type = lib.types.str;
      default = "Remote-User";
      description = "With `auth = \"proxy\"`, the header the proxy names the signed-in user in.";
    };

    proxyUsers = lib.mkOption {
      type = lib.types.listOf lib.types.str;
      default = [ ];
      example = [ "alice" ];
      description = ''
        With `auth = "proxy"`, the users let in. Empty, anyone the proxy lets through.
      '';
    };

    proxyLogoutUrl = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      example = "https://auth.example.com/logout";
      description = ''
        With `auth = "proxy"`, the proxy's page to sign out, which the app's Sign out opens.
        Unset, the app shows no Sign out.
      '';
    };

    trustedProxies = lib.mkOption {
      type = lib.types.listOf lib.types.str;
      default = [
        "127.0.0.1"
        "::1"
      ];
      example = [ "172.17.0.0/16" ];
      description = ''
        Addresses and networks of the proxies in front of the app. Only from them does the app
        believe the visitor's address they pass on (`X-Forwarded-For`) and, with
        `auth = "proxy"`, the user, since anyone else could write them. For a proxy in a Docker container, add Docker's network.
      '';
    };

    passwordHash = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      example = "$argon2id$v=19$m=65536,t=3,p=4$...";
      description = ''
        The hash of the password to sign in with, as `sysdeck hash-password` prints it. It ends
        up in the Nix store, which every user of the machine can read: to keep it out, use
        `passwordHashFile`. Unset, with `auth = "password"`, the password is chosen in the
        browser.
      '';
    };

    passwordHashFile = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      example = "/run/secrets/sysdeck-password";
      description = ''
        A file with the hash of the password to sign in with, as `sysdeck hash-password` prints
        it. It can be readable by root only, for example a sops-nix or agenix secret.
      '';
    };

    settings = lib.mkOption {
      type = lib.types.nullOr (lib.types.attrsOf (pkgs.formats.json { }).type);
      default = null;
      example = lib.literalExpression ''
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
      '';
      description = ''
        The app's settings, named as in its `settings.yaml`; what is not set is the default. Set,
        even to `{ }`, they are all managed here: the app shows them without changing them, and
        neither makes nor reads `settings.yaml`. Unset, they are changed in the app or in that
        file.

        A secret never goes here, as it would end up in the Nix store: only its file's path, which
        can be readable by root only, for example a sops-nix or agenix secret.
      '';
    };

    stacksDir = lib.mkOption {
      type = lib.types.nullOr lib.types.path;
      default = null;
      internal = true;
      description = ''
        The folder whose containers the app may edit and apply, set by importing
        `sysdeck.lib.stacks ./folder` (the folder inside the flake). It imports every `.nix`
        file there, and the app edits them, and the state of those it can read. Without
        it, the app only shows and runs the containers. Needs `user` and `flake`.
      '';
    };

    user = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      example = "alice";
      description = ''
        With `sysdeck.lib.stacks`: the user the app runs as, the folder's owner, so the files it writes
        stay theirs. That user can then also start, stop and restart the containers and rebuild
        the system without a password, as the app can.
      '';
    };

    flake = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      example = "/home/alice/nixos";
      description = "With `sysdeck.lib.stacks`: the folder of the flake to rebuild the system from.";
    };

    dataDir = lib.mkOption {
      type = lib.types.str;
      default = "/srv";
      example = "/home/alice/containers";
      description = ''
        With `sysdeck.lib.stacks`: where a Docker Compose file converted in the app puts its
        containers' data. Its relative paths start from `<dataDir>/<project>`, the project being
        the file's `name`, or else the Nix file's.
      '';
    };

    host = lib.mkOption {
      type = lib.types.str;
      default = config.networking.hostName;
      defaultText = lib.literalExpression "config.networking.hostName";
      description = "The flake's configuration to rebuild: `nixos-rebuild switch --flake <flake>#<host>`.";
    };

    forcedStopIsClean = lib.mkOption {
      type = lib.types.bool;
      default = true;
      description = ''
        Count a container that had to be killed to stop (it ignored the stop signal, or died of
        it) as stopped rather than failed. Killed without a stop, it still restarts.
      '';
    };
  };

  config = lib.mkIf cfg.enable {
    assertions = [
      {
        assertion = cfg.passwordHash == null || cfg.passwordHashFile == null;
        message = "services.sysdeck: set passwordHash or passwordHashFile, not both.";
      }
      {
        assertion = !manages || (cfg.user != null && cfg.flake != null);
        message = "services.sysdeck: sysdeck.lib.stacks needs services.sysdeck.user and services.sysdeck.flake: the user who owns the folder, and the flake's folder.";
      }
      {
        assertion = lib.hasPrefix "/" cfg.dataDir;
        message = ''services.sysdeck: dataDir is an absolute path, like "/srv".'';
      }
      {
        assertion = !manages || lib.hasPrefix "/" cfg.flake;
        message = ''services.sysdeck: flake is the flake's folder as an absolute path, like "/home/alice/nixos".'';
      }
      {
        assertion = !manages || dir != null;
        message = "services.sysdeck: the folder given to sysdeck.lib.stacks is not inside the flake: pass it as a path from a file of the flake, like ./stacks.";
      }
      {
        assertion = cfg.passwordHash == null || lib.hasPrefix "$argon2id$" cfg.passwordHash;
        message = "services.sysdeck: passwordHash is the hash `sysdeck hash-password` prints, not the password.";
      }
      {
        assertion = cfg.auth == "password" || !declared;
        message = "services.sysdeck: auth = \"${cfg.auth}\" takes no passwordHash or passwordHashFile.";
      }
      {
        assertion = cfg.auth != "proxy" || cfg.trustedProxies != [ ];
        message = ''services.sysdeck: auth = "proxy" needs trustedProxies, the proxies the header is believed from.'';
      }
      {
        assertion = cfg.auth == "proxy" || (cfg.proxyUsers == [ ] && cfg.proxyLogoutUrl == null);
        message = ''services.sysdeck: proxyUsers and proxyLogoutUrl go with auth = "proxy".'';
      }
      {
        assertion = port != null;
        message = ''services.sysdeck: listen is an address and a port, like "127.0.0.1:9898".'';
      }
    ];

    # For `sysdeck hash-password`.
    environment.systemPackages = [ cfg.package ];

    networking.firewall.allowedTCPPorts = lib.mkIf (cfg.openFirewall && port != null) [
      (lib.toInt (lib.head port))
    ];

    # Podman starts, as the user, when the app asks, and ends by itself when it no longer does.
    users.groups = lib.mkIf (rootless != { }) { sysdeck-podman = { }; };
    # Their systemd runs without a sign-in: only there does Podman count each container on its own.
    users.users = lib.genAttrs rootlessUsers (_: { linger = lib.mkDefault true; });
    systemd.sockets = lib.listToAttrs (
      map (
        user:
        lib.nameValuePair (podmanOf user) {
          description = "Podman of ${user}, for Sysdeck";
          wantedBy = [ "sockets.target" ];
          listenStreams = [ (podmanSocket user) ];
          socketConfig = {
            SocketMode = "0660";
            SocketGroup = "sysdeck-podman";
          };
        }
      ) rootlessUsers
    );

    # Start, stop and restart the containers' services, and start the rebuild, nothing more.
    security.polkit.enable = true;
    security.polkit.extraConfig = ''
      polkit.addRule(function (action, subject) {
        if (action.id != "org.freedesktop.systemd1.manage-units" || subject.user != ${builtins.toJSON user}) {
          return;
        }
        var unit = action.lookup("unit"), verb = action.lookup("verb");
        if ((${builtins.toJSON (units ++ groups)}.indexOf(unit) >= 0 && ["start", "stop", "restart"].indexOf(verb) >= 0) ||
            (${builtins.toJSON manages} && unit == "sysdeck-rebuild.service" && verb == "start")) {
          return polkit.Result.YES;
        }
      });
    '';

    systemd.services = lib.mkMerge [
      {
        sysdeck = {
          description = "Sysdeck";
          wantedBy = [ "multi-user.target" ];
          after = [ "network.target" ];
          # Nix's parser, to check the files before a rebuild; git, to find the flake's repository.
          path = lib.optionals manages [
            config.nix.package.out
            pkgs.gitMinimal
          ];
          serviceConfig = {
            ExecStart = lib.escapeShellArgs (
              [
                (lib.getExe cfg.package)
                "-listen"
                cfg.listen
                "-containers"
                (lib.concatStringsSep "," units)
                "-needs"
                (lib.concatStringsSep "," needs)
                "-images"
                (lib.concatStringsSep "," images)
                "-rootless"
                (lib.concatStringsSep "," (
                  lib.mapAttrsToList (name: user: "${oci.backend}-${name}.service=${user}=${podmanSocket user}") rootless
                ))
                "-built"
                (lib.concatStringsSep "," built)
                "-logins"
                (lib.concatMapStringsSep "," (l: "${l.registry}=${l.username}=%d/${l.credential}") logins)
                "-auth"
                cfg.auth
                "-trusted-proxies"
                (lib.concatStringsSep "," cfg.trustedProxies)
                "-backend"
                oci.backend
                "-state-dir"
                "%S/sysdeck"
                "-pci-ids"
                "${pkgs.hwdata}/share/hwdata/pci.ids"
              ]
              ++ lib.optionals declared [
                "-password-file"
                "%d/password"
                "-password-option"
                (if cfg.passwordHash != null then "passwordHash" else "passwordHashFile")
              ]
              ++ lib.optionals managed [
                "-settings"
                "${settingsFile}"
              ]
              ++ lib.optionals (cfg.auth == "proxy") (
                [
                  "-proxy-header"
                  cfg.proxyHeader
                  "-proxy-users"
                  (lib.concatStringsSep "," cfg.proxyUsers)
                ]
                ++ lib.optionals (cfg.proxyLogoutUrl != null) [
                  "-proxy-logout"
                  cfg.proxyLogoutUrl
                ]
              )
              ++ lib.optionals manages [
                "-flake"
                cfg.flake
                "-stacks-dir"
                dir
                "-files"
                (pkgs.writeText "sysdeck-files.json" (builtins.toJSON files))
                "-groups"
                (lib.concatStringsSep "," groups)
                "-data-dir"
                cfg.dataDir
              ]
            );
            DynamicUser = !manages;
            User = lib.mkIf manages cfg.user;
            # systemd copies the file where the app can read it, even if only root can read the
            # original.
            LoadCredential =
              lib.optional declared "password:${passwordFile}"
              ++ map (l: "${l.credential}:${l.passwordFile}") logins
              ++ lib.optionals managed (map (s: "${s.credential}:${toString s.file}") secrets);
            StateDirectory = "sysdeck";
            # The journal, for the containers' logs: the app asks only for those, but the group
            # reads the whole journal. The container engines' sockets, to tell which container is
            # whose: like Docker's and Podman's own groups, this gives a way to act as root.
            SupplementaryGroups = [
              "systemd-journal"
            ]
            ++ lib.optional config.virtualisation.docker.enable "docker"
            ++ lib.optional config.virtualisation.podman.enable "podman"
            ++ lib.optional (rootless != { }) "sysdeck-podman";
            Restart = "on-failure";
          };
        };
      }

      (lib.listToAttrs (
        map (
          user:
          lib.nameValuePair (podmanOf user) {
            description = "Podman of ${user}, for Sysdeck";
            # newuidmap, which gives the containers their users.
            path = [ "/run/wrappers" ];
            # For the images it pulls.
            environment = config.networking.proxy.envVars;
            serviceConfig = {
              Type = "exec";
              User = user;
              Delegate = true;
              # What it leaves running holds the user's namespace, which the containers share.
              KillMode = "process";
              ExecStart = "${lib.getExe config.virtualisation.podman.package} system service";
            };
          }
        ) rootlessUsers
      ))

      # Stopped before their user's systemd, whose folder Podman needs to clean up: else they fail as
      # the machine shuts down. Only a declared uid is known here.
      (lib.concatMapAttrs (
        name: user:
        let
          u = config.users.users.${user};
          manager = [ "user@${toString u.uid}.service" ];
        in
        lib.optionalAttrs (u.linger == true && u.uid != null) {
          "${oci.backend}-${name}" = {
            wants = manager;
            after = manager;
          };
        }
      ) rootless)

      # The rebuild, which the app may start: what `nixos-rebuild switch` by hand does, as root.
      (lib.mkIf manages {
        sysdeck-rebuild = {
          description = "Rebuild the system for Sysdeck";
          restartIfChanged = false;
          unitConfig.X-StopOnRemoval = false;
          serviceConfig.Type = "oneshot";
          environment =
            config.nix.envVars
            // {
              inherit (config.environment.sessionVariables) NIX_PATH;
              HOME = "/root";
              # The flake is the user's repository: git, run as root, would refuse it.
              GIT_CONFIG_COUNT = "1";
              GIT_CONFIG_KEY_0 = "safe.directory";
              GIT_CONFIG_VALUE_0 = cfg.flake;
            }
            // config.networking.proxy.envVars;
          path = [
            pkgs.coreutils
            pkgs.gitMinimal
            config.nix.package.out
          ];
          script = ''
            ${config.system.build.nixos-rebuild}/bin/nixos-rebuild switch --flake ${lib.escapeShellArg "${cfg.flake}#${cfg.host}"}
          '';
        };
      })

      # 137: killed after ignoring the stop signal; 143: ended by it. Both count as stopped, and
      # both still restart the container when nobody stopped it (oci-containers restarts only on
      # failure).
      (lib.mkIf cfg.forcedStopIsClean (
        lib.genAttrs (map (lib.removeSuffix ".service") units) (_: {
          serviceConfig = {
            SuccessExitStatus = lib.mkDefault [
              137
              143
            ];
            RestartForceExitStatus = lib.mkDefault [
              137
              143
            ];
          };
        })
      ))
    ];
  };
}
