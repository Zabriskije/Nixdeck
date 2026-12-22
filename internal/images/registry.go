package images

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"

	"github.com/zabriskije/sysdeck/internal/containers"
	"github.com/zabriskije/sysdeck/internal/meta"
)

// Registry says which image a tag names now, in the registry.
type Registry interface {
	// Digest is the digest of what ref's tag names, signed in with login when not nil.
	Digest(ctx context.Context, ref Ref, login *containers.Login) (string, error)
	// Version is the version the image ref's tag names says it is (its OCI label), empty when
	// it says none.
	Version(ctx context.Context, ref Ref, login *containers.Login) (string, error)
}

// StatusError is a registry's refusal, by its HTTP status.
type StatusError struct {
	Registry string
	Code     int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s answered %d %s", e.Registry, e.Code, http.StatusText(e.Code))
}

// errNeedsLogin is a registry that takes only a login, and has none.
var (
	errNeedsLogin = errors.New("the registry needs a login")
	errOddAnswer  = errors.New("the registry gave an invalid answer")
)

// Distribution asks the registries themselves, through the API every one of them speaks (OCI's
// distribution, once Docker's), so no registry needs its own setup.
type Distribution struct {
	Client *http.Client
}

// NewDistribution asks with a time limit.
func NewDistribution() *Distribution {
	return &Distribution{Client: &http.Client{Timeout: 30 * time.Second}}
}

// manifests are the kinds of manifest a tag may name: a list of platforms first, as an engine
// pulls by tag and keeps that digest.
var manifests = strings.Join([]string{
	"application/vnd.oci.image.index.v1+json",
	"application/vnd.docker.distribution.manifest.list.v2+json",
	"application/vnd.docker.distribution.manifest.v2+json",
	"application/vnd.oci.image.manifest.v1+json",
}, ", ")

// versionLabel is where an image says its version.
const versionLabel = "org.opencontainers.image.version"

func (d *Distribution) Digest(ctx context.Context, ref Ref, login *containers.Login) (string, error) {
	s := &session{d: d, ref: ref, login: login}
	u := s.url("manifests", ref.Tag)
	resp, err := s.do(ctx, http.MethodHead, u, manifests)
	if err != nil {
		return "", err
	}
	_ = resp.Body.Close()
	if digest := resp.Header.Get("Docker-Content-Digest"); digest != "" {
		return digest, nil
	}
	// A registry that leaves the digest out of a HEAD: the manifest's own hash is it.
	resp, err = s.do(ctx, http.MethodGet, u, manifests)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(resp.Body, 4<<20)); err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// manifest is the part of a manifest, or of a list of them, Version reads.
type manifest struct {
	Manifests []struct {
		Digest   string `json:"digest"`
		Platform struct {
			OS           string `json:"os"`
			Architecture string `json:"architecture"`
		} `json:"platform"`
	} `json:"manifests"`
	Config struct {
		Digest string `json:"digest"`
	} `json:"config"`
}

func (d *Distribution) Version(ctx context.Context, ref Ref, login *containers.Login) (string, error) {
	s := &session{d: d, ref: ref, login: login}
	var m manifest
	if err := s.json(ctx, s.url("manifests", ref.Tag), manifests, &m); err != nil {
		return "", err
	}
	// A list of platforms: this machine's image, else the first that is one (not an
	// attestation, whose platform is unknown).
	if len(m.Manifests) > 0 {
		pick := ""
		for _, p := range m.Manifests {
			if p.Platform.OS == "linux" && p.Platform.Architecture == runtime.GOARCH {
				pick = p.Digest
				break
			}
			if pick == "" && p.Platform.OS != "unknown" {
				pick = p.Digest
			}
		}
		if pick == "" {
			return "", nil
		}
		m = manifest{}
		if err := s.json(ctx, s.url("manifests", pick), manifests, &m); err != nil {
			return "", err
		}
	}
	if m.Config.Digest == "" {
		return "", nil
	}
	var config struct {
		Config struct {
			Labels map[string]string `json:"Labels"`
		} `json:"config"`
	}
	if err := s.json(ctx, s.url("blobs", m.Config.Digest), "*/*", &config); err != nil {
		return "", err
	}
	return config.Config.Labels[versionLabel], nil
}

// session asks one registry about one repository, answering its challenge once.
type session struct {
	d     *Distribution
	ref   Ref
	login *containers.Login
	auth  string
}

// url is the repository's kind of thing (manifests, blobs) named name.
func (s *session) url(kind, name string) string {
	return "https://" + s.ref.host() + "/v2/" + s.ref.Repo + "/" + kind + "/" + url.PathEscape(name)
}

// do asks for u, signed in when the registry asks; a status but 200 is a StatusError. The
// caller closes the body.
func (s *session) do(ctx context.Context, method, u, accept string) (*http.Response, error) {
	for try := 0; ; try++ {
		req, err := http.NewRequestWithContext(ctx, method, u, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", accept)
		if s.auth != "" {
			req.Header.Set("Authorization", s.auth)
		}
		resp, err := s.d.Client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusUnauthorized && try == 0 {
			_ = resp.Body.Close()
			if s.auth, err = s.d.authorize(ctx, resp.Header.Get("WWW-Authenticate"), s.login); err != nil {
				return nil, err
			}
			continue
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			return nil, &StatusError{Registry: s.ref.Registry, Code: resp.StatusCode}
		}
		return resp, nil
	}
}

// json reads u into v.
func (s *session) json(ctx context.Context, u, accept string, v any) error {
	resp, err := s.do(ctx, http.MethodGet, u, accept)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(v)
}

// authorize answers the registry's challenge: a token from where it says (anonymous without a
// login, enough for a public image), or the login itself.
func (d *Distribution) authorize(ctx context.Context, challenge string, login *containers.Login) (string, error) {
	scheme, params := parseChallenge(challenge)
	switch strings.ToLower(scheme) {
	case "basic":
		if login == nil {
			return "", errNeedsLogin
		}
		req, _ := http.NewRequest(http.MethodGet, "/", nil)
		req.SetBasicAuth(login.Username, login.Password)
		return req.Header.Get("Authorization"), nil
	case "bearer":
	default:
		return "", fmt.Errorf("the registry uses a sign-in method %s does not support (%s)", meta.Name, scheme)
	}
	realm, err := url.Parse(params["realm"])
	if err != nil || params["realm"] == "" {
		return "", errOddAnswer
	}
	q := realm.Query()
	for _, k := range []string{"service", "scope"} {
		if v := params[k]; v != "" {
			q.Set(k, v)
		}
	}
	realm.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, realm.String(), nil)
	if err != nil {
		return "", err
	}
	if login != nil {
		req.SetBasicAuth(login.Username, login.Password)
	}
	resp, err := d.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", &StatusError{Registry: realm.Host, Code: resp.StatusCode}
	}
	var body struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", err
	}
	token := body.Token
	if token == "" {
		token = body.AccessToken
	}
	if token == "" {
		return "", errOddAnswer
	}
	return "Bearer " + token, nil
}

// parseChallenge reads a WWW-Authenticate header: its scheme, and its parameters, whose quoted
// values may hold commas.
func parseChallenge(h string) (string, map[string]string) {
	scheme, rest, _ := strings.Cut(strings.TrimSpace(h), " ")
	params := map[string]string{}
	for rest = strings.TrimSpace(rest); rest != ""; {
		key, after, ok := strings.Cut(rest, "=")
		if !ok {
			break
		}
		key = strings.ToLower(strings.TrimSpace(key))
		var value string
		if strings.HasPrefix(after, `"`) {
			end := strings.Index(after[1:], `"`)
			if end < 0 {
				value, rest = after[1:], ""
			} else {
				value, rest = after[1:end+1], after[end+2:]
			}
		} else {
			value, rest, _ = strings.Cut(after, ",")
		}
		params[key] = strings.TrimSpace(value)
		rest = strings.TrimLeft(rest, " ,")
	}
	return scheme, params
}
