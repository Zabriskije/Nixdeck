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
in
{
  options.services.sysdeck = {
    enable = lib.mkEnableOption "Sysdeck, a web app to see and run the systemd services";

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
  };

  config = lib.mkIf cfg.enable {
    # Start, stop and restart services, nothing more. The user is the service's DynamicUser,
    # named after it.
    security.polkit.enable = true;
    security.polkit.extraConfig = ''
      polkit.addRule(function (action, subject) {
        if (action.id == "org.freedesktop.systemd1.manage-units" &&
            subject.user == "sysdeck" &&
            /\.service$/.test(action.lookup("unit")) &&
            ["start", "stop", "restart"].indexOf(action.lookup("verb")) >= 0) {
          return polkit.Result.YES;
        }
      });
    '';

    systemd.services.sysdeck = {
      description = "Sysdeck";
      wantedBy = [ "multi-user.target" ];
      after = [ "network.target" ];
      serviceConfig = {
        ExecStart = lib.escapeShellArgs [
          (lib.getExe cfg.package)
          "-listen"
          cfg.listen
        ];
        DynamicUser = true;
        # The container engines' sockets, to tell which container is whose. Like Docker's and
        # Podman's own groups, this gives a way to act as root.
        SupplementaryGroups =
          lib.optional config.virtualisation.docker.enable "docker"
          ++ lib.optional config.virtualisation.podman.enable "podman";
        Restart = "on-failure";
      };
    };
  };
}
