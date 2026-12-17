# A container declared in a file of its own, as in the folder the app edits.
{ pkgs, ... }:
{
  virtualisation.oci-containers.containers.edited = {
    image = "ticker:latest";
    imageFile = import ../image.nix pkgs;
  };
}
