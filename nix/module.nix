# The NixOS module: `services.sysdeck.enable = true;`.
self:
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.services.sysdeck;
  oci = config.virtualisation.oci-containers;
  # The services oci-containers makes, one per container: the only ones the app shows and runs.
  units = map (name: "${oci.backend}-${name}.service") (lib.attrNames oci.containers);
  passwordFile =
    if cfg.passwordHash != null then
      pkgs.writeText "sysdeck-password-hash" cfg.passwordHash
    else
      cfg.passwordHashFile;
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
      description = "Address and port to listen on.";
    };

    passwordHash = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      example = "$argon2id$v=19$m=19456,t=2,p=1$...";
      description = ''
        The hash of the password to sign in with, as `sysdeck hash-password` prints it. It ends
        up in the Nix store, which every user of the machine can read: to keep it out, use
        `passwordHashFile`.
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
        assertion = (cfg.passwordHash == null) != (cfg.passwordHashFile == null);
        message = "services.sysdeck: set one of passwordHash and passwordHashFile.";
      }
    ];

    # Start, stop and restart the containers' services, nothing more. The user is the service's
    # DynamicUser, named after it.
    security.polkit.enable = true;
    security.polkit.extraConfig = ''
      polkit.addRule(function (action, subject) {
        if (action.id == "org.freedesktop.systemd1.manage-units" &&
            subject.user == "sysdeck" &&
            ${builtins.toJSON units}.indexOf(action.lookup("unit")) >= 0 &&
            ["start", "stop", "restart"].indexOf(action.lookup("verb")) >= 0) {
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
          serviceConfig = {
            ExecStart = lib.escapeShellArgs [
              (lib.getExe cfg.package)
              "-listen"
              cfg.listen
              "-containers"
              (lib.concatStringsSep "," units)
              "-password-file"
              "%d/password"
              "-state-dir"
              "%S/sysdeck"
            ];
            DynamicUser = true;
            # systemd copies the file where the app can read it, even if only root can read the
            # original.
            LoadCredential = "password:${passwordFile}";
            StateDirectory = "sysdeck";
            # The container engines' sockets, to tell which container is whose. Like Docker's and
            # Podman's own groups, this gives a way to act as root.
            SupplementaryGroups =
              lib.optional config.virtualisation.docker.enable "docker"
              ++ lib.optional config.virtualisation.podman.enable "podman";
            Restart = "on-failure";
          };
        };
      }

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
