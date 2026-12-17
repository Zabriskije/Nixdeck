# Two containers without a target: not a shape the app changes the state of.
{ pkgs, ... }:
{
  virtualisation.oci-containers.containers = {
    one = {
      image = "ticker:latest";
      imageFile = import ../image.nix pkgs;
    };
    two = {
      image = "ticker:latest";
      imageFile = import ../image.nix pkgs;
    };
  };
}
