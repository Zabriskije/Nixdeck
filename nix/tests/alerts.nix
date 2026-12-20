# A channel the configuration declares: its URL reaches the app as a credential, the API shows
# the channel without it, and a test goes out through it to a webhook on the machine.
self:
{ pkgs, ... }:
let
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
    systemd.services.hook = {
      wantedBy = [ "multi-user.target" ];
      serviceConfig = {
        ExecStart = "${pkgs.python3}/bin/python3 ${hook}";
        StateDirectory = "hook";
      };
    };
    environment.systemPackages = [ pkgs.curl ];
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
            f"curl -s -o /dev/null -w '%{{http_code}}' -H 'Content-Type: application/json' "
            + f"""-d '{{"id":"{channels[0]["id"]}"}}' {api}/alerts/test"""
        )
        assert code == "200", code
        machine.wait_until_succeeds("test -s /var/lib/hook/bodies")
        body = json.loads(machine.succeed("head -1 /var/lib/hook/bodies"))
        assert body["message"] == "Alerts reach this channel.", body

    with subtest("refuses to change it"):
        code = machine.succeed(
            f"curl -s -o /dev/null -w '%{{http_code}}' -X DELETE {api}/alerts/channels/{channels[0]['id']}"
        )
        assert code == "404", code
  '';
}
