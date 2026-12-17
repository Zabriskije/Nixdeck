# Two containers without a target: not a shape the app changes the state of. Manual in
# sysdeck.json all the same, as one written by hand.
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
