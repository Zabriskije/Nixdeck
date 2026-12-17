# In mkIf: imported and running, but its state is not the app's to change.
{ pkgs, lib, ... }:
{
  virtualisation.oci-containers.containers = lib.mkIf true {
    cond = {
      image = "ticker:latest";
      imageFile = import ../image.nix pkgs;
    };
  };
}
