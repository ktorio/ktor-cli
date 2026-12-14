package command

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ktorio/ktor-cli/internal/app"
	"github.com/ktorio/ktor-cli/internal/app/cli"
)

type completionTransport func(*http.Request) (*http.Response, error)

func (transport completionTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}

func TestComplete(t *testing.T) {
	t.Setenv("GEN_BASEURL", "https://ktor.example")

	for _, shell := range []struct {
		name, registration string
	}{
		{"bash", "complete -F _ktor_complete ktor"},
		{"fish", "complete -c ktor"},
		{"zsh", "compdef _ktor ktor"},
	} {
		t.Run(shell.name, func(t *testing.T) {
			for _, tc := range []struct {
				name               string
				failingPath        string
				wantModule         bool
				wantLookupAttempts int
			}{
				{"online", "", true, 2},
				{"settings unavailable", "/project/settings", false, 1},
				{"artifacts unavailable", "/artifacts/3.0.0/list", false, 2},
			} {
				t.Run(tc.name, func(t *testing.T) {
					attempts := 0
					client := &http.Client{Transport: completionTransport(func(req *http.Request) (*http.Response, error) {
						attempts++
						path := req.URL.Path
						if path == tc.failingPath {
							return nil, errors.New("unavailable")
						}
						var body string
						switch path {
						case "/project/settings":
							body = `{"ktor_version":{"default_id":"3.0.0"}}`
						case "/artifacts/3.0.0/list":
							body = `["ktor-test-module"]`
						default:
							t.Fatalf("unexpected request path %q", path)
						}
						return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
					})}

					got, err := Complete(client, shell.name)
					if err != nil {
						t.Fatal(err)
					}
					if !strings.Contains(got, shell.registration) || !strings.Contains(got, "new") || !strings.Contains(got, "add") {
						t.Errorf("missing static completions in %q", got)
					}
					if hasModule := strings.Contains(got, "test-module"); hasModule != tc.wantModule {
						t.Errorf("module suggestion present = %t, want %t", hasModule, tc.wantModule)
					}
					if attempts != tc.wantLookupAttempts {
						t.Errorf("lookup attempts = %d, want %d", attempts, tc.wantLookupAttempts)
					}
				})
			}
		})
	}
}

func TestCompleteUnrecognizedShell(t *testing.T) {
	client := &http.Client{Transport: completionTransport(func(req *http.Request) (*http.Response, error) {
		t.Fatalf("unexpected lookup for unrecognized shell: %s", req.URL.Path)
		return nil, errors.New("unexpected lookup")
	})}
	got, err := Complete(client, "other")
	var appErr *app.Error
	var shellErr *cli.ShellError
	if got != "" || !errors.As(err, &appErr) || appErr.Kind != app.UnrecognizedShellError ||
		!errors.As(appErr.Err, &shellErr) || shellErr.Shell != "other" {
		t.Fatalf("Complete returned %q, %v, want unrecognized shell error", got, err)
	}
}
