package alerts

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/pkg/router"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Field is one thing a service asks for, in the order its form shows them.
type Field struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Placeholder string `json:"placeholder,omitempty"`
	// Hint says, under the field, where to find what it asks.
	Hint string `json:"hint,omitempty"`
	// Secret is a token or password: the API never sends it back, and an empty one keeps it.
	Secret   bool `json:"secret,omitempty"`
	Optional bool `json:"optional,omitempty"`
}

// Service is a kind of channel: what its form asks, and the URL Shoutrrr reads that it makes.
type Service struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Note says what the service needs before its fields can be filled: shown above them, its
	// names between backticks. Docs is the page on setting it up.
	Note   string  `json:"note,omitempty"`
	Docs   string  `json:"docs,omitempty"`
	Fields []Field `json:"fields"`
	// url makes Shoutrrr's URL from the fields, all there but the optional ones; destination says
	// where it sends, without a secret.
	url         func(f map[string]string) (string, error)
	destination func(f map[string]string) string
}

// FieldError is a field the form must correct.
type FieldError struct {
	Field string
	Msg   string
	// Shoutrrr: it is Shoutrrr that does not read the URL the fields make, and Msg, its words, may
	// quote a secret.
	Shoutrrr bool
}

func (e *FieldError) Error() string { return e.Msg }

func fieldError(field, format string, a ...any) error {
	return &FieldError{Field: field, Msg: fmt.Sprintf(format, a...)}
}

// webhook reads a URL a service shows to paste, whose host and path match.
func webhook(field, raw, host string, path *regexp.Regexp) ([]string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || (u.Host != host && !strings.HasSuffix(u.Host, "."+host)) {
		return nil, fieldError(field, "Paste the URL that starts with `https://%s`.", host)
	}
	m := path.FindStringSubmatch(u.Path)
	if m == nil {
		return nil, fieldError(field, "This is not a webhook URL: copy it again from the service.")
	}
	return m[1:], nil
}

// server reads a server's address: https when it does not say, its path kept.
func server(field, raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, fieldError(field, "Write the server's address, like `https://example.com`.")
	}
	u.Path = strings.TrimSuffix(u.Path, "/")
	return u, nil
}

// insecure adds what a server reached over http needs.
func insecure(u *url.URL, q url.Values) {
	if u.Scheme == "http" {
		q.Set("disabletls", "yes")
	}
}

// list splits a comma separated field.
func list(s string) []string {
	var out []string
	for item := range strings.SplitSeq(s, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

var (
	discordPath = regexp.MustCompile(`^/api(?:/v\d+)?/webhooks/(\d+)/([\w-]+)/?$`)
	slackPath   = regexp.MustCompile(`^/services/(\w+)/(\w+)/(\w+)/?$`)
	teamsPath   = regexp.MustCompile(`^(/powerautomate/automations/direct/workflows/.+)$`)
	ntfyTopic   = regexp.MustCompile(`^[\w-]{1,64}$`)
	botToken    = regexp.MustCompile(`^\d+:[\w-]+$`)
)

// docs is where Shoutrrr's pages on the services start.
const docs = "https://shoutrrr.nickfedor.com/latest/services/"

// Services are the kinds of channel, in the order the form lists them.
var Services = []Service{
	{
		ID: "discord", Label: "Discord",
		Docs: docs + "chat/discord/",
		Fields: []Field{{
			Key: "webhook", Label: "Webhook URL", Secret: true,
			Placeholder: "https://discord.com/api/webhooks/…",
			Hint:        "In the channel's settings: Integrations, Webhooks.",
		}},
		url: func(f map[string]string) (string, error) {
			m, err := webhook("webhook", f["webhook"], "discord.com", discordPath)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("discord://%s@%s", m[1], m[0]), nil
		},
		destination: func(map[string]string) string { return "Webhook" },
	},
	{
		ID: "generic", Label: "Generic",
		Note: "Sends the alert as JSON, `title` and `message`, in a POST to the URL.",
		Fields: []Field{
			{Key: "url", Label: "URL", Placeholder: "https://example.com/hook"},
			{
				Key: "authorization", Label: "Authorization header", Secret: true, Optional: true,
				Placeholder: "Bearer …",
			},
		},
		url: func(f map[string]string) (string, error) {
			u, err := url.Parse(strings.TrimSpace(f["url"]))
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return "", fieldError("url", "Write the whole URL, like `https://example.com/hook`.")
			}
			q := u.Query()
			q.Set("template", "json")
			if a := strings.TrimSpace(f["authorization"]); a != "" {
				q.Set("@Authorization", a)
			}
			u.RawQuery = q.Encode()
			return "generic+" + u.String(), nil
		},
		destination: func(f map[string]string) string {
			if u, err := url.Parse(f["url"]); err == nil {
				return u.Host + u.Path
			}
			return ""
		},
	},
	{
		ID: "gotify", Label: "Gotify",
		Docs: docs + "push/gotify/",
		Fields: []Field{
			{Key: "server", Label: "Server", Placeholder: "https://gotify.example.com"},
			{
				Key: "token", Label: "App token", Secret: true,
				Hint: "In Gotify: Apps, Create application.",
			},
		},
		url: func(f map[string]string) (string, error) {
			u, err := server("server", f["server"])
			if err != nil {
				return "", err
			}
			q := url.Values{}
			insecure(u, q)
			out := url.URL{Scheme: "gotify", Host: u.Host, Path: u.Path + "/" + strings.TrimSpace(f["token"]), RawQuery: q.Encode()}
			return out.String(), nil
		},
		destination: func(f map[string]string) string { return hostOf(f["server"]) },
	},
	{
		ID: "matrix", Label: "Matrix",
		Docs: docs + "chat/matrix/",
		Fields: []Field{
			{Key: "server", Label: "Homeserver", Placeholder: "https://matrix.example.com"},
			{
				Key: "token", Label: "Access token", Secret: true,
				Hint: "Of the account that sends, which must be in the rooms.",
			},
			{Key: "rooms", Label: "Rooms", Placeholder: "!abc:example.com, #alerts:example.com", Hint: "Comma separated."},
		},
		url: func(f map[string]string) (string, error) {
			u, err := server("server", f["server"])
			if err != nil {
				return "", err
			}
			rooms := list(f["rooms"])
			if len(rooms) == 0 {
				return "", fieldError("rooms", "Write at least one room.")
			}
			q := url.Values{"rooms": {strings.Join(rooms, ",")}}
			insecure(u, q)
			out := url.URL{Scheme: "matrix", User: url.UserPassword("", strings.TrimSpace(f["token"])), Host: u.Host, Path: "/", RawQuery: q.Encode()}
			return out.String(), nil
		},
		destination: func(f map[string]string) string { return strings.Join(list(f["rooms"]), ", ") },
	},
	{
		ID: "ntfy", Label: "ntfy",
		Docs: docs + "push/ntfy/",
		Fields: []Field{
			{Key: "server", Label: "Server", Placeholder: "https://ntfy.sh"},
			{Key: "topic", Label: "Topic", Placeholder: "alerts", Hint: "On ntfy.sh anyone can read a topic: pick one hard to guess."},
			{Key: "token", Label: "Access token", Secret: true, Optional: true},
		},
		url: func(f map[string]string) (string, error) {
			u, err := server("server", f["server"])
			if err != nil {
				return "", err
			}
			topic := strings.TrimSpace(f["topic"])
			if !ntfyTopic.MatchString(topic) {
				return "", fieldError("topic", "Use up to 64 letters, digits, `_` and `-`.")
			}
			q := url.Values{}
			insecure(u, q)
			out := url.URL{Scheme: "ntfy", Host: u.Host, Path: u.Path + "/" + topic, RawQuery: q.Encode()}
			if t := strings.TrimSpace(f["token"]); t != "" {
				out.User = url.UserPassword("", t)
			}
			return out.String(), nil
		},
		destination: func(f map[string]string) string {
			return hostOf(f["server"]) + "/" + strings.TrimSpace(f["topic"])
		},
	},
	{
		ID: "signal", Label: "Signal",
		Docs: docs + "chat/signal/",
		Note: "Needs a `signal-cli-rest-api` server, linked to the number that sends.",
		Fields: []Field{
			{Key: "server", Label: "Server", Placeholder: "http://localhost:8080"},
			{Key: "from", Label: "From", Placeholder: "+123456789", Hint: "The number linked to the server."},
			{Key: "to", Label: "To", Placeholder: "+123456789, group.…", Hint: "Numbers or groups, comma separated."},
		},
		url: func(f map[string]string) (string, error) {
			u, err := server("server", f["server"])
			if err != nil {
				return "", err
			}
			from := strings.TrimSpace(f["from"])
			if !strings.HasPrefix(from, "+") {
				return "", fieldError("from", "Write the number with its country code, like `+123456789`.")
			}
			to := list(f["to"])
			if len(to) == 0 {
				return "", fieldError("to", "Write at least one number or group.")
			}
			q := url.Values{}
			insecure(u, q)
			path := "/" + url.PathEscape(from)
			for _, r := range to {
				path += "/" + url.PathEscape(r)
			}
			out := url.URL{Scheme: "signal", Host: u.Host, RawPath: path, RawQuery: q.Encode()}
			out.Path, _ = url.PathUnescape(path)
			return out.String(), nil
		},
		destination: func(f map[string]string) string { return strings.Join(list(f["to"]), ", ") },
	},
	{
		ID: "slack", Label: "Slack",
		Docs: docs + "chat/slack/",
		Fields: []Field{{
			Key: "webhook", Label: "Webhook URL", Secret: true,
			Placeholder: "https://hooks.slack.com/services/…",
			Hint:        "From an app with Incoming Webhooks on, for the channel.",
		}},
		url: func(f map[string]string) (string, error) {
			m, err := webhook("webhook", f["webhook"], "hooks.slack.com", slackPath)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("slack://hook:%s-%s-%s@webhook", m[0], m[1], m[2]), nil
		},
		destination: func(map[string]string) string { return "Webhook" },
	},
	{
		ID: "smtp", Label: "SMTP",
		Docs: docs + "email/smtp/",
		Fields: []Field{
			{Key: "server", Label: "Server", Placeholder: "smtp.example.com:587", Hint: "With its port: 587 for STARTTLS, 465 for TLS."},
			{Key: "username", Label: "Username", Optional: true},
			{Key: "password", Label: "Password", Secret: true, Optional: true},
			{Key: "from", Label: "From", Placeholder: "alerts@example.com"},
			{Key: "to", Label: "To", Placeholder: "me@example.com", Hint: "Comma separated."},
		},
		url: func(f map[string]string) (string, error) {
			host, port, err := net.SplitHostPort(strings.TrimSpace(f["server"]))
			if err != nil || host == "" {
				return "", fieldError("server", "Write the server with its port, like `smtp.example.com:587`.")
			}
			from := strings.TrimSpace(f["from"])
			if !strings.Contains(from, "@") {
				return "", fieldError("from", "Write an email address.")
			}
			to := list(f["to"])
			if len(to) == 0 {
				return "", fieldError("to", "Write at least one email address.")
			}
			q := url.Values{"fromaddress": {from}, "toaddresses": {strings.Join(to, ",")}}
			out := url.URL{Scheme: "smtp", Host: net.JoinHostPort(host, port), Path: "/", RawQuery: q.Encode()}
			if user := strings.TrimSpace(f["username"]); user != "" {
				out.User = url.UserPassword(user, f["password"])
			} else {
				q.Set("auth", "None")
				out.RawQuery = q.Encode()
			}
			return out.String(), nil
		},
		destination: func(f map[string]string) string { return strings.Join(list(f["to"]), ", ") },
	},
	{
		ID: "teams", Label: "Teams",
		Docs: docs + "chat/teams/",
		Fields: []Field{{
			Key: "webhook", Label: "Workflow URL", Secret: true,
			Placeholder: "https://….powerplatform.com/powerautomate/…",
			Hint:        "From a Power Automate workflow, started by “When a Teams webhook request is received”.",
		}},
		url: func(f map[string]string) (string, error) {
			raw := strings.TrimSpace(f["webhook"])
			if _, err := webhook("webhook", raw, "api.powerplatform.com", teamsPath); err != nil {
				return "", err
			}
			return "teams://?" + url.Values{"host": {raw}}.Encode(), nil
		},
		destination: func(map[string]string) string { return "Workflow" },
	},
	{
		ID: "telegram", Label: "Telegram",
		Docs: docs + "chat/telegram/",
		Note: "Create a bot with `@BotFather`, then write to it, or add it to the group.",
		Fields: []Field{
			{Key: "token", Label: "Bot token", Secret: true, Placeholder: "123456:ABC…"},
			{
				Key: "chats", Label: "Chats", Placeholder: "123456789, @channel",
				Hint: "Chat IDs or public channels, comma separated. Forward a message to @shoutrrrbot to learn a chat's ID.",
			},
		},
		url: func(f map[string]string) (string, error) {
			token := strings.TrimSpace(f["token"])
			if !botToken.MatchString(token) {
				return "", fieldError("token", "Paste the token from @BotFather, like `123456:ABC…`.")
			}
			chats := list(f["chats"])
			if len(chats) == 0 {
				return "", fieldError("chats", "Write at least one chat.")
			}
			return fmt.Sprintf("telegram://%s@telegram?%s", token, url.Values{"chats": {strings.Join(chats, ",")}}.Encode()), nil
		},
		destination: func(f map[string]string) string { return strings.Join(list(f["chats"]), ", ") },
	},
	{
		ID: "zulip", Label: "Zulip",
		Docs: docs + "chat/zulip/",
		Fields: []Field{
			{Key: "server", Label: "Server", Placeholder: "https://example.zulipchat.com"},
			{Key: "email", Label: "Bot email", Placeholder: "alerts-bot@example.zulipchat.com"},
			{Key: "key", Label: "Bot API key", Secret: true, Hint: "In Zulip: Personal settings, Bots."},
			{Key: "stream", Label: "Channel", Placeholder: "alerts"},
			{Key: "topic", Label: "Topic", Optional: true, Placeholder: "notifications"},
		},
		url: func(f map[string]string) (string, error) {
			u, err := server("server", f["server"])
			if err != nil {
				return "", err
			}
			if !strings.Contains(f["email"], "@") {
				return "", fieldError("email", "Write the bot's email address.")
			}
			q := url.Values{"stream": {strings.TrimSpace(f["stream"])}}
			if t := strings.TrimSpace(f["topic"]); t != "" {
				q.Set("topic", t)
			}
			out := url.URL{Scheme: "zulip", User: url.UserPassword(strings.TrimSpace(f["email"]), strings.TrimSpace(f["key"])), Host: u.Host, Path: "/", RawQuery: q.Encode()}
			return out.String(), nil
		},
		destination: func(f map[string]string) string { return "#" + strings.TrimSpace(f["stream"]) },
	},
	{
		ID: "custom", Label: "Custom",
		Note:   "A Shoutrrr URL, for the services not listed.",
		Docs:   docs + "overview/",
		Fields: []Field{{Key: "url", Label: "URL", Secret: true, Placeholder: "pushover://shoutrrr:token@user/"}},
		url: func(f map[string]string) (string, error) {
			return strings.TrimSpace(f["url"]), nil
		},
	},
}

func hostOf(raw string) string {
	u, err := server("", raw)
	if err != nil {
		return ""
	}
	return u.Host + u.Path
}

// ServiceOf finds a service by its ID.
func ServiceOf(id string) (Service, bool) {
	for _, s := range Services {
		if s.ID == id {
			return s, true
		}
	}
	return Service{}, false
}

// Build makes Shoutrrr's URL from the fields, saying which one is wrong when it cannot, and
// checks that Shoutrrr reads it.
func (s Service) Build(f map[string]string) (string, error) {
	for _, field := range s.Fields {
		if !field.Optional && strings.TrimSpace(f[field.Key]) == "" {
			return "", fieldError(field.Key, "Fill it in.")
		}
	}
	raw, err := s.url(f)
	if err != nil {
		return "", err
	}
	if err := Check(raw); err != nil {
		// The fields made it, so the last one is as near as the message gets.
		return "", &FieldError{Field: s.Fields[len(s.Fields)-1].Key, Msg: fmt.Sprintf("This address is not valid: %s.", err), Shoutrrr: true}
	}
	return raw, nil
}

// Check says whether Shoutrrr reads a URL, and why not.
func Check(raw string) error {
	r, err := router.NewWithOptions(nil, types.SenderOptions{})
	if err != nil {
		return err
	}
	if _, err := r.Locate(raw); err != nil {
		return err
	}
	return nil
}

// Describe says, for a URL declared as it is, its service's label and where it sends.
func Describe(raw string) (label, destination string) {
	u, err := url.Parse(raw)
	if err != nil {
		return "Custom", ""
	}
	scheme, _, _ := strings.Cut(u.Scheme, "+")
	label = capitalize(scheme)
	if s, ok := ServiceOf(scheme); ok {
		label = s.Label
	}
	host := u.Hostname()
	switch scheme {
	case "discord", "slack", "teams", "telegram":
		host = ""
	case "generic":
		if inner, err := url.Parse(strings.TrimPrefix(raw, u.Scheme+":")); err == nil {
			host = inner.Hostname()
		}
	}
	return label, host
}

// capitalize names a service by its scheme, as a channel's service is named: pushover is Pushover.
func capitalize(scheme string) string {
	if scheme == "" {
		return ""
	}
	return strings.ToUpper(scheme[:1]) + scheme[1:]
}
