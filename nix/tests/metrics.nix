# Under each engine, through the module as a user would set it up: the real numbers, the
# machine's and a container's, and how a container that ignores the stop signal stops.
self:
{ pkgs, ... }:
let
  image = import ./image.nix pkgs;
  password = import ./password.nix;

  node = backend: {
    imports = [ self.nixosModules.default ];
    services.nixdeck.enable = true;
    # Readable by root only, as a secret would be.
    services.nixdeck.passwordHashFile = "/etc/nixdeck-password";
    environment.etc."nixdeck-password" = {
      text = password.hash;
      mode = "0400";
    };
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
      containers.stubborn = {
        image = "ticker:latest";
        imageFile = image;
        cmd = [
          "sh"
          "-c"
          "while true; do sleep 1; done"
        ];
        extraOptions = [ "--stop-timeout=1" ];
      };
    };
  };
in
{
  name = "nixdeck-metrics";

  nodes.docker = node "docker";
  nodes.podman = node "podman";

  testScript = ''
    import json
    import time
    ${password.signIn}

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
        machine.wait_for_unit("nixdeck.service")
        machine.wait_for_open_port(9898)
        sign_in(machine)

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
                lambda s: s["units"].get(unit, {}).get("memory", 0) > 0
                and "net" in s["units"][unit]
                and s["containers"]["running"] == 2,
                f"{unit} not measured, or not both containers",
            )
            assert s["containers"]["total"] == 2, s["containers"]
            assert "busy.service" not in s["units"], s["units"]

        with subtest(f"{backend}: the history outlives a restart"):
            def first():
                out = machine.succeed("curl -sN --max-time 3 http://127.0.0.1:9898/api/events || true")
                lines = out.splitlines()
                return json.loads(lines[lines.index("event: history") + 1].removeprefix("data: "))[0]["t"]

            before = first()
            machine.succeed("systemctl restart nixdeck.service")
            machine.wait_for_open_port(9898)
            assert first() == before, before
            machine.fail("test -e /var/lib/nixdeck/history.json")

        stubborn = f"{backend}-stubborn.service"
        machine.wait_for_unit(stubborn)

        with subtest(f"{backend}: killed to stop, it counts as stopped"):
            machine.succeed(f"systemctl stop {stubborn}")
            state = machine.succeed(f"systemctl is-active {stubborn} || true").strip()
            assert state == "inactive", state
            machine.succeed(f"systemctl start {stubborn}")
            # The service is up before the engine has made the container.
            machine.wait_until_succeeds(f"{backend} inspect -f '{{{{.State.Running}}}}' stubborn | grep -q true")

        with subtest(f"{backend}: killed without a stop, it restarts"):
            machine.succeed(f"{backend} kill stubborn")
            machine.wait_until_succeeds(f"test $(systemctl show -P NRestarts {stubborn}) -ge 1", timeout=60)
            machine.wait_for_unit(stubborn)
  '';
}
