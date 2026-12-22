package compose

import (
	"slices"
	"strings"
	"testing"
)

func TestWords(t *testing.T) {
	got, err := words("# a guide's comment\n$ sudo docker run \\\n  -e 'A=$x y' -e \"B=$(pwd)/c\" -v $PWD/d:/d --label=e\\ f img; docker pull img && echo \"q\\\"\"\r\n")
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"$", "sudo", "docker", "run", "-e", "A=$$x y", "-e", "B=./c", "-v", "./d:/d", "--label=e f", "img"},
		{"docker", "pull", "img"},
		{"echo", `q"`},
	}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, in := range []string{"docker run $(id -u) img", "docker run `id` img", "docker run img | tee", "docker run 'img", `docker run "img`} {
		if _, err := words(in); err == nil {
			t.Errorf("%q: no error", in)
		}
	}
}

func TestRun(t *testing.T) {
	out := mustConvert(t, `$ sudo docker run -d --name=plex \
  --restart unless-stopped -e TZ=Europe/Rome -e 'PASS=a$b' \
  -p 32400:32400 -v $(pwd)/config:/config -v media:/media --mount type=bind,src=/mnt,dst=/mnt,ro \
  --device /dev/dri:/dev/dri --gpus '"device=0,1"' -it --rm --read-only --stop-timeout 30 \
  lscr.io/linuxserver/plex:latest --verbose`)
	for _, want := range []string{
		"virtualisation.oci-containers.containers.plex = {",
		`image = "lscr.io/linuxserver/plex:latest";`,
		`cmd = [ "--verbose" ];`,
		`PASS = "a$b";`,
		`TZ = "Europe/Rome";`,
		`"32400:32400"`,
		`"/srv/stack/config:/config"`,
		`"media:/media"`,
		`"/mnt:/mnt:ro"`,
		`"/dev/dri:/dev/dri"`,
		`"nvidia.com/gpu=0"`,
		`"nvidia.com/gpu=1"`,
		`"--read-only"`,
		`"--stop-timeout=30"`,
		`Restart = lib.mkForce "always";`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in\n%s", want, out)
		}
	}
	for _, not := range []string{"--tty", "--interactive", "--rm"} {
		if strings.Contains(out, not) {
			t.Errorf("%s in\n%s", not, out)
		}
	}
}

func TestRunGroup(t *testing.T) {
	out := mustConvert(t, `docker network create proxy
docker pull postgres:16
docker run -d --name db --network proxy --network-alias database postgres:16
docker run -d --net=proxy -e DB=db --health-cmd "curl -f localhost" -dp8080:80 ghcr.io/x/app:1 serve
docker run -d --network container:db busybox
docker run -d --network shared busybox`)
	for _, want := range []string{
		"db = {",
		"app = {",
		"busybox = {",
		"busybox-2 = {",
		`"--network-alias=database"`,
		`"--network-alias=db"`,
		`"--health-cmd=curl -f localhost"`,
		`"8080:80"`,
		`"--network=container:db"`,
		"docker network create proxy",
		`networks = [ "shared" ];`,
		"systemd.targets.stack.wantedBy",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in\n%s", want, out)
		}
	}
	// `docker run` needs a network it does not create to be there already.
	if strings.Contains(out, "network create shared") {
		t.Errorf("creates shared:\n%s", out)
	}
}

func TestRunRefused(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"docker run -P --ip=1.2.3.4 --no-thing -x alpine", "`-P`, `--ip`, `--no-thing`, `-x` are not supported: remove them"},
		{"docker run --ip 1.2.3.4 -x alpine", "`--ip` is not supported: remove it"},
		{"docker run --pod web alpine", "`--pod` is not supported: remove it"},
		{"docker run -e TOKEN alpine", "`TOKEN` takes its value from the shell"},
		{"docker run -e TOKEN=$TOKEN alpine", "`TOKEN`"},
		{"docker run -d", "has no image"},
		{"docker run -p", "`-p` needs a value"},
		{"mkdir -p data\ndocker run alpine", "only `docker run` commands can be converted: remove `mkdir -p data`"},
		{"docker exec web ls\ndocker run alpine", "remove `docker exec web ls`"},
		{"docker run --mount type=bind,src=/a,dst=/b,consistency=cached alpine", "`--mount`: `consistency` is not supported"},
		{"docker run --gpus capabilities=compute alpine", "`--gpus`: `capabilities` is not supported"},
		{"docker run --cpu-shares lots alpine", "`--cpu-shares`: `lots` is not a number"},
		{"docker run $(echo alpine)", "`$(…)` runs a command"},
	} {
		_, err := convert(t, c.in, "docker")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v, want %q", c.in, err, c.want)
		}
	}
}

// A Compose file that only names `docker run` in a comment stays a Compose file.
func TestRunInCompose(t *testing.T) {
	out := mustConvert(t, "# docker run -d nginx\nservices:\n  web:\n    image: nginx\n")
	if !strings.Contains(out, "containers.stack") {
		t.Errorf("not the Compose file:\n%s", out)
	}
}

func mustConvert(t *testing.T, text string) string {
	t.Helper()
	out, err := convert(t, text, "docker")
	if err != nil {
		t.Fatal(err)
	}
	return out
}
