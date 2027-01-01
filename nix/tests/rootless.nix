# The containers of users' own Podman beside one of the machine's: seen, measured, updated and pruned
# each in its own engine, whether or not the user's systemd runs.
self:
{ pkgs, ... }:
let
  ticker = import ./image.nix pkgs;
  spare = pkgs.dockerTools.buildImage {
    name = "spare";
    tag = "1";
    copyToRoot = [ pkgs.busybox ];
    config.Cmd = [ "true" ];
  };
  # What a registry serves, before and after.
  app =
    version:
    pkgs.dockerTools.buildImage {
      name = "app";
      tag = version;
      copyToRoot = [ pkgs.busybox ];
      config = {
        Cmd = [
          "sh"
          "-c"
          "trap 'exit 0' TERM; while true; do sleep 1 & wait $!; done"
        ];
        Labels."org.opencontainers.image.version" = version;
      };
    };
  cert = pkgs.runCommand "registry-cert" { nativeBuildInputs = [ pkgs.openssl ]; } ''
    mkdir $out
    openssl req -x509 -newkey rsa:2048 -nodes -days 36500 -subj /CN=registry.test \
      -addext subjectAltName=DNS:registry.test -keyout $out/key.pem -out $out/cert.pem
  '';
in
{
  name = "nixdeck-rootless";

  nodes.machine = {
    imports = [ self.nixosModules.default ];
    services.nixdeck = {
      enable = true;
      auth = "none";
    };
    environment.systemPackages = [
      pkgs.curl
      pkgs.skopeo
    ];
    virtualisation.memorySize = 2048;
    virtualisation.diskSize = 4096;

    services.dockerRegistry.enable = true;
    services.nginx = {
      enable = true;
      clientMaxBodySize = "0";
      virtualHosts."registry.test" = {
        onlySSL = true;
        sslCertificate = "${cert}/cert.pem";
        sslCertificateKey = "${cert}/key.pem";
        locations."/".proxyPass = "http://127.0.0.1:5000";
      };
    };
    networking.hosts."127.0.0.1" = [ "registry.test" ];
    security.pki.certificateFiles = [ "${cert}/cert.pem" ];

    # Lingers, as the module has it.
    users.users.alice = {
      isNormalUser = true;
      uid = 1001;
    };
    # Neither a declared uid nor a systemd of their own.
    users.users.bob = {
      isNormalUser = true;
      linger = false;
    };

    virtualisation.oci-containers = {
      backend = "podman";
      containers.rooted = {
        image = "ticker:latest";
        imageFile = ticker;
      };
      containers.bot = {
        image = "ticker:latest";
        imageFile = ticker;
        podman.user = "bob";
      };
      # Started once the registry has its image.
      containers.web = {
        image = "registry.test/app:1";
        autoStart = false;
        podman.user = "alice";
        ports = [ "8080:80" ];
        extraOptions = [
          "--health-cmd=true"
          "--health-interval=2s"
        ];
      };
    };
  };

  testScript = ''
    import json
    import time

    api = "http://127.0.0.1:9898/api"

    def last(event):
        lines = machine.succeed(f"curl -sN --max-time 5 {api}/events || true").splitlines()
        found = [lines[i + 1] for i, line in enumerate(lines) if line == f"event: {event}"]
        assert found, lines
        return json.loads(found[-1].removeprefix("data: "))

    def until(event, check, what):
        for _ in range(20):
            got = last(event)
            if check(got):
                return got
            time.sleep(1)
        raise Exception(f"{what}: {json.dumps(got)}")

    def alice(cmd):
        return machine.succeed(f"su - alice -c '{cmd}'")

    def prunable():
        return json.loads(machine.succeed(f"curl -sf {api}/images/prunable"))

    machine.wait_for_unit("podman-rooted.service")
    machine.wait_for_unit("podman-bot.service")
    machine.wait_for_unit("nginx.service")
    machine.wait_for_open_port(5000)
    machine.wait_for_open_port(9898)
    machine.succeed("skopeo copy docker-archive:${app "1"} docker://registry.test/app:1")
    machine.succeed("systemctl start podman-web.service")

    with subtest("measures each container, whoever runs it"):
        s = until(
            "stats",
            lambda s: all(s["units"].get(f"podman-{n}.service", {}).get("memory", 0) > 0 for n in ["rooted", "bot", "web"])
            and "net" in s["units"]["podman-web.service"]
            and s.get("health", {}).get("podman-web.service", {}).get("status") == "healthy",
            "not all measured",
        )
        assert s["ports"]["podman-web.service"] == [{"port": 8080, "proto": "tcp"}], s["ports"]
        assert "engines" not in s, s["engines"]
        # The container alone: with Podman's own processes it would be tens of MB.
        assert s["units"]["podman-web.service"]["memory"] < 16 * 1000**2, s["units"]

    with subtest("only the app reaches a user's Podman"):
        sock = "/run/nixdeck-podman/alice.sock"
        probe = f"curl -sf --unix-socket {sock} http://d/_ping"
        machine.succeed(f"systemd-run --wait --pipe -p DynamicUser=yes -p SupplementaryGroups=nixdeck-podman {probe}")
        machine.fail(f"systemd-run --wait --pipe -p DynamicUser=yes {probe}")

    with subtest("updates the image in the user's Podman"):
        machine.succeed("skopeo copy docker-archive:${app "2"} docker://registry.test/app:1")
        machine.succeed(f"curl -sf -X POST {api}/updates/check")
        u = until("updates", lambda u: "podman-web.service" in u["units"], "no update found")
        assert u["units"]["podman-web.service"]["version"] == "2", u
        machine.succeed(f"curl -sf -X POST {api}/units/podman-web.service/update")
        until("updates", lambda u: u["units"] == {}, "not updated")
        label = "podman inspect -f \"{{index .Config.Labels \\\"org.opencontainers.image.version\\\"}}\" web"
        machine.wait_until_succeeds(f"su - alice -c '{label}' | grep -x 2", timeout=30)
        # The replaced one goes, and root's Podman never had either.
        machine.wait_until_succeeds("test $(su - alice -c 'podman images -q' | wc -l) -eq 1", timeout=30)
        machine.fail("podman image exists registry.test/app:1")

    with subtest("prunes one engine's image, not the other's same one"):
        machine.succeed("podman load -i ${spare}")
        alice("podman load -i ${spare}")
        listed = {p.get("user", ""): p for p in prunable()}
        assert {u: p["name"] for u, p in listed.items()} == {"": "localhost/spare:1", "alice": "localhost/spare:1"}, listed
        ids = json.dumps({"ids": [listed["alice"]["id"]]})
        machine.succeed(f"curl -sf -d '{ids}' {api}/images/prune")
        machine.fail("su - alice -c 'podman image exists spare:1'")
        machine.succeed("podman image exists spare:1")

    with subtest("says whose Podman does not answer, and keeps the others' numbers"):
        machine.succeed("systemctl stop nixdeck-podman-alice.socket nixdeck-podman-alice.service")
        s = until("stats", lambda s: s.get("engines"), "no engine said")
        assert [(e["user"], e["why"], e["units"]) for e in s["engines"]] == [("alice", "stopped", ["podman-web.service"])], s["engines"]
        assert s["unmeasured"] == {"podman-web.service": "engine"}, s["unmeasured"]
        machine.succeed("systemctl start nixdeck-podman-alice.socket")
        until("stats", lambda s: not s.get("engines"), "still not answering")

    with subtest("stops cleanly as the machine shuts down"):
        machine.shutdown()
        machine.start()
        machine.wait_for_unit("nixdeck.service")
        journal = machine.succeed("journalctl -b -1 --no-pager -u podman-web.service")
        assert "Stopped" in journal and "Failed with result" not in journal, journal
        machine.wait_for_unit("podman-bot.service")
        until("stats", lambda s: s["units"].get("podman-bot.service", {}).get("memory", 0) > 0, "not measured after a reboot")
  '';
}
