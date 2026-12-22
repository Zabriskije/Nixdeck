package alerts

import (
	"context"
	"errors"
	"slices"

	"github.com/zabriskije/sysdeck/internal/watch"
)

// memory is a store that keeps all it is given, each secret under its channel's and field's names.
type memory struct {
	kept    Kept
	secrets map[string]string
	muted   watch.Latest[[]string]
}

func newMemory() *memory {
	return &memory{kept: Kept{Events: DefaultEvents}, secrets: map[string]string{}}
}

func (m *memory) Alerts() Kept { return m.kept }

func (m *memory) SetEvents(e Events) error {
	m.kept.Events = e
	return nil
}

func (m *memory) SetMuted(units []string, muted bool) error {
	m.kept.Muted = slices.DeleteFunc(slices.Clone(m.kept.Muted), func(u string) bool { return slices.Contains(units, u) })
	if muted {
		m.kept.Muted = append(m.kept.Muted, units...)
	}
	m.muted.Publish(m.kept.Muted)
	return nil
}

func (m *memory) WatchMuted(ctx context.Context) <-chan []string { return m.muted.Watch(ctx) }

func (m *memory) keep(old, c Channel) Channel {
	s, _ := ServiceOf(c.Service)
	out := Channel{Name: c.Name, Service: c.Service, Fields: map[string]string{}, Files: map[string]SecretFile{}}
	for _, f := range s.Fields {
		v := c.Fields[f.Key]
		switch {
		case !f.Secret:
			out.Fields[f.Key] = v
		case v != "":
			path := "/own/" + c.Name + "-" + f.Key
			m.secrets[path] = v
			out.Files[f.Key] = SecretFile{Path: path, Own: true}
		case old.Files[f.Key].Path != "":
			out.Files[f.Key] = old.Files[f.Key]
		}
	}
	return out
}

func (m *memory) AddChannel(c Channel) error {
	m.kept.Channels = append(slices.Clone(m.kept.Channels), m.keep(Channel{}, c))
	return nil
}

func (m *memory) ChangeChannel(name string, c Channel) error {
	for i, old := range m.kept.Channels {
		if old.Name == name {
			m.kept.Channels = slices.Clone(m.kept.Channels)
			m.kept.Channels[i] = m.keep(old, c)
			return nil
		}
	}
	return ErrNoChannel
}

func (m *memory) RemoveChannel(name string) error {
	m.kept.Channels = slices.DeleteFunc(slices.Clone(m.kept.Channels), func(c Channel) bool { return c.Name == name })
	return nil
}

func (m *memory) Secret(path string) (string, error) {
	if v, ok := m.secrets[path]; ok {
		return v, nil
	}
	return "", errors.New("no such file or directory")
}
