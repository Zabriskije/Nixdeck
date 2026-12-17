# In Manual (sysdeck.json): it does not start at boot, and stays editable.
{ pkgs, ... }:
{
  virtualisation.oci-containers.containers.idle = {
    image = "ticker:latest";
    imageFile = import ../image.nix pkgs;
  };
}
