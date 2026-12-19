// Package containers asks the container engines (Docker, Podman) which containers run, through
// their API sockets, to tie each one to the service oci-containers made for it.
package containers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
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
}

// NewEngine talks to the engine kind through the socket at path.
func NewEngine(kind, path string) *Engine {
	return &Engine{
		Kind:   kind,
		Socket: path,
		client: &http.Client{
			Timeout: 5 * time.Second,
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					var d net.Dialer
					return d.DialContext(ctx, "unix", path)
				},
			},
		},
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
	// The host is ignored: the transport always dials the socket.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://engine/containers/json", nil)
	if err != nil {
		return nil, err
	}
	resp, err := e.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", e.Socket, resp.Status)
	}
	var list []struct {
		ID         string   `json:"Id"`
		Names      []string `json:"Names"`
		HostConfig struct {
			NetworkMode string `json:"NetworkMode"`
		} `json:"HostConfig"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return nil, fmt.Errorf("%s: %w", e.Socket, err)
	}
	out := make([]Container, 0, len(list))
	for _, c := range list {
		if len(c.Names) == 0 {
			continue
		}
		name := strings.TrimPrefix(c.Names[0], "/")
		out = append(out, Container{
			ID:          c.ID,
			Name:        name,
			Unit:        e.Kind + "-" + name + ".service",
			HostNetwork: c.HostConfig.NetworkMode == "host",
		})
	}
	return out, nil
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
