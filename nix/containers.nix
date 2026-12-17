# `sysdeck.lib.containers ./folder`: a module that imports every `.nix` file of the folder, but
# those sysdeck.json disables, keeps the containers of the Manual ones from starting at boot, and
# tells the app the folder. sysdeck.json, written by the app, names files of the folder:
#   { "disabled": [ "file.nix" ], "manual": [ "file.nix" ] }
dir:
{ config, lib, ... }@args:
let
  json = dir + "/sysdeck.json";
  state = if builtins.pathExists json then builtins.fromJSON (builtins.readFile json) else { };
  disabled = state.disabled or [ ];
  manual = state.manual or [ ];
  # Subfolders are left alone: helpers that are not modules go there.
  nixFiles = lib.filterAttrs (name: type: type == "regular" && lib.hasSuffix ".nix" name) (
    builtins.readDir dir
  );
  imported = lib.filter (name: !(lib.elem name disabled)) (lib.attrNames nixFiles);

  # The module a file is, called with the arguments NixOS gives a module. Read only for the names
  # it declares: taking them from the configuration instead would be a loop.
  module =
    name:
    let
      f = import (dir + "/${name}");
    in
    if lib.isFunction f then
      f (args // lib.mapAttrs (arg: _: args.${arg} or config._module.args.${arg}) (lib.functionArgs f))
    else
      f;
  # Made by mkIf, mkMerge and the like: what it declares is known only once evaluated.
  conditional = v: builtins.isAttrs v && v ? _type;
  plainNames = v: if conditional v then [ ] else lib.attrNames v;
  mkName =
    v:
    {
      "if" = "mkIf";
      merge = "mkMerge";
      override = "mkForce, mkDefault or mkOverride";
      order = "mkBefore, mkAfter or mkOrder";
    }
    .${v._type} or v._type;
  declares =
    name:
    let
      m = module name;
      top = if m ? config then m.config else m;
      containers = top.virtualisation.oci-containers.containers or { };
      wrapped = lib.filter conditional (
        [
          top
          containers
        ]
        ++ lib.optionals (!conditional containers) (lib.attrValues containers)
      );
    in
    {
      containers = plainNames containers;
      targets = plainNames (top.systemd.targets or { });
      wrapper = if wrapped == [ ] then null else mkName (lib.head wrapped);
    };
  manualFiles = lib.filter (name: lib.elem name imported) manual;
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

  services.sysdeck.containersDir = dir;
  # A group stays off at boot only with both: its containers start at boot on their own too.
  virtualisation.oci-containers.containers = lib.genAttrs (lib.concatMap (d: d.containers) found) (_: {
    autoStart = lib.mkForce false;
  });
  systemd.targets = lib.genAttrs (lib.concatMap (d: d.targets) found) (_: {
    wantedBy = lib.mkForce [ ];
  });

  assertions = notFound disabled "disabled" ++ notFound manual "manual" ++ unreadable;
}
