# Editing a container's file and rebuilding, as the module sets it up: the app runs as the
# folder's owner and starts the rebuild through polkit. The rebuild here only writes a line, or
# fails when asked to: a real one needs the flake on the machine.
self:
{ pkgs, lib, ... }:
let
  image = import ./image.nix pkgs;
in
{
  name = "sysdeck-files";

  nodes.machine =
    { pkgs, ... }:
    {
      imports = [
        self.nixosModules.default
        # On disk at /srv/flake/nix/tests/files-container.nix: the flake is copied there below.
        ./files-container.nix
      ];
      users.users.alice.isNormalUser = true;
      services.sysdeck = {
        enable = true;
        auth = "none";
        user = "alice";
        flake = "/srv/flake";
        containersDir = "/srv/flake/nix/tests";
      };
      systemd.services.sysdeck-rebuild.script = lib.mkForce ''
        echo rebuilding
        if [ -e /tmp/fail ]; then
          echo "error: it was asked to fail"
          exit 1
        fi
      '';
      environment.systemPackages = [ pkgs.curl ];
      virtualisation.memorySize = 1536;

      virtualisation.oci-containers = {
        backend = "docker";
        # Declared here, not in the folder: shown and run, not edited.
        containers.other = {
          image = "ticker:latest";
          imageFile = image;
        };
      };
    };

  testScript = ''
    import json

    machine.succeed("mkdir -p /srv/flake/nix/tests")
    machine.succeed("cp ${./files-container.nix} /srv/flake/nix/tests/files-container.nix")
    machine.succeed("chown -R alice /srv/flake && chmod u+w /srv/flake/nix/tests/files-container.nix")
    machine.wait_for_unit("docker-edited.service")
    machine.wait_for_unit("sysdeck.service")
    machine.wait_for_open_port(9898)

    def api(args):
        return machine.succeed(f"curl -s -w '\\n%{{http_code}}' {args}").rsplit("\n", 1)

    with subtest("runs as the folder's owner"):
        machine.succeed("ps -o user= -C sysdeck | grep -x alice")

    with subtest("edits the file of a container in the folder, and only that"):
        body, status = api("http://127.0.0.1:9898/api/files")
        assert status == "200", status
        files = json.loads(body)["files"]
        assert files == {"docker-edited.service": "/srv/flake/nix/tests/files-container.nix"}, files

        body, status = api("http://127.0.0.1:9898/api/units/docker-edited.service/file")
        assert status == "200" and "containers.edited" in json.loads(body)["content"], body

        status = api("-X PUT -d '{\"content\":\"# edited\\n\"}' http://127.0.0.1:9898/api/units/docker-edited.service/file")[1]
        assert status == "204", status
        machine.succeed("grep -x '# edited' /srv/flake/nix/tests/files-container.nix")
        machine.succeed("stat -c %U /srv/flake/nix/tests/files-container.nix | grep -x alice")

        status = api("-X PUT -d '{\"content\":\"\"}' http://127.0.0.1:9898/api/units/docker-other.service/file")[1]
        assert status == "404", status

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
  '';
}
