# A Compose file converted in the app (internal/compose/testdata/stack.nix, kept the conversion of
# compose.yaml there by a Go test), run by a real Docker: its network made and removed with its
# group's target, its containers reaching each other by their services' names.
self:
{ pkgs, lib, ... }:
let
  image = import ./image.nix pkgs;
in
{
  name = "sysdeck-compose";

  nodes.machine = {
    imports = [ ../../internal/compose/testdata/stack.nix ];
    virtualisation.oci-containers.backend = "docker";
    # The VM has no internet to pull from: the image comes built.
    virtualisation.oci-containers.containers =
      lib.genAttrs
        [
          "stack-db"
          "stack-web"
        ]
        (_: {
          imageFile = image;
        });
    virtualisation.memorySize = 1536;
  };

  testScript = ''
    machine.wait_for_unit("stack.target")
    machine.wait_for_unit("docker-stack-web.service")
    machine.wait_until_succeeds("docker exec stack-web true")

    with subtest("the containers share the group's network, and find each other by name"):
        machine.succeed("docker network inspect stack_default")
        machine.wait_until_succeeds("docker exec stack-web ping -c 1 db")
        machine.wait_until_succeeds("docker exec stack-db ping -c 1 web")
        machine.succeed("test -d /srv/stack/data")

    with subtest("a container with a TTY runs as a service, which has no terminal"):
        machine.wait_for_unit("docker-stack-db.service")
        assert machine.succeed("docker inspect -f '{{.Config.Tty}}' stack-db").strip() == "true"

    with subtest("restart follows the file, else oci-containers' own"):
        assert machine.succeed("systemctl show -P Restart docker-stack-web").strip() == "always"
        assert machine.succeed("systemctl show -P Restart docker-stack-db").strip() == "on-failure"

    with subtest("the group's target stops all of it, the network too, and starts it again"):
        machine.succeed("systemctl stop stack.target")
        # web needs db: it stops first, then db, then the network.
        machine.wait_until_fails("systemctl is-active docker-stack-web.service")
        machine.wait_until_fails("systemctl is-active docker-stack-db.service")
        machine.wait_until_fails("docker network inspect stack_default")
        machine.succeed("systemctl start stack.target")
        machine.wait_for_unit("docker-stack-db.service")
        machine.wait_for_unit("docker-stack-web.service")
        machine.wait_until_succeeds("docker exec stack-web ping -c 1 db")
  '';
}
