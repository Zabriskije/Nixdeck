# A group: a target with its containers, in Manual (sysdeck.json). Also with a service for its
# network attached to the target, as compose2nix writes one: not a container.
{ pkgs, ... }:
let
  image = import ../image.nix pkgs;
  member = {
    partOf = [ "pair.target" ];
    wantedBy = [ "pair.target" ];
  };
in
{
  virtualisation.oci-containers.containers = {
    front = {
      image = "ticker:latest";
      imageFile = image;
      dependsOn = [ "back" ];
    };
    back = {
      image = "ticker:latest";
      imageFile = image;
    };
  };
  systemd.services.docker-front = member;
  systemd.services.docker-back = member;
  systemd.services.docker-network-pair = {
    partOf = [ "pair.target" ];
    wantedBy = [ "pair.target" ];
    serviceConfig.Type = "oneshot";
    serviceConfig.RemainAfterExit = true;
    script = "true";
  };
  systemd.targets.pair.wantedBy = [ "multi-user.target" ];
}
