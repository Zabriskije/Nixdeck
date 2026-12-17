package main

import (
	"reflect"
	"testing"
)

func TestParseNeeds(t *testing.T) {
	got := parseNeeds("docker-app.service=docker-db.service+docker-redis.service,,docker-x.service=,docker-y.service")
	want := map[string][]string{"docker-app.service": {"docker-db.service", "docker-redis.service"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := parseNeeds(""); len(got) != 0 {
		t.Errorf("empty: got %v", got)
	}
}
