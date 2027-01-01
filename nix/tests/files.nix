# Editing the folder's files and states and rebuilding, as the module sets it up with
# `nixdeck.lib.stacks`: the app runs as the folder's owner and starts the rebuild through
# polkit. The rebuild here only writes a line, or
# fails when asked to: a real one needs the flake on the machine.
self:
{ pkgs, lib, ... }:
let
  image = import ./image.nix pkgs;
in
{
  name = "nixdeck-files";

  nodes.machine =
    { pkgs, ... }:
    {
      imports = [
        self.nixosModules.default
        # On disk at /srv/repo/nix/tests/folder: copied there below, in a git repository whose
        # flake is in a subfolder of it.
        (self.lib.stacks ./folder)
      ];
      users.users.alice.isNormalUser = true;
      services.nixdeck = {
        enable = true;
        auth = "none";
        user = "alice";
        flake = "/srv/repo/nix";
      };
      systemd.services.nixdeck-rebuild.script = lib.mkForce ''
        echo rebuilding
        if [ -e /tmp/fail ]; then
          echo "error: it was asked to fail"
          exit 1
        fi
      '';
      environment.systemPackages = [
        pkgs.curl
        pkgs.git
      ];
      virtualisation.memorySize = 1536;

      virtualisation.oci-containers = {
        backend = "docker";
        # Declared here, not in the folder: shown and run, not edited. It needs a container of
        # the folder, which cannot be Disabled then.
        containers.other = {
          image = "ticker:latest";
          imageFile = image;
          dependsOn = [ "edited" ];
        };
      };
    };

  testScript = ''
    import json

    machine.succeed("mkdir -p /srv/repo/nix/tests && cp -r ${./folder} /srv/repo/nix/tests/folder")
    machine.succeed("git init -q /srv/repo && chown -R alice /srv/repo && chmod -R u+w /srv/repo")
    machine.wait_for_unit("docker-edited.service")
    # The app finds the folder from the repository at start: it did not exist yet.
    machine.succeed("systemctl restart nixdeck.service")
    machine.wait_for_unit("nixdeck.service")
    machine.wait_for_open_port(9898)

    def api(args):
        return machine.succeed(f"curl -s -w '\\n%{{http_code}}' {args}").rsplit("\n", 1)

    with subtest("runs as the folder's owner"):
        machine.succeed("ps -o user= -C nixdeck | grep -x alice")

    folder = "/srv/repo/nix/tests/folder"

    with subtest("makes settings.yaml in the folder, the owner's and known to git"):
        machine.succeed(f"stat -c '%U %a' {folder}/settings.yaml | grep -x 'alice 644'")
        machine.succeed("runuser -u alice -- git -C /srv/repo ls-files --error-unmatch nix/tests/folder/settings.yaml")

    with subtest("applies settings.yaml as it is changed by hand, and keeps the comments"):
        machine.succeed(f"printf '# mine\\nimages:\\n  update: {{ on: true, at: \"03:15\" }}\\n' > {folder}/settings.yaml")
        machine.wait_until_succeeds("curl -s http://127.0.0.1:9898/api/updates/schedule | grep -F '\"update\":{\"on\":true,\"at\":\"03:15\"}'", timeout=20)
        body, status = api("-X PUT -d '{\"units\":[\"docker-other.service\"],\"muted\":true}' http://127.0.0.1:9898/api/alerts/muted")
        assert status == "200", body
        text = machine.succeed(f"cat {folder}/settings.yaml")
        assert "# mine" in text and "03:15" in text and "muted: [other]" in text, text

    with subtest("imports the folder as nixdeck.json says"):
        for unit in ["docker-idle", "docker-one", "docker-front", "docker-back", "docker-network-pair", "pair.target"]:
            machine.fail(f"systemctl is-active {unit}")
        machine.fail("systemctl cat docker-off.service")
        machine.wait_for_unit("docker-own.service")

    with subtest("tells what each file of the folder is, and its state"):
        body, status = api("http://127.0.0.1:9898/api/folder")
        assert status == "200", status
        assert json.loads(body)["folder"] == folder, body
        files = {f["name"]: f for f in json.loads(body)["files"]}
        assert sorted(files) == ["cond.nix", "edited.nix", "idle.nix", "loose.nix", "off.nix", "own.nix", "pair.nix"], files
        expect = {
            "cond.nix": ("autostart", True, ["cond"], None, {"reason": "conditional", "mk": "mkIf"}, None),
            "edited.nix": ("autostart", True, ["edited"], None, None, [{"name": "other"}]),
            "idle.nix": ("manual", True, ["idle"], None, None, None),
            "loose.nix": ("manual", True, ["one", "two"], None, {"reason": "noGroup"}, None),
            "off.nix": ("disabled", False, [], None, None, None),
            "pair.nix": ("manual", True, ["back", "front"], "pair", None, None),
            "own.nix": ("autostart", True, ["own"], None, None, None),
        }
        for name, (state, built, containers, group, unmanaged, dependents) in expect.items():
            f = files[name]
            got = (f["state"], f["built"], sorted(f["containers"]), f.get("group"), f.get("unmanaged"), f.get("dependents"))
            assert got == (state, built, containers, group, unmanaged, dependents), (name, f)
            assert sorted(f["units"]) == [f"docker-{c}.service" for c in containers], (name, f)
        assert files["own.nix"]["ownStart"] == "autostart", files["own.nix"]
        assert "ownStart" not in files["idle.nix"], files["idle.nix"]

    with subtest("names what each container needs, in the folder or not"):
        body, _ = api("http://127.0.0.1:9898/api/units")
        needs = {u["name"]: u.get("needs") for u in json.loads(body)}
        assert needs["docker-front.service"] == ["docker-back.service"], needs
        assert needs["docker-other.service"] == ["docker-edited.service"], needs
        assert needs["docker-back.service"] is None, needs
        assert "docker-network-pair.service" not in needs, needs

    def rebuild(changes):
        body, status = api(f"-X POST -d '{json.dumps(changes)}' http://127.0.0.1:9898/api/rebuild")
        if status == "200":
            machine.succeed("curl -s -N --max-time 30 http://127.0.0.1:9898/api/rebuild")
        return body, status

    with subtest("reads a file of the folder by its name, and only those"):
        body, status = api("http://127.0.0.1:9898/api/folder/edited.nix")
        assert status == "200" and "containers.edited" in json.loads(body)["content"], body
        assert api("http://127.0.0.1:9898/api/folder/..%2Fflake.nix")[1] == "404"

    with subtest("refuses changes that would break the rebuild, and then writes none"):
        body, status = rebuild({"files": {"edited.nix": "# edited\n"}, "states": {"edited.nix": "disabled"}})
        assert status == "409" and json.loads(body)["dependents"] == ["other"], body
        body, status = rebuild({"states": {"loose.nix": "manual"}})
        assert status == "409" and json.loads(body)["unmanaged"] == "noGroup", body
        body, status = rebuild({"states": {"own.nix": "manual"}})
        assert status == "409" and json.loads(body)["file"] == "own.nix", body
        body, status = rebuild({"files": {"other.nix": ""}})
        assert status == "404" and json.loads(body)["file"] == "other.nix", body
        machine.fail(f"grep -x '# edited' {folder}/edited.nix")

    with subtest("writes the files and the states, then rebuilds"):
        body, status = rebuild({"files": {"edited.nix": "# edited\n"}, "states": {"idle.nix": "autostart"}})
        assert status == "200", body
        machine.succeed(f"grep -x '# edited' {folder}/edited.nix")
        machine.succeed(f"stat -c %U {folder}/edited.nix | grep -x alice")
        written = json.loads(machine.succeed(f"cat {folder}/nixdeck.json"))
        # own.nix sets autoStart itself: its Manual meant nothing, and goes.
        assert written == {"disabled": ["off.nix"], "manual": ["loose.nix", "pair.nix"]}, written
        machine.succeed(f"stat -c %U {folder}/nixdeck.json | grep -x alice")
        # A flake sees only what git knows.
        machine.succeed("runuser -u alice -- git -C /srv/repo ls-files --error-unmatch nix/tests/folder/nixdeck.json")

    with subtest("makes the folder's files known to git, but the hidden ones"):
        machine.succeed("runuser -u alice -- git -C /srv/repo ls-files --error-unmatch nix/tests/folder/cond.nix")
        machine.succeed(f"test -e {folder}/.hidden.nix")
        machine.fail("runuser -u alice -- git -C /srv/repo ls-files --error-unmatch nix/tests/folder/.hidden.nix")

    with subtest("creates a file in the folder, known to git, with a name Nix reads"):
        assert rebuild({"create": ["../out.nix"], "files": {"../out.nix": ""}})[1] == "400"
        assert rebuild({"create": ["idle.nix"], "files": {"idle.nix": ""}})[1] == "409"
        body, status = rebuild({"create": ["made.nix"], "files": {"made.nix": "{ ... }: { }\n"}})
        assert status == "200", body
        machine.succeed(f"stat -c %U {folder}/made.nix | grep -x alice")
        machine.succeed("runuser -u alice -- git -C /srv/repo ls-files --error-unmatch nix/tests/folder/made.nix")
        names = [f["name"] for f in json.loads(api("http://127.0.0.1:9898/api/folder")[0])["files"]]
        assert "made.nix" in names, names

    with subtest("names each container's file in the folder"):
        body, status = api("http://127.0.0.1:9898/api/files")
        assert status == "200", status
        files = json.loads(body)["files"]
        assert files == {
            f"docker-{name}.service": f"{folder}/{file}.nix"
            for name, file in [("cond", "cond"), ("edited", "edited"), ("idle", "idle"), ("one", "loose"), ("two", "loose"), ("front", "pair"), ("back", "pair"), ("own", "own")]
        }, files

    with subtest("checks a file's text with Nix's parser"):
        body, status = api("-X POST -d '{\"content\":\"{ a = 1; }\"}' http://127.0.0.1:9898/api/check")
        assert status == "200" and json.loads(body) == {"problem": None}, body
        body, status = api("-X POST -d '{\"content\":\"{ a = 1 }\"}' http://127.0.0.1:9898/api/check")
        problem = json.loads(body)["problem"]
        assert status == "200" and problem["line"] == 1 and problem["column"] == 9, body
        assert "unexpected" in problem["message"], body

    with subtest("rebuilds, and says how it went"):
        body, status = api("-X POST http://127.0.0.1:9898/api/rebuild")
        assert status == "200" and json.loads(body)["state"] == "running", body
        stream = machine.succeed("curl -s -N --max-time 30 http://127.0.0.1:9898/api/rebuild")
        assert "rebuilding" in stream, stream
        assert '"state":"succeeded"' in stream, stream

        machine.succeed("touch /tmp/fail")
        api("-X POST http://127.0.0.1:9898/api/rebuild")
        stream = machine.succeed("curl -s -N --max-time 30 http://127.0.0.1:9898/api/rebuild")
        assert "asked to fail" in stream, stream
        assert '"state":"failed"' in stream, stream

    with subtest("still runs the containers through polkit"):
        status = api("-X POST http://127.0.0.1:9898/api/units/docker-other.service/restart")[1]
        assert status == "202", status

    with subtest("runs a group by its target, through polkit, and reads its containers' logs together"):
        status = api("-X POST http://127.0.0.1:9898/api/units/pair.target/start")[1]
        assert status == "202", status
        machine.wait_for_unit("docker-front.service")
        machine.wait_for_unit("docker-back.service")
        machine.wait_until_succeeds("journalctl -u docker-front.service -u docker-back.service | grep -c tick | grep -v '^[0-3]$'")
        stream = machine.succeed("curl -s -N --max-time 5 http://127.0.0.1:9898/api/units/pair.target/logs || true")
        for unit in ["docker-front.service", "docker-back.service"]:
            assert f'"u":"{unit}"' in stream, stream
        # Only the groups the app manages, not any target.
        assert api("-X POST http://127.0.0.1:9898/api/units/multi-user.target/stop")[1] == "404"
        assert api("http://127.0.0.1:9898/api/units/multi-user.target/logs")[1] == "404"
        status = api("-X POST http://127.0.0.1:9898/api/units/pair.target/stop")[1]
        assert status == "202", status
        machine.wait_until_fails("systemctl is-active docker-front.service")
        machine.wait_until_fails("systemctl is-active docker-back.service")
  '';
}
