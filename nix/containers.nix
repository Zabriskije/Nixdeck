# `sysdeck.lib.containers ./folder`: a module that imports every `.nix` file of the folder, but
# those sysdeck.json disables, keeps the Manual ones from starting at boot, and tells the app the
# folder. sysdeck.json, written by the app:
#   { "disabled": [ "file.nix" ], "manual": [ "container" ],
#     "manualGroups": { "target without .target": [ "its containers" ] } }
dir:
{
  config,
  options,
  lib,
  ...
}:
let
  json = dir + "/sysdeck.json";
  state = if builtins.pathExists json then builtins.fromJSON (builtins.readFile json) else { };
  disabled = state.disabled or [ ];
  manual = state.manual or [ ];
  groups = state.manualGroups or { };
  containers = manual ++ lib.concatLists (lib.attrValues groups);
  # Subfolders are left alone: helpers that are not modules go there.
  files = lib.filterAttrs (
    name: type: type == "regular" && lib.hasSuffix ".nix" name && !(lib.elem name disabled)
  ) (builtins.readDir dir);

  self = "sysdeck containers";
  # Who declares what, but this module. Only plain definitions: a file with mkIf or mkMerge is
  # not one the app manages.
  namesIn =
    opt: lib.concatMap (d: lib.attrNames d.value) (lib.filter (d: d.file != self) opt.definitionsWithLocations);
  missingContainers = lib.filter (
    n: !(lib.elem n (namesIn options.virtualisation.oci-containers.containers))
  ) containers;
  missingGroups = lib.filter (g: !(lib.elem g (namesIn options.systemd.targets))) (lib.attrNames groups);
  # Read only in the assertions: deciding values from the configuration would be a loop.
  attached =
    g:
    lib.attrNames (
      lib.filterAttrs (
        _: c:
        let
          s = config.systemd.services.${c.serviceName};
        in
        lib.elem "${g}.target" (s.wantedBy ++ s.partOf)
      ) config.virtualisation.oci-containers.containers
    );
  forgotten = lib.concatLists (
    lib.mapAttrsToList (
      g: listed: map (n: "${n} (${g})") (lib.filter (n: !(lib.elem n listed)) (attached g))
    ) groups
  );
  names = lib.concatStringsSep ", ";
in
{
  _file = self;
  imports = map (name: dir + "/${name}") (lib.attrNames files);

  services.sysdeck.containersDir = dir;
  # A group stays off at boot only with both: its containers start at boot on their own too.
  systemd.targets = lib.mapAttrs (_: _: { wantedBy = lib.mkForce [ ]; }) groups;
  virtualisation.oci-containers.containers = lib.genAttrs containers (_: {
    autoStart = lib.mkForce false;
  });

  assertions = [
    {
      assertion = missingContainers == [ ];
      message = "sysdeck.json: no file declares the container ${names missingContainers}";
    }
    {
      assertion = missingGroups == [ ];
      message = "sysdeck.json: no file declares the group ${names missingGroups}";
    }
    {
      assertion = forgotten == [ ];
      message = "sysdeck.json: in a Manual group but not listed, so it would start at boot: ${names forgotten}";
    }
  ];
}
