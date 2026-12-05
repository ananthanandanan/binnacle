package inventory

import "testing"

func TestImageTag(t *testing.T) {
	tests := map[string]string{
		"123456789012.dkr.ecr.eu-west-1.amazonaws.com/ledger-api:b58d1e7": "b58d1e7",
		"registry.example.com:5000/team/app:v1.4.2":                       "v1.4.2",
		"registry.example.com:5000/team/app":                              "",
		"nginx":                                                           "",
		"nginx:1.27":                                                      "1.27",
		"repo/app@sha256:1a2b3c4d5e6f7a8b":                                "sha256:1a2b3c4",
		"repo/app:v2@sha256:ffff":                                         "sha256:ffff",
		"":                                                                "",
	}
	for in, want := range tests {
		if got := ImageTag(in); got != want {
			t.Errorf("ImageTag(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMainImage(t *testing.T) {
	router := Container{Name: "log-router", Image: "fluent-bit:2", Essential: true}
	app := Container{Name: "ledger-api", Image: "ledger-api:abc", Essential: true}
	helper := Container{Name: "helper", Image: "helper:1"}
	tests := []struct {
		cs   []Container
		want string
	}{
		{[]Container{router, app}, "ledger-api:abc"},
		{[]Container{helper, router}, "fluent-bit:2"},
		{[]Container{helper}, "helper:1"},
		{nil, ""},
	}
	for _, tt := range tests {
		if got := MainImage("ledger-api", tt.cs); got != tt.want {
			t.Errorf("MainImage(%v) = %q, want %q", tt.cs, got, tt.want)
		}
	}
}
