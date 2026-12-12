# The real Bus against a real systemd, read as an unprivileged user.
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

      systemd.services.sysdeck = {
        wantedBy = [ "multi-user.target" ];
        serviceConfig = {
          ExecStart = pkgs.lib.getExe self.packages.${pkgs.stdenv.hostPlatform.system}.default;
          DynamicUser = true;
        };
      };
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

    with subtest("sends the list again after a reload"):
        machine.succeed("systemctl daemon-reload")
        machine.wait_until_succeeds("test $(grep -c '^event: snapshot$' /tmp/events) -ge 2", timeout=30)
  '';
}
