# The settings the configuration sets: a channel whose secret only root reads reaches the app as a
# credential, a test goes out through it to a webhook on the machine, and nothing changes them, a
# settings.yaml left there included. On a machine without them, a channel in settings.yaml, in the
# state folder as there is no folder of files, with its secret's file. A container that keeps
# failing alerts by systemd's count of its restarts.
self:
{ pkgs, ... }:
let
  image = import ./image.nix pkgs;
  # Keeps the body and the Authorization of each POST it gets, one per line.
  hook = pkgs.writeText "hook.py" ''
    import http.server

    class Hook(http.server.BaseHTTPRequestHandler):
        def do_POST(self):
            body = self.rfile.read(int(self.headers["Content-Length"]))
            with open("/var/lib/hook/bodies", "ab") as f:
                f.write(body + b"\n")
            with open("/var/lib/hook/authorizations", "a") as f:
                f.write(str(self.headers["Authorization"]) + "\n")
            self.send_response(200)
            self.end_headers()

    http.server.HTTPServer(("127.0.0.1", 8080), Hook).serve_forever()
  '';
  common = {
    imports = [ self.nixosModules.default ];
    services.nixdeck = {
      enable = true;
      auth = "none";
    };
    environment.etc.hook-authorization = {
      text = "Bearer s3cr3t-t0ken";
      mode = "0600";
    };
    systemd.services.hook = {
      wantedBy = [ "multi-user.target" ];
      serviceConfig = {
        ExecStart = "${pkgs.python3}/bin/python3 ${hook}";
        StateDirectory = "hook";
      };
    };
    environment.systemPackages = [ pkgs.curl ];
  };
in
{
  name = "nixdeck-alerts";

  nodes.byfile = common;
  nodes.machine = {
    imports = [ common ];
    services.nixdeck.settings = {
      images.update.on = true;
      alerts.channels.hook = {
        service = "generic";
        url = "http://127.0.0.1:8080/hook";
        authorizationFile = "/etc/hook-authorization";
      };
    };
    virtualisation.memorySize = 1536;
    virtualisation.oci-containers = {
      backend = "docker";
      # Slow enough that systemd does not give up on it.
      containers.crasher = {
        image = "ticker:latest";
        imageFile = image;
        autoStart = false;
        cmd = [
          "sh"
          "-c"
          "sleep 3; exit 1"
        ];
      };
    };
  };

  testScript = ''
    import json

    start_all()
    for m in (machine, byfile):
        m.wait_for_unit("nixdeck.service")
        m.wait_for_unit("hook.service")
        m.wait_for_open_port(9898)
        m.wait_for_open_port(8080)
    api = "http://127.0.0.1:9898/api"

    def code(m, args):
        return m.succeed(f"curl -s -o /dev/null -w '%{{http_code}}' -H 'Content-Type: application/json' {args}")

    def channel(m):
        out = m.succeed(f"curl -sf {api}/alerts")
        assert "s3cr3t" not in out and "/etc/hook" not in out and "/run/cred" not in out, out
        [c] = json.loads(out)["channels"]
        assert c["name"] == "hook" and c["locked"] == ["authorization"], c
        return c["id"]

    def sends(m):
        got = code(m, f"""-d '{{"id":"{channel(m)}"}}' {api}/alerts/test""")
        assert got == "200", got
        m.wait_until_succeeds("test -s /var/lib/hook/bodies")
        body = json.loads(m.succeed("head -1 /var/lib/hook/bodies"))
        assert body["message"] == "IT'S ALIVE!", body
        m.succeed("grep -Fx 'Bearer s3cr3t-t0ken' /var/lib/hook/authorizations")

    with subtest("sends through a channel the configuration sets, its secret only root's"):
        sends(machine)

    with subtest("takes the configuration's settings, not those of a settings.yaml, and keeps them"):
        machine.succeed("test ! -e /var/lib/nixdeck/settings.yaml")
        machine.succeed("echo nope > /var/lib/nixdeck/settings.yaml && systemctl restart nixdeck.service")
        machine.wait_for_open_port(9898)
        schedule = json.loads(machine.succeed(f"curl -sf {api}/updates/schedule"))
        assert schedule["update"] == {"on": True, "at": "05:00"}, schedule
        got = code(machine, f"-X PUT -d '{json.dumps(schedule)}' {api}/updates/schedule")
        assert got == "409", got
        got = code(machine, f"-X DELETE {api}/alerts/channels/{channel(machine)}")
        assert got == "409", got
        machine.succeed("test $(cat /var/lib/nixdeck/settings.yaml) = nope")

    with subtest("sends to a channel of settings.yaml, its secret read from its file"):
        settings = "/var/lib/nixdeck/settings.yaml"
        byfile.succeed(f"test -f {settings}", "chmod 0644 /etc/hook-authorization")
        hook = {"service": "generic", "url": "http://127.0.0.1:8080/hook", "authorizationFile": "/etc/hook-authorization"}
        # JSON is YAML.
        text = json.dumps({"alerts": {"channels": {"hook": hook}}})
        byfile.succeed(f"echo '{text}' > {settings}")
        byfile.wait_until_succeeds(f"curl -sf {api}/alerts | grep -F '\"name\":\"hook\"'", timeout=20)
        sends(byfile)

    with subtest("alerts on a container that keeps restarting"):
        machine.succeed("systemctl start docker-crasher.service")
        machine.wait_until_succeeds("grep -F 'crasher keeps restarting' /var/lib/hook/bodies", timeout=240)
  '';
}
