package compose

import (
	"context"
	"strings"
	"testing"

	"github.com/compose-spec/compose-go/v2/types"
)

func convert(t *testing.T, text string, backend string) (string, error) {
	t.Helper()
	return Convert(context.Background(), text, Options{Name: "Stack", DataDir: "/srv", Backend: backend})
}

func TestOneContainer(t *testing.T) {
	got, err := convert(t, `
name: caddy
services:
  caddy:
    image: caddy:2
    restart: unless-stopped
    ports: ["80:80", "443:443/udp"]
    volumes:
      - ./data:/caddy/data
      - ./Caddyfile:/etc/caddy/Caddyfile:ro
      - config:/config
    environment:
      - DOMAIN=${DOMAIN:-example.com}
volumes:
  config:
`, "docker")
	if err != nil {
		t.Fatal(err)
	}
	want := `{ lib, ... }:
{
  virtualisation.oci-containers.containers.caddy = {
    image = "caddy:2";
    environment = {
      DOMAIN = "example.com";
    };
    ports = [
      "80:80"
      "443:443/udp"
    ];
    volumes = [
      "/srv/caddy/data:/caddy/data"
      "/srv/caddy/Caddyfile:/etc/caddy/Caddyfile:ro"
      "caddy_config:/config"
    ];
  };
  systemd.services.docker-caddy.serviceConfig.Restart = lib.mkForce "always";
}
`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestGroup(t *testing.T) {
	got, err := convert(t, `
services:
  web:
    image: app
    depends_on: [db]
    env_file: app.env
  db:
    image: postgres:16
`, "podman")
	if err != nil {
		t.Fatal(err)
	}
	want := `{ config, ... }:
{
  virtualisation.oci-containers.containers = {
    stack-db = {
      image = "postgres:16";
      networks = [ "stack_default" ];
      extraOptions = [ "--network-alias=db" ];
    };
    stack-web = {
      image = "app";
      environmentFiles = [ "/srv/stack/app.env" ];
      dependsOn = [ "stack-db" ];
      networks = [ "stack_default" ];
      extraOptions = [ "--network-alias=web" ];
    };
  };
  systemd.services = {
    podman-stack-db = {
      after = [ "podman-network-stack_default.service" ];
      requires = [ "podman-network-stack_default.service" ];
      partOf = [ "stack.target" ];
      wantedBy = [ "stack.target" ];
    };
    podman-stack-web = {
      after = [ "podman-network-stack_default.service" ];
      requires = [ "podman-network-stack_default.service" ];
      partOf = [ "stack.target" ];
      wantedBy = [ "stack.target" ];
    };
    podman-network-stack_default = {
      serviceConfig = {
        Type = "oneshot";
        RemainAfterExit = true;
        ExecStop = "${config.virtualisation.podman.package}/bin/podman network rm -f stack_default";
      };
      script = "${config.virtualisation.podman.package}/bin/podman network inspect stack_default || ${config.virtualisation.podman.package}/bin/podman network create stack_default";
      partOf = [ "stack.target" ];
      wantedBy = [ "stack.target" ];
    };
  };
  systemd.targets.stack.wantedBy = [ "multi-user.target" ];
}
`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestFields(t *testing.T) {
	got, err := convert(t, `
services:
  media:
    image: jellyfin/jellyfin
    container_name: jf
    entrypoint: ["/init", "--verbose"]
    command: run --port 80
    networks: [proxy, back]
    labels:
      traefik.http.routers.jf.rule: Host(`+"`jf.example.com`"+`)
    environment:
      PRICE: "$$5"
      NIX: "$${not} \"quoted\""
    ports: ["[::1]:8096:8096"]
    tmpfs: ["/cache:size=100m"]
    secrets: [token]
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost/a b"]
      interval: 1m30s
    cap_add: [CAP_NET_ADMIN]
    cap_drop: [MKNOD]
    devices: ["/dev/dri"]
    init: true
    deploy: { resources: { limits: { memory: 1G } } }
networks:
  proxy: { external: true }
  back: { external: true }
secrets:
  token: { file: /run/agenix/token }
`, "docker")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		`containers.jf = {`,
		`entrypoint = "/init";`,
		`"--verbose"`,
		`"run"`,
		`PRICE = "$5";`,
		`NIX = "\${not} \"quoted\"";`,
		`"traefik.http.routers.jf.rule" = "Host(` + "`jf.example.com`" + `)";`,
		`ports = [ "[::1]:8096:8096" ];`,
		`"/cache" = [ "size=100m" ];`,
		`volumes = [ "/run/agenix/token:/run/secrets/token:ro" ];`,
		`NET_ADMIN = true;`,
		`MKNOD = false;`,
		`devices = [ "/dev/dri:/dev/dri" ];`,
		`"back"`,
		`"proxy"`,
		`"--health-cmd=curl -f 'http://localhost/a b'"`,
		`"--health-interval=1m30s"`,
		`"--init"`,
		`"--memory=1g"`,
		`"--network-alias=media"`,
	} {
		if !strings.Contains(got, line) {
			t.Errorf("no %s in\n%s", line, got)
		}
	}
	if strings.Count(got, `"--network-alias=media"`) != 1 {
		t.Errorf("an alias set more than once:\n%s", got)
	}
	// An external network is there already, and one container needs no target.
	for _, absent := range []string{"network create", "target", "lib"} {
		if strings.Contains(got, absent) {
			t.Errorf("%s in\n%s", absent, got)
		}
	}
}

func TestNetworkModeAndVolume(t *testing.T) {
	got, err := convert(t, `
name: vpn
services:
  gluetun:
    image: qmcgaw/gluetun
  qbit:
    image: qbittorrent
    network_mode: service:gluetun
    volumes: [nfs:/downloads]
volumes:
  nfs:
    driver_opts: { type: nfs, device: ":/dl" }
`, "docker")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		`"--network=container:vpn-gluetun"`,
		`volumes = [ "vpn_nfs:/downloads" ];`,
		`after = [ "docker-volume-vpn_nfs.service" ];`,
		`docker volume inspect vpn_nfs || ${config.virtualisation.docker.package}/bin/docker volume create --opt=device=:/dl --opt=type=nfs vpn_nfs";`,
	} {
		if !strings.Contains(got, line) {
			t.Errorf("no %s in\n%s", line, got)
		}
	}
	if strings.Contains(got, "rm -f vpn_nfs") {
		t.Errorf("a volume is removed on stop:\n%s", got)
	}
}

func TestGPUsAndLinks(t *testing.T) {
	got, err := convert(t, `
services:
  ml:
    image: ollama/ollama
    gpus: all
  web:
    image: app
    links: ["db:database", ml]
    deploy:
      resources:
        reservations:
          devices:
            - { driver: nvidia, device_ids: ["0", "2"], capabilities: [gpu] }
  db:
    image: postgres
  two:
    image: x
    gpus:
      - { count: 2 }
`, "docker")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		`devices = [ "nvidia.com/gpu=all" ];`,
		`"nvidia.com/gpu=0"
        "nvidia.com/gpu=2"`,
		`"nvidia.com/gpu=0"
        "nvidia.com/gpu=1"`,
		`"--network-alias=database"`,
		`dependsOn = [
        "stack-db"
        "stack-ml"
      ];`,
	} {
		if !strings.Contains(got, line) {
			t.Errorf("no %s in\n%s", line, got)
		}
	}
	if strings.Count(got, "--network-alias=database") != 1 {
		t.Errorf("the link's alias is not on db alone:\n%s", got)
	}
}

func TestRefused(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"services:\n  a:\n    build: .\n    external_links: [b]\n", "`build` in `a`, `external_links` in `a` are not supported: remove them"},
		{"services:\n  a:\n    build: .\n", "`build` in `a` is not supported: remove it"},
		{"services:\n  a:\n    image: x\n    deploy: { resources: { reservations: { devices: [{ driver: amd, capabilities: [gpu] }] } } }\n", "the driver `amd`"},
		{"services:\n  a:\n    image: x\n    deploy: { resources: { reservations: { devices: [{ capabilities: [tpu] }] } } }\n", "without the `gpu` capability"},
		{"include: [other.yml]\nservices:\n  a:\n    image: x\n", "`include`"},
		{"services:\n  a:\n    image: x:${TAG}\n", "`TAG` has no value"},
		// Every field it cannot convert first, then what it can.
		{"services:\n  a:\n    image: x:${TAG}\n    external_links: [b]\n", "`external_links` in `a`"},
		{"services:\n  a:\n    image: x\n    environment: [HOME]\n", "`HOME` takes its value from the shell"},
		{"services:\n  a:\n    image: x\n    restart: sometimes\n", "`restart: sometimes`"},
		{"services:\n  a:\n    image: x\n    scale: 3\n", "`scale: 3`"},
		{"services:\n  a:\n    command: x\n", "neither an image"},
		{"services: [\n", ""},
	} {
		_, err := convert(t, c.text, "docker")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v, want %q", c.text, err, c.want)
		}
	}
}

// A file named in the text is never read: its contents would end up in the Nix file.
func TestReadsNoFile(t *testing.T) {
	dir := t.TempDir()
	got, err := Convert(context.Background(), "services:\n  a:\n    image: x\n    env_file: .env\n    label_file: labels\n", Options{Name: "a", DataDir: dir, Backend: "docker"})
	if err == nil {
		t.Fatalf("label_file converted:\n%s", got)
	}
	got, err = Convert(context.Background(), "services:\n  a:\n    image: x\n    env_file: .env\n", Options{Name: "a", DataDir: dir, Backend: "docker"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `environmentFiles = [ "`+dir+`/a/.env" ];`) {
		t.Errorf("got\n%s", got)
	}
}

func TestName(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"image", "image"},
		{"stack-db", "stack-db"},
		{"traefik.enable", `"traefik.enable"`},
		{"1x", `"1x"`},
		{"in", `"in"`},
	} {
		if got := name(c.in); got != c.want {
			t.Errorf("name(%q) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestSize(t *testing.T) {
	for in, want := range map[types.UnitBytes]string{1 << 30: "1g", 512 << 20: "512m", 1536: "1536", 2048: "2k"} {
		if got := size(in); got != want {
			t.Errorf("size(%d) = %s, want %s", in, got, want)
		}
	}
}
