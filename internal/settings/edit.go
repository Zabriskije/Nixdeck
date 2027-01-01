package settings

import (
	"bytes"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/zabriskije/nixdeck/internal/meta"
)

// firstText is a new file's: every setting with its default, so what can change is there to see.
func firstText() []byte {
	root := &yaml.Node{Kind: yaml.MappingNode}
	s := Default()
	for _, l := range leaves(&s) {
		set(root, strings.Split(l.path, "."), l.value())
	}
	// What holds only single values goes on one line.
	for _, path := range []string{"images.update", "images.prune", "alerts.events.cpu", "alerts.events.memory", "alerts.events.temp", "alerts.events.disk", "alerts.events.restarts"} {
		mapping(root, strings.Split(path, ".")).Style = yaml.FlowStyle
	}
	put(mapping(root, []string{"containers"}), "links", &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle})
	a := mapping(root, []string{"alerts"})
	put(a, "muted", &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle})
	put(a, "channels", &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle})
	text, _ := encode(root)
	return append([]byte("# "+meta.Name+"'s settings, changed here or in the app: they apply at once, without a rebuild.\n# A secret (a token, a password) never goes here: only the path of the file it is in.\n\n"), text...)
}

func encode(n *yaml.Node) ([]byte, error) {
	var b bytes.Buffer
	d, err := yaml.NewDumper(&b, yaml.WithV3Defaults(), yaml.WithIndent(2), yaml.WithLineWidth(-1), yaml.WithQuotePreference(yaml.QuoteDouble))
	if err != nil {
		return nil, err
	}
	if err := d.Dump(n); err != nil {
		return nil, err
	}
	if err := d.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// edited is text with apply's change made to it: comments stay.
func edited(text []byte, apply func(root *yaml.Node)) ([]byte, error) {
	doc, p := document(text)
	if p != nil {
		return nil, &InvalidError{*p}
	}
	if doc != nil {
		apply(doc.Content[0])
		return encode(doc)
	}
	// Nothing but comments, if any: they stay on top.
	var out []byte
	for line := range bytes.Lines(text) {
		if bytes.HasPrefix(bytes.TrimSpace(line), []byte("#")) {
			out = append(out, line...)
		}
	}
	root := &yaml.Node{Kind: yaml.MappingNode}
	apply(root)
	body, err := encode(root)
	if len(out) > 0 {
		out = append(bytes.TrimRight(out, "\n"), "\n\n"...)
	}
	return append(out, body...), err
}

// index is where a mapping's key is, or -1.
func index(m *yaml.Node, key string) int {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if resolved(m.Content[i]).Value == key {
			return i
		}
	}
	return -1
}

// scalar is a value as a node: a text that would read as something else gets its quotes.
func scalar(v any) *yaml.Node {
	switch v := v.(type) {
	case bool:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(v)}
	case int:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(v)}
	case string:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v}
	}
	panic("settings: a value that is not a bool, an int or a string")
}

// put sets a mapping's key, in its place when it is there, with its comments.
func put(m *yaml.Node, key string, v *yaml.Node) {
	i := index(m, key)
	if i < 0 {
		if len(m.Content) == 0 {
			// One written empty ({}) opens on lines of its own.
			m.Style &^= yaml.FlowStyle
		}
		m.Content = append(m.Content, scalar(key), v)
		return
	}
	old := m.Content[i+1]
	v.HeadComment, v.LineComment, v.FootComment = old.HeadComment, old.LineComment, old.FootComment
	// A text keeps its quotes; a number or a yes that had some has none.
	if v.Tag == "!!str" && old.Kind == yaml.ScalarNode {
		v.Style = old.Style
	}
	m.Content[i+1] = v
}

func remove(m *yaml.Node, key string) {
	if i := index(m, key); i >= 0 {
		m.Content = slices.Delete(m.Content, i, i+2)
	}
}

// mapping is the one at path under m, made when missing. One that is an alias becomes its own
// copy, so what else uses the anchor stays as it was.
func mapping(m *yaml.Node, path []string) *yaml.Node {
	for _, key := range path {
		i := index(m, key)
		switch {
		case i < 0 || isNull(resolved(m.Content[i+1])):
			put(m, key, &yaml.Node{Kind: yaml.MappingNode})
		case m.Content[i+1].Kind == yaml.AliasNode:
			put(m, key, copied(m.Content[i+1].Alias))
		}
		m = m.Content[index(m, key)+1]
	}
	return m
}

func copied(n *yaml.Node) *yaml.Node {
	c := *n
	c.Anchor = ""
	c.Content = nil
	for _, child := range n.Content {
		c.Content = append(c.Content, copied(child))
	}
	return &c
}

// set writes a single value at path under root.
func set(root *yaml.Node, path []string, v any) {
	put(mapping(root, path[:len(path)-1]), path[len(path)-1], scalar(v))
}

// nameOf is how the file says a unit: its container, or whole when two have that name.
func nameOf(unit string, all []string) string {
	if n := container(unit); len(unitsOf(n, all)) == 1 {
		return n
	}
	return unit
}

// mute turns the alerts of units off or back on in the list, whose other names stay as they are.
func mute(root *yaml.Node, units, all []string, muted bool) {
	a := mapping(root, []string{"alerts"})
	list := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	if i := index(a, "muted"); i >= 0 && resolved(a.Content[i+1]).Kind == yaml.SequenceNode {
		if list = a.Content[i+1]; list.Kind == yaml.AliasNode {
			list = copied(list.Alias)
			a.Content[i+1] = list
		}
	} else {
		put(a, "muted", list)
	}
	var kept []*yaml.Node
	covered := map[string]bool{}
	for _, item := range list.Content {
		theirs := unitsOf(resolved(item).Value, all)
		if !muted && slices.ContainsFunc(theirs, func(u string) bool { return slices.Contains(units, u) }) {
			// Of two with this name, the other stays.
			for _, u := range theirs {
				if !slices.Contains(units, u) {
					kept = append(kept, scalar(u))
				}
			}
			continue
		}
		for _, u := range theirs {
			covered[u] = true
		}
		kept = append(kept, item)
	}
	if muted {
		for _, u := range units {
			if !covered[u] {
				covered[u] = true
				kept = append(kept, scalar(nameOf(u, all)))
			}
		}
	}
	list.Content = kept
}
