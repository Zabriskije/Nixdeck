# Disabled (sysdeck.json): not imported, so the container does not exist.
{ pkgs, ... }:
{
  virtualisation.oci-containers.containers.off = {
    image = "ticker:latest";
    imageFile = import ../image.nix pkgs;
  };
}
