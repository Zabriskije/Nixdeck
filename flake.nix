{
  description = "Sysdeck: see and run systemd services on NixOS";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { self, nixpkgs }:
    let
      linux = [
        "x86_64-linux"
        "aarch64-linux"
      ];
      all = linux ++ [
        "x86_64-darwin"
        "aarch64-darwin"
      ];
      forSystems = systems: f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in
    {
      packages = forSystems all (pkgs: {
        default = pkgs.callPackage ./nix/package.nix { };
      });

      nixosModules.default = import ./nix/module.nix self;

      # `imports = [ (sysdeck.lib.containers ./folder) ];`: the containers the app may edit.
      lib.containers = import ./nix/containers.nix;

      # NixOS VM tests: `just test-vm`.
      checks = forSystems linux (pkgs: {
        alerts = pkgs.testers.runNixOSTest (import ./nix/tests/alerts.nix self);
        auth = pkgs.testers.runNixOSTest (import ./nix/tests/auth.nix self);
        bus = pkgs.testers.runNixOSTest (import ./nix/tests/bus.nix self);
        metrics = pkgs.testers.runNixOSTest (import ./nix/tests/metrics.nix self);
        files = pkgs.testers.runNixOSTest (import ./nix/tests/files.nix self);
        compose = pkgs.testers.runNixOSTest (import ./nix/tests/compose.nix self);
      });

      devShells = forSystems all (pkgs: {
        default = pkgs.mkShell {
          packages = with pkgs; [
            go
            just
            golangci-lint
            nodejs_24
            pnpm
          ];
        };
      });
    };
}
