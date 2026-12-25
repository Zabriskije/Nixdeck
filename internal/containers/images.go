package containers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// ErrNoImage is an image the engine does not have.
var ErrNoImage = errors.New("no such image")

// ErrInUse is an image a container still uses.
var ErrInUse = errors.New("image in use")

// LocalImage is an image the engine has: its ID and the registry digests it was pulled as
// (repository@sha256:...).
type LocalImage struct {
	ID      string
	Digests []string
}

// Image is one of the engine's images: Tags is empty for one left without a name.
type Image struct {
	ID   string
	Tags []string
	Size int64
}

// Login is what signs in to a registry: Server is its host, as an image's name starts.
type Login struct {
	Server   string `json:"serveraddress"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// Image is the engine's image named ref (a name with its tag, or an ID); ErrNoImage when it has
// none.
func (e *Engine) Image(ctx context.Context, ref string) (LocalImage, error) {
	var img struct {
		ID          string   `json:"Id"`
		RepoDigests []string `json:"RepoDigests"`
	}
	err := e.get(ctx, "/images/"+url.PathEscape(ref)+"/json", &img)
	if statusOf(err) == http.StatusNotFound {
		return LocalImage{}, ErrNoImage
	}
	if err != nil {
		return LocalImage{}, err
	}
	return LocalImage{ID: img.ID, Digests: img.RepoDigests}, nil
}

// Images lists the engine's images.
func (e *Engine) Images(ctx context.Context) ([]Image, error) {
	var list []struct {
		ID       string   `json:"Id"`
		RepoTags []string `json:"RepoTags"`
		Size     int64    `json:"Size"`
	}
	if err := e.get(ctx, "/images/json", &list); err != nil {
		return nil, err
	}
	out := make([]Image, 0, len(list))
	for _, i := range list {
		var tags []string
		for _, t := range i.RepoTags {
			if t != "<none>:<none>" {
				tags = append(tags, t)
			}
		}
		out = append(out, Image{ID: i.ID, Tags: tags, Size: i.Size})
	}
	return out, nil
}

// ImagesInUse is the IDs of the images the engine's containers use, the stopped ones' too.
func (e *Engine) ImagesInUse(ctx context.Context) (map[string]bool, error) {
	var list []struct {
		ImageID string `json:"ImageID"`
	}
	if err := e.get(ctx, "/containers/json?all=1", &list); err != nil {
		return nil, err
	}
	used := map[string]bool{}
	for _, c := range list {
		used[c.ImageID] = true
	}
	return used, nil
}

// Pull downloads the image name:tag, signed in with login when it is not nil, and waits until
// it is there.
func (e *Engine) Pull(ctx context.Context, name, tag string, login *Login) error {
	header := http.Header{}
	if login != nil {
		auth, err := json.Marshal(login)
		if err != nil {
			return err
		}
		header.Set("X-Registry-Auth", base64.URLEncoding.EncodeToString(auth))
	}
	q := url.Values{"fromImage": {name}, "tag": {tag}}
	resp, err := e.do(ctx, e.long, http.MethodPost, "/images/create?"+q.Encode(), header)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	// The answer is progress, as it comes; a failure on the way is in it, not in the status.
	dec := json.NewDecoder(resp.Body)
	for {
		var msg struct {
			Error string `json:"error"`
		}
		err := dec.Decode(&msg)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%s: %w", e.Socket, err)
		}
		if msg.Error != "" {
			return &httpError{message: msg.Error, text: e.Socket + ": " + msg.Error}
		}
	}
}

// RemoveImage deletes the image id: ErrInUse when a container uses it, nil when it is already
// gone. With names, it goes with all of them, though a stopped container still uses it: only for
// an image known to be unused.
func (e *Engine) RemoveImage(ctx context.Context, id string, names bool) error {
	path := "/images/" + url.PathEscape(id)
	if names {
		path += "?force=1"
	}
	resp, err := e.do(ctx, e.client, http.MethodDelete, path, nil)
	switch statusOf(err) {
	case http.StatusNotFound:
		return nil
	case http.StatusConflict:
		return ErrInUse
	}
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

// BuildCache is how much room the engine's build cache would free, leaving what a build uses. Podman
// keeps none of its own: its layers are images.
func (e *Engine) BuildCache(ctx context.Context) (int64, error) {
	if e.Kind != "docker" {
		return 0, nil
	}
	var df struct {
		BuildCacheUsage *struct {
			Reclaimable int64 `json:"Reclaimable"`
		} `json:"BuildCacheUsage"`
		// Before API 1.52, each piece instead.
		BuildCache []struct {
			Size   int64 `json:"Size"`
			InUse  bool  `json:"InUse"`
			Shared bool  `json:"Shared"`
		} `json:"BuildCache"`
	}
	if err := e.get(ctx, "/system/df?type=build-cache", &df); err != nil {
		return 0, err
	}
	if df.BuildCacheUsage != nil {
		return df.BuildCacheUsage.Reclaimable, nil
	}
	var size int64
	for _, c := range df.BuildCache {
		if !c.InUse && !c.Shared {
			size += c.Size
		}
	}
	return size, nil
}

// RemoveBuildCache deletes the build cache no build uses, and says how much room it held.
func (e *Engine) RemoveBuildCache(ctx context.Context) (int64, error) {
	resp, err := e.do(ctx, e.long, http.MethodPost, "/build/prune?all=1", nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	var body struct {
		SpaceReclaimed int64 `json:"SpaceReclaimed"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return 0, fmt.Errorf("%s: %w", e.Socket, err)
	}
	return body.SpaceReclaimed, nil
}
