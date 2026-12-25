# A channel the configuration declares: its URL reaches the app as a credential, the API shows
# the channel without it, and a test goes out through it to a webhook on the machine. One in
# settings.yaml, in the state folder as there is no folder of files, with its secret's file. A
# container that keeps failing alerts by systemd's count of its restarts.
self:
{ pkgs, ... }:
let
  image = import ./image.nix pkgs;
  # Keeps the body of each POST it gets, one per line.
  hook = pkgs.writeText "hook.py" ''
    import http.server

    class Hook(http.server.BaseHTTPRequestHandler):
        def do_POST(self):
            body = self.rfile.read(int(self.headers["Content-Length"]))
            with open("/var/lib/hook/bodies", "ab") as f:
                f.write(body + b"\n")
            self.send_response(200)
            self.end_headers()

    http.server.HTTPServer(("127.0.0.1", 8080), Hook).serve_forever()
  '';
in
{
  name = "sysdeck-alerts";

  nodes.machine = {
    imports = [ self.nixosModules.default ];
    services.sysdeck = {
      enable = true;
      auth = "none";
      alertChannels.hook.urlFile = "/etc/sysdeck-hook";
    };
    environment.etc.sysdeck-hook = {
      text = "generic://127.0.0.1:8080/hook?disabletls=yes&template=json&@Authorization=Bearer+s3cr3t-t0ken";
      mode = "0600";
    };
    environment.etc.hook-authorization.text = "Bearer s3cr3t-t0ken";
    systemd.services.hook = {
      wantedBy = [ "multi-user.target" ];
      serviceConfig = {
        ExecStart = "${pkgs.python3}/bin/python3 ${hook}";
        StateDirectory = "hook";
      };
    };
    environment.systemPackages = [ pkgs.curl ];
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
    machine.wait_for_unit("sysdeck.service")
    machine.wait_for_unit("hook.service")
    machine.wait_for_open_port(9898)
    machine.wait_for_open_port(8080)
    api = "http://127.0.0.1:9898/api"

    with subtest("shows the declared channel, without its secret"):
        out = machine.succeed(f"curl -sf {api}/alerts")
        assert "s3cr3t" not in out, out
        channels = json.loads(out)["channels"]
        assert [(c["name"], c["declared"]) for c in channels] == [("hook", True)], channels

    with subtest("sends a test through it"):
        code = machine.succeed(
            "curl -s -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' "
            + f"""-d '{{"id":"{channels[0]["id"]}"}}' {api}/alerts/test"""
        )
        assert code == "200", code
        machine.wait_until_succeeds("test -s /var/lib/hook/bodies")
        body = json.loads(machine.succeed("head -1 /var/lib/hook/bodies"))
        assert body["message"] == "IT'S ALIVE!", body

    with subtest("refuses to change it"):
        code = machine.succeed(
            f"curl -s -o /dev/null -w '%{{http_code}}' -X DELETE {api}/alerts/channels/{channels[0]['id']}"
        )
        assert code == "404", code

    with subtest("sends to a channel of settings.yaml, its secret read from its file"):
        settings = "/var/lib/sysdeck/settings.yaml"
        machine.succeed(f"test -f {settings}")
        channel = {"service": "generic", "url": "http://127.0.0.1:8080/hook", "authorizationFile": "/etc/hook-authorization"}
        # JSON is YAML.
        text = json.dumps({"alerts": {"channels": {"mine": channel}}})
        machine.succeed(f"echo '{text}' > {settings}")
        machine.wait_until_succeeds(f"curl -sf {api}/alerts | grep -F '\"name\":\"mine\"'", timeout=20)
        out = machine.succeed(f"curl -sf {api}/alerts")
        assert "s3cr3t" not in out and "/etc/hook" not in out, out
        mine = json.loads(out)["channels"][0]
        assert mine["name"] == "mine" and mine["locked"] == ["authorization"], mine
        code = machine.succeed(
            "curl -s -o /dev/null -w '%{http_code}' -H 'Content-Type: application/json' "
            + f"""-d '{{"id":"{mine["id"]}"}}' {api}/alerts/test"""
        )
        assert code == "200", code
        machine.wait_until_succeeds("test $(wc -l < /var/lib/hook/bodies) -ge 2")

    with subtest("alerts on a container that keeps restarting"):
        machine.succeed("systemctl start docker-crasher.service")
        machine.wait_until_succeeds("grep -F 'crasher keeps restarting' /var/lib/hook/bodies", timeout=240)
  '';
}
