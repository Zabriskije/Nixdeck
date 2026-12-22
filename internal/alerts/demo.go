package alerts

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"strings"
)

// Demo is a sender that only logs what it would send: the demo's channels lead nowhere. Pushover
// always fails, so what a failure shows can be seen.
type Demo struct{}

func (Demo) Send(_ context.Context, url string, m Message) error {
	if strings.HasPrefix(url, "pushover://") {
		return errors.New("failed to send notification to Pushover device: got HTTP status 400 Bad Request: the API key is invalid")
	}
	slog.Info("demo alert", "title", m.Title, "text", m.Text)
	return nil
}

// demoChannels are the demo's, as the dialog would name them.
var demoChannels = []Channel{
	{Name: "SMTP", Service: "smtp", Fields: map[string]string{
		"server": "smtp.example.com:587", "username": "alerts@example.com", "password": "demo",
		"from": "alerts@example.com", "to": "me@example.com",
	}},
	{Name: "Telegram", Service: "telegram", Fields: map[string]string{
		"token": "123456:ABCdefGHIjklMNOpqrSTUvwxYZ", "chats": "123456789",
	}},
	{Name: "Pushover", Service: "custom", Fields: map[string]string{
		"url": "pushover://shoutrrr:token@user/",
	}},
}

// NewDemo is New with the Demo sender and, on the first start (no file yet), a few channels.
func NewDemo(file string, declared []Declared) (*Alerts, error) {
	fresh := file == ""
	if !fresh {
		_, err := os.Stat(file)
		fresh = errors.Is(err, fs.ErrNotExist)
	}
	a, err := New(file, declared, Demo{})
	if err != nil || !fresh {
		return a, err
	}
	for _, c := range demoChannels {
		if _, err := a.Add(c); err != nil {
			return nil, err
		}
	}
	return a, nil
}
