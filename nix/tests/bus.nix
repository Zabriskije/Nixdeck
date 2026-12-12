# The real Bus against a real systemd, as the module runs it: unprivileged, acting through polkit.
self:
{ pkgs, ... }:
{
  name = "sysdeck-bus";

  nodes.machine =
    { pkgs, ... }:
    {
      environment.systemPackages = [ pkgs.curl ];

      systemd.services.sample = {
        description = "Sample service";
        wantedBy = [ "multi-user.target" ];
        serviceConfig.ExecStart = "${pkgs.coreutils}/bin/sleep infinity";
      };

      imports = [ self.nixosModules.default ];
      services.sysdeck.enable = true;
    };

  testScript = ''
    import json

    machine.wait_for_unit("sample.service")
    machine.wait_for_unit("sysdeck.service")
    machine.wait_for_open_port(9898)

    def wait_event(event, name, active=None):
        pattern = f'"name":"{name}"' + (f'.*"active":"{active}"' if active else "")
        machine.wait_until_succeeds(
            f"grep -A1 '^event: {event}$' /tmp/events | grep -qE '{pattern}'", timeout=30
        )

    with subtest("lists the services"):
        units = json.loads(machine.succeed("curl -sf http://127.0.0.1:9898/api/units"))
        sample = next(u for u in units if u["name"] == "sample.service")
        assert sample["active"] == "active", sample

    machine.succeed("systemd-run --unit=watch curl -sN -o /tmp/events http://127.0.0.1:9898/api/events")

    with subtest("sends the list first"):
        wait_event("snapshot", "sample.service", "active")

    with subtest("follows a stop and a start"):
        machine.succeed("systemctl stop sample.service")
        wait_event("unit", "sample.service", "inactive")
        machine.succeed("systemctl start sample.service")
        wait_event("unit", "sample.service", "active")

    with subtest("sees a new service and its removal"):
        machine.succeed("systemd-run --unit=fresh sleep 600")
        wait_event("unit", "fresh.service", "active")
        machine.succeed("systemctl stop fresh.service")
        wait_event("removed", "fresh.service")

    def act(name, action):
        return machine.succeed(
            f"curl -s -o /dev/null -w '%{{http_code}}' -X POST http://127.0.0.1:9898/api/units/{name}/{action}"
        )

    with subtest("stops, starts and restarts through polkit"):
        assert act("sample.service", "stop") == "202"
        machine.wait_until_fails("systemctl is-active sample.service", timeout=30)
        assert act("sample.service", "start") == "202"
        machine.wait_until_succeeds("systemctl is-active sample.service", timeout=30)
        pid = machine.succeed("systemctl show -P MainPID sample.service")
        assert act("sample.service", "restart") == "202"
        machine.wait_until_succeeds(f"test $(systemctl show -P MainPID sample.service) != {pid}", timeout=30)

    with subtest("answers what systemd says"):
        assert act("nope.service", "start") == "404"
        assert act("sample.service", "mask") == "404"

    with subtest("polkit allows the app nothing more"):
        as_app = "systemd-run --wait --pipe -p DynamicUser=yes -p User=sysdeck systemctl --no-ask-password"
        machine.succeed(f"{as_app} restart sample.service")
        machine.fail(f"{as_app} kill sample.service")
        machine.fail(f"{as_app} start sysinit.target")
        machine.fail(f"{as_app} disable sample.service")
        machine.fail("systemd-run --wait --pipe -p DynamicUser=yes -p User=other systemctl --no-ask-password stop sample.service")

    with subtest("sends the list again after a reload"):
        machine.succeed("systemctl daemon-reload")
        machine.wait_until_succeeds("test $(grep -c '^event: snapshot$' /tmp/events) -ge 2", timeout=30)
  '';
}
