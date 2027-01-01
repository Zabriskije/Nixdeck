# The text of OPTIONS.md, from the module's own options: `just options` writes it.
let
  flake = builtins.getFlake "path:${toString ../.}";
  inherit (flake.inputs.nixpkgs) lib;
  system = lib.nixosSystem {
    system = "x86_64-linux";
    modules = [ flake.nixosModules.default ];
  };
  all = lib.filter (o: o.visible && !o.internal) (lib.optionAttrSetToDocList system.options.services.nixdeck);
  # What turns the app on comes first, the others by name.
  sorted = lib.partition (o: lib.last o.loc == "enable") all;

  oneLine = text: lib.concatStringsSep " " (lib.filter (s: s != "") (map lib.trim (lib.splitString "\n" text)));
  field = name: value: "- **${name}:** ${value}";
  code = text: "`${oneLine text}`";
  # A longer example has a block of its own.
  isLong = text: lib.stringLength (oneLine text) > 70;

  section =
    o:
    let
      name = lib.last o.loc;
      example = if name == "enable" then null else o.example.text or null;
    in
    ''
      ## `${name}`

      ${lib.trim o.description}

      ${lib.concatStringsSep "\n" (
        [ (field "Type" o.type) ]
        ++ lib.optional (o ? default) (field "Default" (code o.default.text))
        ++ lib.optional (example != null && !isLong example) (field "Example" (code example))
      )}
    ''
    + lib.optionalString (example != null && isLong example) ''
      - **Example:**

        ```nix
        ${lib.replaceStrings [ "\n" ] [ "\n  " ] (lib.trim example)}
        ```
    '';
in
''
  # Options

  Every option of `services.nixdeck`. Written by `just options` from [nix/module.nix](nix/module.nix): change them there.

''
+ lib.concatMapStringsSep "\n" section (sorted.right ++ sorted.wrong)
