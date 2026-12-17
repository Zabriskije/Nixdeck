# A group: a target with its containers, in Manual (sysdeck.json).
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
  systemd.targets.pair.wantedBy = [ "multi-user.target" ];
}
