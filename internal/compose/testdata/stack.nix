{ config, lib, ... }:
{
  virtualisation.oci-containers.containers = {
    stack-db = {
      image = "ticker:latest";
      networks = [ "stack_default" ];
      extraOptions = [
        "--network-alias=db"
        "--tty"
      ];
    };
    stack-web = {
      image = "ticker:latest";
      volumes = [ "/srv/stack/data:/data" ];
      dependsOn = [ "stack-db" ];
      networks = [ "stack_default" ];
      extraOptions = [ "--network-alias=web" ];
    };
  };
  systemd.services = {
    docker-stack-db = {
      after = [ "docker-network-stack_default.service" ];
      requires = [ "docker-network-stack_default.service" ];
      partOf = [ "stack.target" ];
      wantedBy = [ "stack.target" ];
    };
    docker-stack-web = {
      after = [ "docker-network-stack_default.service" ];
      requires = [ "docker-network-stack_default.service" ];
      serviceConfig.Restart = lib.mkForce "always";
      partOf = [ "stack.target" ];
      wantedBy = [ "stack.target" ];
    };
    docker-network-stack_default = {
      serviceConfig = {
        Type = "oneshot";
        RemainAfterExit = true;
        ExecStop = "${config.virtualisation.docker.package}/bin/docker network rm -f stack_default";
      };
      script = "${config.virtualisation.docker.package}/bin/docker network inspect stack_default || ${config.virtualisation.docker.package}/bin/docker network create stack_default";
      partOf = [ "stack.target" ];
      wantedBy = [ "stack.target" ];
    };
  };
  systemd.targets.stack.wantedBy = [ "multi-user.target" ];
}
