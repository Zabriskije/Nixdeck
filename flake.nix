{
  description = "Nixdeck: see and run systemd services on NixOS";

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
      packages = forSystems all (
        pkgs:
        let
          # Only in a copy made by `just deploy`, never in the repository.
          binary = ./. + "/prebuilt/${system}/nixdeck";
          # Only in a release (`stable`, the versions' tags), never on main: where its binaries are.
          release = ./nix/release.json;
          released = if builtins.pathExists release then nixpkgs.lib.importJSON release else { };
          inherit (pkgs.stdenv.hostPlatform) system;
        in
        {
          default =
            if builtins.pathExists binary then
              pkgs.callPackage ./nix/prebuilt.nix { inherit binary; }
            else if released ? ${system} then
              pkgs.callPackage ./nix/prebuilt.nix { binary = pkgs.fetchurl released.${system}; }
            else
              pkgs.callPackage ./nix/package.nix { };
        }
      );

      nixosModules.default = import ./nix/module.nix self;

      # `imports = [ (nixdeck.lib.stacks ./folder) ];`: the containers the app may edit.
      lib.stacks = import ./nix/stacks.nix;

      # NixOS VM tests: `just test-vm`.
      checks = forSystems linux (pkgs: {
        alerts = pkgs.testers.runNixOSTest (import ./nix/tests/alerts.nix self);
        auth = pkgs.testers.runNixOSTest (import ./nix/tests/auth.nix self);
        bus = pkgs.testers.runNixOSTest (import ./nix/tests/bus.nix self);
        metrics = pkgs.testers.runNixOSTest (import ./nix/tests/metrics.nix self);
        rootless = pkgs.testers.runNixOSTest (import ./nix/tests/rootless.nix self);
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
