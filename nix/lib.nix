# What the module and `sysdeck.lib.containers` both read in the folder's files.
{ lib }:
rec {
  # Made by mkIf, mkMerge and the like: what it declares is known only once evaluated.
  conditional = v: builtins.isAttrs v && v ? _type;
  plainNames = v: if conditional v then [ ] else lib.attrNames v;
  # The names a value declares, through mkIf (when true), mkMerge and the rest, should the
  # configuration still have them.
  names =
    v:
    if !(conditional v) then
      lib.attrNames v
    else if v._type == "if" then
      (if v.condition then names v.content else [ ])
    else if v._type == "merge" then
      lib.concatMap names v.contents
    else if v ? content then
      names v.content
    else
      [ ];
  # The function that made a conditional value, as written in the file.
  mkName =
    v:
    let
      p = v.priority or null;
    in
    {
      "if" = "mkIf";
      merge = "mkMerge";
      override =
        if p == 50 then
          "mkForce"
        else if p == 1000 then
          "mkDefault"
        else
          "mkOverride";
      order =
        if p == 500 then
          "mkBefore"
        else if p == 1500 then
          "mkAfter"
        else
          "mkOrder";
    }
    .${v._type} or v._type;

  # What a file of the folder declares, read from the file itself, called with the arguments
  # NixOS gives a module (args, a module's own): the configuration has no mkIf and the like left,
  # and taking the names from it to decide the configuration would be a loop.
  declares =
    args: path:
    let
      f = import path;
      m =
        if lib.isFunction f then
          f (
            args // lib.mapAttrs (arg: _: args.${arg} or args.config._module.args.${arg}) (lib.functionArgs f)
          )
        else
          f;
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
      # The containers whose file says whether they start at boot: the file decides it then.
      startSet = lib.filter (n: builtins.isAttrs containers.${n} && containers.${n} ? autoStart) (
        plainNames containers
      );
      # The function hiding what the file declares, if one does.
      wrapper = if wrapped == [ ] then null else mkName (lib.head wrapped);
    };
}
