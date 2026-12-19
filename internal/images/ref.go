package images

import "strings"

// Ref is an image's name as a registry knows it.
type Ref struct {
	// Registry is the host the name starts with: docker.io when it names none.
	Registry string
	// Repo is the repository in it: library/caddy for Docker Hub's caddy.
	Repo string
	// Tag is latest when the name gives none.
	Tag string
	// Pinned: the name fixes the image by its digest, so there is nothing newer to look for.
	Pinned bool
}

// ParseRef reads an image's name as Docker does: caddy, caddy:2, ghcr.io/owner/app:latest,
// localhost:5000/app, app@sha256:...
func ParseRef(s string) Ref {
	var r Ref
	if name, _, ok := strings.Cut(s, "@"); ok {
		s, r.Pinned = name, true
	}
	if i := strings.LastIndex(s, ":"); i > strings.LastIndex(s, "/") {
		s, r.Tag = s[:i], s[i+1:]
	}
	if r.Tag == "" {
		r.Tag = "latest"
	}
	first, rest, ok := strings.Cut(s, "/")
	if ok && (strings.ContainsAny(first, ".:") || first == "localhost") {
		r.Registry, r.Repo = registryName(first), rest
	} else {
		r.Registry, r.Repo = "docker.io", s
	}
	if r.Registry == "docker.io" && !strings.Contains(r.Repo, "/") {
		r.Repo = "library/" + r.Repo
	}
	return r
}

// registryName is Docker Hub's one name for its several hosts, or host as it is.
func registryName(host string) string {
	switch host {
	case "index.docker.io", "registry-1.docker.io", "registry.hub.docker.com":
		return "docker.io"
	}
	return host
}

// Name is the registry and the repository, without the tag: what a pull asks for.
func (r Ref) Name() string { return r.Registry + "/" + r.Repo }

// host is where the registry's API answers.
func (r Ref) host() string {
	if r.Registry == "docker.io" {
		return "registry-1.docker.io"
	}
	return r.Registry
}

// sameRepo reports whether a digest the engine holds (repository@sha256:...) is of r's repository.
func (r Ref) sameRepo(digest string) bool {
	name, _, ok := strings.Cut(digest, "@")
	if !ok {
		return false
	}
	other := ParseRef(name)
	return other.Registry == r.Registry && other.Repo == r.Repo
}
