# `sysdeck.lib.stacks ./folder`: a module that imports every `.nix` file of the folder, but
# the hidden ones and those sysdeck.json disables, keeps the containers of the Manual ones from
# starting at boot, and tells the app the folder. sysdeck.json, written by the app, names files of the folder:
#   { "disabled": [ "file.nix" ], "manual": [ "file.nix" ] }
dir:
{ lib, ... }@args:
let
  json = dir + "/sysdeck.json";
  state = if builtins.pathExists json then builtins.fromJSON (builtins.readFile json) else { };
  disabled = state.disabled or [ ];
  manual = state.manual or [ ];
  # Subfolders are left alone: helpers that are not modules go there. So are hidden files (macOS's
  # ._name.nix), as in the app (isFile).
  nixFiles = lib.filterAttrs (
    name: type: type == "regular" && lib.hasSuffix ".nix" name && !(lib.hasPrefix "." name)
  ) (builtins.readDir dir);
  imported = lib.filter (name: !(lib.elem name disabled)) (lib.attrNames nixFiles);

  declares = name: (import ./lib.nix { inherit lib; }).declares args (dir + "/${name}");
  # A file that says itself whether its containers start at boot decides it: Manual leaves it be.
  manualFiles = lib.filter (name: lib.elem name imported && (declares name).startSet == [ ]) manual;
  found = map declares manualFiles;

  gone = list: lib.filter (name: !(nixFiles ? ${name})) list;
  notFound =
    list: key:
    map (name: {
      assertion = false;
      message = ''sysdeck.json: "${key}" names ${name}, which is not in the folder (renamed or deleted?). Set the file's state again in Sysdeck, or remove it from "${key}".'';
    }) (gone list);
  unreadable = lib.concatMap (
    name:
    let
      d = declares name;
    in
    lib.optional (d.wrapper != null || d.containers == [ ]) {
      assertion = false;
      message =
        if d.wrapper != null then
          "sysdeck.json: ${name} is Manual, but its containers are inside ${d.wrapper}, which Sysdeck does not support: it cannot tell which containers to keep from starting. Declare them plainly, or set the file to Autostart."
        else
          "sysdeck.json: ${name} is Manual, but declares no container directly (virtualisation.oci-containers.containers.<name>). Declare them there, or set the file to Autostart.";
    }
  ) manualFiles;
in
{
  _file = "sysdeck containers";
  imports = map (name: dir + "/${name}") imported;

  services.sysdeck.stacksDir = dir;
  # A group stays off at boot only with both: its containers start at boot on their own too.
  virtualisation.oci-containers.containers = lib.genAttrs (lib.concatMap (d: d.containers) found) (_: {
    autoStart = lib.mkForce false;
  });
  systemd.targets = lib.genAttrs (lib.concatMap (d: d.targets) found) (_: {
    wantedBy = lib.mkForce [ ];
  });

  assertions = notFound disabled "disabled" ++ notFound manual "manual" ++ unreadable;
}
