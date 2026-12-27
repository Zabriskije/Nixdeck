# The ways to sign in that the other tests do not use: a password chosen in the browser, with the
# code from the log, the proxy's in front, and none at all; and the firewall opened only when asked.
self:
{ pkgs, ... }:
let
  common = {
    imports = [ self.nixosModules.default ];
    services.sysdeck.enable = true;
    environment.systemPackages = [ pkgs.curl ];
  };
in
{
  name = "sysdeck-auth";

  nodes.chosen = common;
  nodes.nologin = {
    imports = [ common ];
    # On every address, but its port not opened: not reached from the other machines.
    services.sysdeck = {
      auth = "none";
      listen = "0.0.0.0:9898";
    };
  };
  # Reached from another machine too, which is no proxy: the header is not believed from there.
  nodes.proxied = {
    imports = [ common ];
    services.sysdeck = {
      auth = "proxy";
      listen = "0.0.0.0:9898";
      openFirewall = true;
      trustedProxies = [ "127.0.0.1" ];
      proxyUsers = [ "alice" ];
      proxyLogoutUrl = "https://auth.example/logout";
    };
  };

  testScript = ''
    import json

    start_all()
    for m in (chosen, nologin, proxied):
        m.wait_for_unit("sysdeck.service")
        m.wait_for_open_port(9898)

    api = "http://127.0.0.1:9898/api"

    def code(m, args):
        return m.succeed(f"curl -s -o /dev/null -w '%{{http_code}}' {args}")

    def post(m, path, body, jar="/tmp/jar"):
        return code(m, f"-b {jar} -c {jar} -H 'Content-Type: application/json' -d '{json.dumps(body)}' {api}/{path}")

    def setup_code():
        return chosen.succeed(
            "journalctl -u sysdeck -o cat | grep -o 'enter code [A-Z0-9-]*' | tail -1 | cut -d' ' -f3"
        ).strip()

    def session(m, jar="/tmp/jar"):
        return json.loads(m.succeed(f"curl -sf -b {jar} {api}/session"))

    with subtest("asks for none when told so"):
        assert code(nologin, f"{api}/units") == "200"
        assert session(nologin) == {"auth": "none", "setup": False, "signedIn": True}
        nologin.succeed("journalctl -u sysdeck -o cat | grep 'authentication disabled' >/dev/null")

    with subtest("has the command that hashes a password"):
        out = nologin.succeed("echo testtest | sysdeck hash-password")
        assert out.startswith("$argon2id$"), out

    with subtest("serves the front end the package built"):
        nologin.succeed("curl -sf http://127.0.0.1:9898/ | grep '/_app/immutable/' >/dev/null")

    with subtest("believes the proxy in front, and only it"):
        assert code(proxied, f"-H 'Remote-User: alice' {api}/units") == "200"
        assert code(proxied, f"{api}/units") == "401"
        assert code(proxied, f"-H 'Remote-User: bob' {api}/units") == "401"
        assert code(chosen, "-H 'Remote-User: alice' http://proxied:9898/api/units") == "401"
        state = json.loads(proxied.succeed(f"curl -sf -H 'Remote-User: alice' {api}/session"))
        assert state == {
            "auth": "proxy",
            "setup": False,
            "signedIn": True,
            "user": "alice",
            "logout": "https://auth.example/logout",
        }, state

    with subtest("opens its port in the firewall only when asked"):
        assert code(chosen, "http://proxied:9898/api/health") == "200"
        chosen.fail("curl -sf --max-time 5 http://nologin:9898/api/health")

    with subtest("has the password chosen with the code from the log"):
        assert session(chosen) == {"auth": "browser", "setup": True, "signedIn": False}
        assert code(chosen, f"{api}/units") == "401"
        first = setup_code()
        assert len(first) == 14, first
        assert post(chosen, "setup", {"code": "AAAA-AAAA-AAAA", "password": "testtest"}) == "401"
        assert post(chosen, "setup", {"code": first, "password": "short"}) == "400"
        assert post(chosen, "setup", {"code": first, "password": "testtest"}) == "204"
        assert code(chosen, f"-b /tmp/jar {api}/units") == "200"
        assert post(chosen, "setup", {"code": first, "password": "other"}) == "409"
        mode = chosen.succeed("stat -c '%a' /var/lib/private/sysdeck/password").strip()
        assert mode == "600", mode

    with subtest("keeps it through a restart"):
        chosen.succeed("systemctl restart sysdeck.service")
        chosen.wait_for_open_port(9898)
        assert session(chosen) == {"auth": "browser", "setup": False, "signedIn": True}
        assert post(chosen, "login", {"password": "testtest"}, "/tmp/other") == "204"

    with subtest("changes it, signing the other browsers out"):
        assert post(chosen, "password", {"current": "nope", "password": "newpassword"}) == "403"
        assert post(chosen, "password", {"current": "testtest", "password": "newpassword"}) == "204"
        assert code(chosen, f"-b /tmp/jar {api}/units") == "200"
        assert code(chosen, f"-b /tmp/other {api}/units") == "401"
        assert post(chosen, "login", {"password": "testtest"}, "/tmp/third") == "401"
        assert post(chosen, "login", {"password": "newpassword"}, "/tmp/third") == "204"

    with subtest("shows where each browser comes from, past a trusted proxy"):
        chosen.succeed(f"curl -sf -b /tmp/third -H 'X-Forwarded-For: 203.0.113.9' {api}/units")
        ips = {s["current"]: s["ip"] for s in json.loads(chosen.succeed(f"curl -sf -b /tmp/jar {api}/sessions"))}
        assert ips == {True: "127.0.0.1", False: "203.0.113.9"}, ips

    with subtest("asks again once its file is gone"):
        chosen.succeed("rm /var/lib/private/sysdeck/password && systemctl restart sysdeck.service")
        chosen.wait_for_open_port(9898)
        assert session(chosen)["setup"]
        assert setup_code() != first
  '';
}
