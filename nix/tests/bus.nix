# The real Bus against a real systemd, as the module runs it: unprivileged, showing only the
# containers' services, acting on them through polkit.
self:
{ pkgs, ... }:
let
  image = import ./image.nix pkgs;
  # An image no container declares, for a prune to remove.
  spare = pkgs.dockerTools.buildImage {
    name = "spare";
    tag = "1";
    copyToRoot = [ pkgs.busybox ];
    config.Cmd = [ "true" ];
  };
  password = import ./password.nix;
in
{
  name = "nixdeck-bus";

  nodes.machine =
    { pkgs, ... }:
    {
      imports = [ self.nixosModules.default ];
      services.nixdeck.enable = true;
      services.nixdeck.passwordHash = password.hash;
      environment.systemPackages = [ pkgs.curl ];
      virtualisation.memorySize = 1536;

      virtualisation.oci-containers = {
        backend = "docker";
        containers.ticker = {
          image = "ticker:latest";
          imageFile = image;
        };
        # Not started with the machine: systemd may let its service go, and it is still listed.
        containers.idle = {
          image = "ticker:latest";
          imageFile = image;
          autoStart = false;
        };
      };

      # Not a container: never shown, never run.
      systemd.services.sample = {
        wantedBy = [ "multi-user.target" ];
        serviceConfig.ExecStart = "${pkgs.coreutils}/bin/sleep infinity";
      };
    };

  testScript = ''
    import json
    ${password.signIn}

    machine.wait_for_unit("docker-ticker.service")
    machine.wait_for_unit("sample.service")
    machine.wait_for_unit("nixdeck.service")
    machine.wait_for_open_port(9898)

    def code(args):
        return machine.succeed(f"curl -s -o /dev/null -w '%{{http_code}}' {args}")

    with subtest("asks for the password"):
        assert code("http://127.0.0.1:9898/api/units") == "401"
        assert code("-d '{\"password\":\"nope\"}' http://127.0.0.1:9898/api/login") == "401"
        sign_in(machine)
        assert code("http://127.0.0.1:9898/api/units") == "200"

    with subtest("keeps the sign-in through a restart"):
        machine.succeed("systemctl restart nixdeck.service")
        machine.wait_for_open_port(9898)
        assert code("http://127.0.0.1:9898/api/units") == "200"
        mode = machine.succeed("stat -c '%a' /var/lib/private/nixdeck/sessions.json").strip()
        assert mode == "600", mode

    def wait_event(event, name, active=None):
        pattern = f'"name":"{name}"' + (f'.*"active":"{active}"' if active else "")
        machine.wait_until_succeeds(
            f"grep -A1 '^event: {event}$' /tmp/events | grep -qE '{pattern}'", timeout=30
        )

    def act(name, action):
        return machine.succeed(
            f"curl -s -o /dev/null -w '%{{http_code}}' -X POST http://127.0.0.1:9898/api/units/{name}/{action}"
        )

    # A service is active before its container runs: stopped in between, Docker stops nothing, the
    # container starts all the same and the service waits for it to end.
    def wait_running(container):
        machine.wait_until_succeeds(
            f"docker inspect -f '{{{{.State.Running}}}}' {container} | grep -x true", timeout=90
        )

    with subtest("lists the containers and nothing else"):
        units = json.loads(machine.succeed("curl -sf http://127.0.0.1:9898/api/units"))
        state = {u["name"]: u["active"] for u in units}
        assert state == {"docker-idle.service": "inactive", "docker-ticker.service": "active"}, units

    machine.succeed("systemd-run --unit=watch curl -sN -b /tmp/jar -o /tmp/events http://127.0.0.1:9898/api/events")

    with subtest("sends the list first"):
        wait_event("snapshot", "docker-ticker.service", "active")

    # Reading a stopped service systemd let go of loads it, which must not lead to reading it again.
    with subtest("leaves a stopped container alone"):
        machine.sleep(5)
        machine.fail("grep -A1 '^event: unit$' /tmp/events | grep -q docker-idle")

    with subtest("follows a stop and a start, and nothing else"):
        machine.succeed("systemd-run --unit=fresh sleep 600")
        wait_running("ticker")
        machine.succeed("systemctl stop docker-ticker.service")
        wait_event("unit", "docker-ticker.service", "inactive")
        machine.succeed("systemctl start docker-ticker.service")
        wait_event("unit", "docker-ticker.service", "active")
        machine.succeed("systemctl stop fresh.service sample.service && systemctl start sample.service")
        machine.fail("grep -qE 'fresh|sample' /tmp/events")

    # Docker under several VMs at once can take a while to stop and start a container.
    with subtest("stops, starts and restarts through polkit"):
        wait_running("ticker")
        assert act("docker-ticker.service", "stop") == "202"
        machine.wait_until_fails("systemctl is-active docker-ticker.service", timeout=90)
        assert act("docker-ticker.service", "start") == "202"
        machine.wait_until_succeeds("systemctl is-active docker-ticker.service", timeout=90)
        wait_running("ticker")
        pid = machine.succeed("systemctl show -P MainPID docker-ticker.service")
        assert act("docker-ticker.service", "restart") == "202"
        machine.wait_until_succeeds(
            f"test $(systemctl show -P MainPID docker-ticker.service) != {pid}", timeout=90
        )
        assert act("docker-idle.service", "start") == "202"
        machine.wait_until_succeeds("systemctl is-active docker-idle.service", timeout=60)
        wait_event("unit", "docker-idle.service", "active")

    with subtest("streams a container's log, and no other service's"):
        out = machine.succeed(
            "curl -sN -b /tmp/jar --max-time 4 'http://127.0.0.1:9898/api/units/docker-ticker.service/logs' || true"
        )
        assert out.startswith("event: past") and '"msg":"tick"' in out, out[:500]
        cursor = json.loads(out.split("data: ", 1)[1].split("\n", 1)[0])["lines"][-1]["c"]
        older = json.loads(machine.succeed(
            f"curl -sf -b /tmp/jar -G --data-urlencode 'cursor={cursor}' "
            + "'http://127.0.0.1:9898/api/units/docker-ticker.service/logs/older'"
        ))
        assert older["lines"] and older["lines"][-1]["c"] != cursor, older
        assert code("-b /tmp/jar http://127.0.0.1:9898/api/units/sample.service/logs") == "404"

    with subtest("refuses what is not a container's service"):
        assert act("sample.service", "stop") == "404"
        assert act("nope.service", "start") == "404"
        assert act("docker-ticker.service", "mask") == "404"
        machine.succeed("systemctl is-active sample.service")

    with subtest("polkit allows the app nothing more"):
        as_app = "systemd-run --wait --pipe -p DynamicUser=yes -p User=nixdeck systemctl --no-ask-password"
        wait_running("ticker")
        machine.succeed(f"{as_app} restart docker-ticker.service")
        machine.fail(f"{as_app} stop sample.service")
        machine.fail(f"{as_app} kill docker-ticker.service")
        machine.fail(f"{as_app} disable docker-ticker.service")
        machine.fail(f"{as_app} start sysinit.target")
        machine.fail(
            "systemd-run --wait --pipe -p DynamicUser=yes -p User=other systemctl --no-ask-password stop docker-ticker.service"
        )
        machine.succeed("systemctl is-active sample.service")

    with subtest("sends the list again after a reload"):
        machine.succeed("systemctl daemon-reload")
        machine.wait_until_succeeds("test $(grep -c '^event: snapshot$' /tmp/events) -ge 2", timeout=30)

    # Stopped, a container is gone, and its image used by none: a declared one's stays all the same.
    with subtest("prunes only the images no container needs"):
        machine.succeed("docker load -i ${spare}")
        wait_running("ticker")
        wait_running("idle")
        machine.succeed("systemctl stop docker-ticker.service docker-idle.service")
        machine.wait_until_succeeds('test -z "$(docker ps -aq)"', timeout=90)
        prunable = json.loads(machine.succeed("curl -sf -b /tmp/jar http://127.0.0.1:9898/api/images/prunable"))
        assert [p.get("name") for p in prunable] == ["spare:1"], prunable
        ids = json.dumps({"ids": [p["id"] for p in prunable]})
        machine.succeed(f"curl -sf -b /tmp/jar -d '{ids}' http://127.0.0.1:9898/api/images/prune")
        machine.fail("docker image inspect spare:1")
        machine.succeed("docker image inspect ticker:latest")

    with subtest("prunes the build cache only once told to"):
        machine.succeed("mkdir /tmp/build && head -c 3M /dev/urandom > /tmp/build/data")
        machine.succeed("printf 'FROM scratch\\nCOPY data /data\\n' > /tmp/build/Dockerfile")
        machine.succeed("docker build -t built:1 /tmp/build && docker image rm built:1")
        listed = "curl -sf -b /tmp/jar http://127.0.0.1:9898/api/images/prunable"
        assert json.loads(machine.succeed(listed)) == [], machine.succeed(listed)
        schedule = json.loads(machine.succeed("curl -sf -b /tmp/jar http://127.0.0.1:9898/api/updates/schedule"))
        schedule["removeBuildCache"] = True
        machine.succeed(f"curl -sf -b /tmp/jar -X PUT -d '{json.dumps(schedule)}' http://127.0.0.1:9898/api/updates/schedule")
        cache = json.loads(machine.succeed(listed))
        assert [p["id"] for p in cache] == ["build-cache:docker"] and cache[0]["size"] >= 3 * 1000**2, cache
        freed = json.loads(machine.succeed("curl -sf -b /tmp/jar -d '{\"ids\":[\"build-cache:docker\"]}' http://127.0.0.1:9898/api/images/prune"))
        assert freed["freed"] >= 3 * 1000**2, freed
        assert json.loads(machine.succeed(listed)) == [], machine.succeed(listed)
  '';
}
