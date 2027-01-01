{
  lib,
  stdenvNoCC,
  buildGoModule,
  nodejs_24,
  pnpm,
  fetchPnpmDeps,
  pnpmConfigHook,
}:

let
  # Written once, in Go.
  version = lib.head (
    builtins.match ".*const Version = \"([^\"]+)\".*" (builtins.readFile ../internal/meta/meta.go)
  );

  # The front end, built on its own: a change to Go alone does not build it again.
  web = stdenvNoCC.mkDerivation (finalAttrs: {
    pname = "nixdeck-web";
    inherit version;

    src = lib.fileset.toSource {
      root = ../.;
      fileset = lib.fileset.unions [
        ../web/package.json
        ../web/pnpm-lock.yaml
        ../web/.npmrc
        ../web/vite.config.ts
        ../web/tsconfig.json
        ../web/src
        ../web/static
        # The app's name and version, which vite.config.ts reads.
        ../internal/meta/meta.go
      ];
    };
    sourceRoot = "${finalAttrs.src.name}/web";
    # The build writes beside web/, in internal/ui/dist, which Nix leaves read-only.
    postUnpack = ''
      chmod -R u+w "$sourceRoot/.."
    '';

    nativeBuildInputs = [
      nodejs_24
      pnpm
      pnpmConfigHook
    ];

    pnpmDeps = fetchPnpmDeps {
      inherit (finalAttrs) pname version src sourceRoot;
      inherit pnpm;
      fetcherVersion = 5;
      hash = "sha256-qd53dab94HS5HrfyYXpYin5qvrA9PUwFcZdLxNCpoMM=";
    };

    buildPhase = ''
      runHook preBuild
      pnpm build
      runHook postBuild
    '';

    installPhase = ''
      runHook preInstall
      cp -r ../internal/ui/dist $out
      runHook postInstall
    '';
  });
in
buildGoModule {
  pname = "nixdeck";
  inherit version;

  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.unions [
      ../go.mod
      ../go.sum
      ../cmd
      # Without a front end built here: the one above goes in its place.
      (lib.fileset.difference ../internal ../internal/ui/dist)
    ];
  };

  vendorHash = "sha256-dBeLXGukA887uhVMfJ8iwpl5Jr+kVXXrxEndpfZu3WU=";

  # Not in preBuild: the Go modules' fetch inherits that, and would build the front end too.
  preConfigure = ''
    cp -r --no-preserve=mode ${web} internal/ui/dist
  '';

  ldflags = [
    "-s"
    "-w"
  ];

  passthru = { inherit web; };

  meta = {
    description = "Web app to see and run the containers NixOS declares";
    homepage = "https://github.com/zabriskije/nixdeck";
    license = lib.licenses.agpl3Only;
    mainProgram = "nixdeck";
  };
}
