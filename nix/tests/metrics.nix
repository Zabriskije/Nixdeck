# The real numbers: the machine's and a container's under each engine, through the module as a
# user would set it up.
self:
{ pkgs, ... }:
let
  image = import ./image.nix pkgs;

  node = backend: {
    imports = [ self.nixosModules.default ];
    services.sysdeck.enable = true;
    environment.systemPackages = [ pkgs.curl ];
    virtualisation.memorySize = 1536;

    systemd.services.busy = {
      wantedBy = [ "multi-user.target" ];
      serviceConfig.ExecStart = "${pkgs.coreutils}/bin/sha256sum /dev/zero";
    };

    virtualisation.oci-containers = {
      inherit backend;
      containers.ticker = {
        image = "ticker:latest";
        imageFile = image;
      };
    };
  };
in
{
  name = "sysdeck-metrics";

  nodes.docker = node "docker";
  nodes.podman = node "podman";

  testScript = ''
    import json
    import time

    def stats(machine):
        out = machine.succeed("curl -sN --max-time 6 http://127.0.0.1:9898/api/events || true")
        lines = out.splitlines()
        found = None
        for i, line in enumerate(lines):
            if line == "event: stats":
                found = json.loads(lines[i + 1].removeprefix("data: "))
        assert found is not None, out
        return found

    def until(machine, check, what):
        for _ in range(30):
            s = stats(machine)
            if check(s):
                return s
            time.sleep(2)
        raise Exception(f"{machine.name}: {what}: {json.dumps(s)}")

    start_all()
    for machine, backend in [(docker, "docker"), (podman, "podman")]:
        unit = f"{backend}-ticker.service"
        machine.wait_for_unit(unit)
        machine.wait_for_unit("sysdeck.service")
        machine.wait_for_open_port(9898)

        with subtest(f"{backend}: the machine"):
            info = json.loads(machine.succeed("curl -sf http://127.0.0.1:9898/api/system"))
            assert info["hostname"] == backend, info
            assert info["os"].startswith("NixOS"), info
            assert info["threads"] >= 1 and info["cpu"], info
            s = until(machine, lambda s: s["system"]["cpu"] > 0, "no system CPU")
            assert 0 < s["system"]["memory"] < s["system"]["memoryTotal"], s["system"]
            assert s["system"]["diskTotal"] > 0, s["system"]

        with subtest(f"{backend}: a container, through the engine's socket"):
            s = until(
                machine,
                lambda s: s["units"].get(unit, {}).get("memory", 0) > 0 and "net" in s["units"][unit],
                f"{unit} not measured",
            )
            assert s["containers"]["running"] == 1 and s["containers"]["total"] == 1, s["containers"]
            assert "busy.service" not in s["units"], s["units"]
  '';
}
