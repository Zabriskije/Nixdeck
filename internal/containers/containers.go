// Package containers asks the container engines (Docker, Podman) which containers run, through
// their API sockets, to tie each one to the service oci-containers made for it.
package containers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Container is one running container.
type Container struct {
	ID   string
	Name string
	// Unit is the service oci-containers made for it: <engine>-<name>.service.
	Unit string
	// HostNetwork: it shares the machine's network, so its traffic is not its own.
	HostNetwork bool
	// Health is what its health check says; nil without one, or when the engine did not say.
	Health *Health
	// Ports are those it publishes on the machine, each once, sorted.
	Ports []Port
	// Networks are those it is on, sorted.
	Networks []string
	// Started is when it last started; zero when the engine did not say.
	Started time.Time
}

// Port is a port a container publishes on the machine: Proto is "tcp", "udp" or "sctp".
type Port struct {
	Port  int    `json:"port"`
	Proto string `json:"proto"`
}

// Health is a container's health check: Status is "starting", "healthy" or "unhealthy", and
// Output, only while unhealthy, the last line the latest check printed.
type Health struct {
	Status string `json:"status"`
	Output string `json:"output,omitempty"`
}

// Lister lists the running containers.
type Lister interface {
	List(ctx context.Context) ([]Container, error)
}

// Engine is one engine's socket, speaking the Docker API (Podman serves it too).
type Engine struct {
	// Kind is the engine's name as oci-containers writes it in the service: docker or podman.
	Kind   string
	Socket string
	client *http.Client
	// long is client without its time limit, for a pull, which takes as long as the download.
	long *http.Client
}

// NewEngine talks to the engine kind through the socket at path.
func NewEngine(kind, path string) *Engine {
	socket := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", path)
		},
	}
	return &Engine{
		Kind:   kind,
		Socket: path,
		client: &http.Client{Timeout: 5 * time.Second, Transport: socket},
		long:   &http.Client{Transport: socket},
	}
}

// List asks the engine for its running containers. An error says which engine, as an *Error.
func (e *Engine) List(ctx context.Context) ([]Container, error) {
	list, err := e.list(ctx)
	if err != nil {
		return nil, &Error{Engine: e.Kind, Socket: e.Socket, Err: err}
	}
	return list, nil
}

func (e *Engine) list(ctx context.Context) ([]Container, error) {
	var list []struct {
		ID         string   `json:"Id"`
		Names      []string `json:"Names"`
		HostConfig struct {
			NetworkMode string `json:"NetworkMode"`
		} `json:"HostConfig"`
	}
	if err := e.get(ctx, "/containers/json", &list); err != nil {
		return nil, err
	}
	out := make([]Container, 0, len(list))
	for _, c := range list {
		if len(c.Names) == 0 {
			continue
		}
		name := strings.TrimPrefix(c.Names[0], "/")
		ctr := Container{
			ID:          c.ID,
			Name:        name,
			Unit:        e.Kind + "-" + name + ".service",
			HostNetwork: c.HostConfig.NetworkMode == "host",
		}
		e.inspect(ctx, &ctr)
		out = append(out, ctr)
	}
	return out, nil
}

// inspected is what the engine says of one container.
type inspected struct {
	State struct {
		// A string, as an engine may leave it empty, which time.Time does not read.
		StartedAt string        `json:"StartedAt"`
		Health    *engineHealth `json:"Health"`
	} `json:"State"`
	NetworkSettings struct {
		Ports    map[string][]binding       `json:"Ports"`
		Networks map[string]json.RawMessage `json:"Networks"`
	} `json:"NetworkSettings"`
}

type engineHealth struct {
	Status string `json:"Status"`
	Log    []struct {
		Output string `json:"Output"`
	} `json:"Log"`
}

// binding is where a container's port is published on the machine.
type binding struct {
	HostPort string `json:"HostPort"`
}

// inspect asks the engine for what the list does not say in every engine: one container's health
// check, ports, networks and start. A container gone meanwhile is left as it is.
func (e *Engine) inspect(ctx context.Context, ctr *Container) {
	var c inspected
	if err := e.get(ctx, "/containers/"+url.PathEscape(ctr.ID)+"/json", &c); err != nil {
		return
	}
	// An engine says a container never started as year 1.
	if t, err := time.Parse(time.RFC3339Nano, c.State.StartedAt); err == nil && t.Year() > 1 {
		ctr.Started = t
	}
	ctr.Health = health(c.State.Health)
	ctr.Ports = ports(c.NetworkSettings.Ports)
	ctr.Networks = slices.Sorted(maps.Keys(c.NetworkSettings.Networks))
}

// health is a container's health check as the engine says it: none without one.
func health(h *engineHealth) *Health {
	if h == nil || !slices.Contains([]string{"starting", "healthy", "unhealthy"}, h.Status) {
		return nil
	}
	out := &Health{Status: h.Status}
	if h.Status == "unhealthy" && len(h.Log) > 0 {
		out.Output = lastLine(h.Log[len(h.Log)-1].Output)
	}
	return out
}

// ports are the ports published on the machine, from the engine's "80/tcp" keys and their
// bindings: each once, though bound on IPv4 and IPv6, sorted by number.
func ports(published map[string][]binding) []Port {
	var out []Port
	for key, bindings := range published {
		_, proto, _ := strings.Cut(key, "/")
		if proto == "" {
			proto = "tcp"
		}
		for _, b := range bindings {
			n, err := strconv.Atoi(b.HostPort)
			if err != nil || n <= 0 {
				continue
			}
			if p := (Port{Port: n, Proto: proto}); !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	slices.SortFunc(out, func(a, b Port) int {
		if a.Port != b.Port {
			return a.Port - b.Port
		}
		return strings.Compare(a.Proto, b.Proto)
	})
	return out
}

// lastLine is the last line of s with any text, trimmed.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// get decodes the engine's answer to path into v.
func (e *Engine) get(ctx context.Context, path string, v any) error {
	resp, err := e.do(ctx, e.client, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return fmt.Errorf("%s: %w", e.Socket, err)
	}
	return nil
}

// do sends a request to the engine: an answer other than 2xx is an *httpError.
func (e *Engine) do(ctx context.Context, client *http.Client, method, path string, header http.Header) (*http.Response, error) {
	// The host is ignored: the transport always dials the socket.
	req, err := http.NewRequestWithContext(ctx, method, "http://engine"+path, nil)
	if err != nil {
		return nil, err
	}
	maps.Copy(req.Header, header)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		var body struct {
			Message string `json:"message"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		_ = resp.Body.Close()
		return nil, &httpError{status: resp.StatusCode, message: body.Message, text: fmt.Sprintf("%s: %s %s", e.Socket, resp.Status, body.Message)}
	}
	return resp, nil
}

// httpError is an engine's answer other than 2xx.
type httpError struct {
	status int
	// message is the engine's own words, if any; text has them with where they came from.
	message, text string
}

func (e *httpError) Error() string { return strings.TrimSpace(e.text) }

// EngineName is the engine kind (docker or podman) as the user reads it.
func EngineName(kind string) string {
	if kind == "podman" {
		return "Podman"
	}
	return "Docker"
}

// Reason is why the engine kind refused, in its own words on one line, for the user: err itself is
// for the log.
func Reason(kind string, err error) string {
	h, ok := errors.AsType[*httpError](err)
	if !ok {
		return EngineName(kind) + " did not answer"
	}
	if words := strings.Join(strings.Fields(h.message), " "); words != "" {
		return words
	}
	return fmt.Sprintf("%s answered with error %d", EngineName(kind), h.status)
}

// statusOf is the HTTP status err carries, or 0.
func statusOf(err error) int {
	var h *httpError
	if errors.As(err, &h) {
		return h.status
	}
	return 0
}

// Error is an engine that did not answer.
type Error struct {
	Engine, Socket string
	Err            error
}

func (e *Error) Error() string { return e.Engine + " (" + e.Socket + "): " + e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

// Problem is an engine that is there but did not answer, as the front end says it.
type Problem struct {
	Engine string `json:"engine"`
	Socket string `json:"socket"`
	// Why is "denied" (no right to its socket), "stopped" (nothing answers on it) or "failed",
	// with Error.
	Why   string `json:"why"`
	Error string `json:"error,omitempty"`
}

// Problems are the engines err names, as Engines.List returns it.
func Problems(err error) []Problem {
	var out []Problem
	var walk func(error)
	walk = func(err error) {
		if joined, ok := err.(interface{ Unwrap() []error }); ok {
			for _, e := range joined.Unwrap() {
				walk(e)
			}
			return
		}
		var e *Error
		if !errors.As(err, &e) {
			return
		}
		p := Problem{Engine: e.Engine, Socket: e.Socket}
		switch {
		case errors.Is(e.Err, syscall.EACCES), errors.Is(e.Err, syscall.EPERM):
			p.Why = "denied"
		case errors.Is(e.Err, syscall.ECONNREFUSED):
			p.Why = "stopped"
		default:
			p.Why, p.Error = "failed", e.Err.Error()
		}
		out = append(out, p)
	}
	if err != nil {
		walk(err)
	}
	return out
}

// Engines lists the containers of several engines together.
type Engines []Lister

// System is the machine-wide sockets NixOS makes: Docker's, and Podman's (its group podman).
func System() Engines {
	return Engines{
		NewEngine("docker", "/run/docker.sock"),
		NewEngine("podman", "/run/podman/podman.sock"),
	}
}

// List joins every engine's containers. An engine whose socket is not there is not installed and
// left out; one that fails is left out too, and its error returned with the others' containers.
func (es Engines) List(ctx context.Context) ([]Container, error) {
	var all []Container
	var errs []error
	for _, e := range es {
		list, err := e.List(ctx)
		if errors.Is(err, syscall.ENOENT) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		all = append(all, list...)
	}
	return all, errors.Join(errs...)
}
