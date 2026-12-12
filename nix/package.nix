{
  lib,
  buildGoModule,
  hwdata,
}:

# Go only for now: the front end is not built here yet, so the binary answers 503 outside /api/.
buildGoModule {
  pname = "sysdeck";
  version = "0.0.0";

  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.unions [
      ../go.mod
      ../go.sum
      ../cmd
      ../internal
    ];
  };

  vendorHash = "sha256-y+3dL8WEiN4PDHLX9/iNijS20wUheiJ+mZrM7af69G0=";

  ldflags = [
    "-s"
    "-w"
    # The PCI names, to name the GPU.
    "-X github.com/zabriskije/sysdeck/internal/metrics.pciIDs=${hwdata}/share/hwdata/pci.ids"
  ];

  meta.mainProgram = "sysdeck";
}
