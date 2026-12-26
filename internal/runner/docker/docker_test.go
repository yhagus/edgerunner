package docker

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"

	"edgerunner/internal/runner/protocol"
)

func TestServicesAreDeniedWhereAContainerFindsThem(t *testing.T) {
	t.Parallel()
	denied, err := Services("10.1.2.3:5432", "[fd12::1]:6379", ":8000")(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	ports := map[uint16]int{}
	for _, d := range denied {
		got = append(got, d.String())
		ports[d.Port]++
		if d.Network.Addr().IsLoopback() || d.Network.Addr().IsUnspecified() {
			t.Errorf("%s means the container itself", d)
		}
	}
	for _, want := range []string{"10.1.2.3/32:5432", "[fd12::1/128]:6379"} {
		if !slices.Contains(got, want) {
			t.Errorf("denied %v, want %s among them", got, want)
		}
	}
	own, err := ownAddresses()
	if err != nil {
		t.Fatal(err)
	}
	if ports[8000] != len(own) {
		t.Errorf("port 8000 is denied on %d of the host's %d addresses", ports[8000], len(own))
	}
	if _, err := Services("no-port")(t.Context()); err == nil {
		t.Error("an address without a port is accepted")
	}
}

func TestDestinationKeepsItsMeaning(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"10.1.2.3": "10.1.2.3/32", "10.1.0.0/16": "10.1.0.0/16", "10.1.2.3:443": "10.1.2.3/32:443", "10.1.0.0/16:443": "10.1.0.0/16:443",
		"fd12::1": "fd12::1/128", "[fd12::/16]:443": "[fd12::/16]:443",
	} {
		first, err := protocol.ParseDestination(text)
		if err != nil || first.String() != want {
			t.Errorf("ParseDestination(%q) = %s, %v, want %s", text, first, err, want)
			continue
		}
		if again, err := protocol.ParseDestination(first.String()); err != nil || again != first {
			t.Errorf("ParseDestination(%q) = %v, %v, want %v", first, again, err, first)
		}
	}
	for _, text := range []string{"", "host", "host:443", "10.1.2.3:", "10.1.2.3:0", "10.1.2.3:65536", "10.1.2.3/8", "[fd12::1", "[fd12::1]", "fe80::1%eth0", "::ffff:10.1.2.3", "10.1.2.3 ; accept"} {
		if d, err := protocol.ParseDestination(text); err == nil {
			t.Errorf("ParseDestination(%q) = %s, want an error", text, d)
		}
	}
}

func TestCheckTellsWhatIsMissing(t *testing.T) {
	t.Parallel()
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/images/") && !strings.HasSuffix(r.URL.Path, "/images/runner:built/json") {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"no such thing"}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer engine.Close()
	stopped := httptest.NewServer(http.NotFoundHandler())
	stopped.Close()

	for _, tc := range []struct {
		name, engine, image string
		// mention is what the error must name. Empty means there is none.
		mention string
	}{
		{"ready", engine.URL, "runner:built", ""},
		{"no image", engine.URL, "runner:missing", "make runner-image"},
		{"no engine", stopped.URL, "runner:built", "DOCKER_HOST"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			launcher, err := New(Options{Host: strings.Replace(tc.engine, "http://", "tcp://", 1), Image: tc.image, Logger: slog.New(slog.DiscardHandler)})
			if err != nil {
				t.Fatal(err)
			}
			defer launcher.Close()
			err = launcher.Check(t.Context())
			if tc.mention == "" {
				if err != nil {
					t.Errorf("Check() = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.mention) {
				t.Errorf("Check() = %v, want an error that mentions %q", err, tc.mention)
			}
		})
	}
}

func TestAbandoned(t *testing.T) {
	t.Parallel()
	now := time.Now()
	old, young := now.Add(-time.Hour).Unix(), now.Add(-time.Minute).Unix()
	for _, c := range []struct {
		name    string
		summary container.Summary
		want    bool
	}{
		{"about to start", container.Summary{State: container.StateCreated, Created: young}, false},
		{"never started", container.Summary{State: container.StateCreated, Created: old}, true},
		{"ended without being removed", container.Summary{State: container.StateExited, Created: old}, true},
		{"at work", container.Summary{State: container.StateRunning, Created: old, Labels: map[string]string{labelExpires: "99999999999"}}, false},
		{"at work for too long", container.Summary{State: container.StateRunning, Created: old, Labels: map[string]string{labelExpires: "1"}}, true},
		{"at work without a time", container.Summary{State: container.StateRunning, Created: old}, false},
	} {
		if got := abandoned(c.summary, now); got != c.want {
			t.Errorf("%s: abandoned = %t, want %t", c.name, got, c.want)
		}
	}
}
