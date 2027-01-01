# Says itself that it starts at boot: Manual in nixdeck.json leaves it be.
{ pkgs, ... }:
{
  virtualisation.oci-containers.containers.own = {
    image = "ticker:latest";
    imageFile = import ../image.nix pkgs;
    autoStart = true;
  };
}
