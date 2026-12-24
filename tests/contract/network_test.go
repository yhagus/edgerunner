//go:build contract

package contract

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/docker"
	"edgerunner/internal/runner/protocol"
)

// refused is what a connection gets that the rules reject.
const refused = "EHOSTUNREACH"

// listen accepts connections on the Docker host, like a service of the
// control plane does.
func listen(t *testing.T) (port uint16, rule protocol.Destination) {
	t.Helper()
	listener, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	_, rule = onHost(t, listener.Addr())
	return rule.Port, rule
}

func TestRunnerReachesOnlyWhatIsAllowed(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t)
	allowed, rule := listen(t)
	closed, _ := listen(t)
	r := newLab(t, []protocol.Destination{rule}).create(t, w)
	var found map[string]string
	inspect(t, r, w, biz.PlaywrightRun{}, fmt.Sprintf(`
  const internet = await connect('1.1.1.1', 443);
  const lookup = await require('node:dns/promises').resolve4('example.com').then(() => 'answered', (error: any) => error.code);
  found = {
    'allowed port of the host': await connect('host.docker.internal', %d),
    'other port of the host': await connect('host.docker.internal', %d),
    'cloud metadata': await connect('169.254.169.254', 80),
    'metadata of Azure': await connect('168.63.129.16', 80),
    'metadata over IPv6': await connect('fd00:ec2::254', 80),
    'private 10': await connect('10.0.0.1', 5432), 'private 172': await connect('172.17.0.1', 5432), 'private 192': await connect('192.168.0.1', 6379),
    'mapped address': await connect('::ffff:169.254.169.254', 80),
    // Without a connection to the internet, it does not answer. That is fine
    // here, being refused is not.
    'internet': internet === '`+refused+`' ? 'refused' : 'open',
    'DNS': ['ECONNREFUSED', 'ETIMEOUT', 'EREFUSED'].includes(lookup) ? lookup : 'works',
  };`, allowed, closed), &found)
	if found["metadata over IPv6"] == "ENETUNREACH" || found["metadata over IPv6"] == "EADDRNOTAVAIL" {
		found["metadata over IPv6"] = refused // There is no IPv6 at all.
	}
	compare(t, found, map[string]string{
		"allowed port of the host": "connected", "other port of the host": refused, "cloud metadata": refused, "metadata of Azure": refused,
		"metadata over IPv6": refused, "private 10": refused, "private 172": refused, "private 192": refused, "mapped address": refused,
		"internet": "open", "DNS": "works",
	})
}

// everything is a careless setting that allows all addresses.
var everything = []protocol.Destination{{Network: netip.MustParsePrefix("0.0.0.0/0")}}

func TestControlPlaneAndMetadataStayClosedWhenEverythingIsAllowed(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t)
	open, _ := listen(t)
	database, rule := listen(t)
	r := newLab(t, everything, func(o *docker.Options) {
		o.Deny = func(context.Context) ([]protocol.Destination, error) { return []protocol.Destination{rule}, nil }
	}).create(t, w)
	var found map[string]string
	inspect(t, r, w, biz.PlaywrightRun{}, fmt.Sprintf(`
  found = {
    'other service': await connect('host.docker.internal', %d),
    'database': await connect('host.docker.internal', %d),
    'cloud metadata': await connect('169.254.169.254', 80),
  };`, open, database), &found)
	compare(t, found, map[string]string{"other service": "connected", "database": refused, "cloud metadata": refused})
}

func TestRunnersCannotReachEachOther(t *testing.T) {
	t.Parallel()
	l := newLab(t, everything)
	listening, trying := newWorkspace(t), newWorkspace(t)
	server, client := l.create(t, listening), l.create(t, trying)
	write(t, filepath.Join(listening.AssetsDir, "tests/api/listen.spec.ts"), `
import { test } from '@playwright/test';
import fs from 'node:fs';
import net from 'node:net';
import os from 'node:os';
test('listens', async () => {
  const address = Object.values(os.networkInterfaces()).flat().find((i) => i && !i.internal && i.family === 'IPv4')!.address;
  await new Promise<void>((resolve) => net.createServer((socket) => socket.end()).listen(7000, '0.0.0.0', resolve));
  // Its own address works, so there is something to reach.
  await new Promise<void>((resolve, reject) => net.connect(7000, address).once('connect', () => resolve()).once('error', reject));
  fs.writeFileSync('/artifacts/address.tmp', address);
  fs.renameSync('/artifacts/address.tmp', '/artifacts/address');
  while (!fs.existsSync('/qa/stop')) await new Promise((resolve) => setTimeout(resolve, 50));
});
`)
	ended := make(chan string, 1)
	go func() {
		result, err := server.Playwright(t.Context(), biz.PlaywrightRun{Mode: biz.PlaywrightAPI, Timeout: time.Minute}, func(biz.PlaywrightEvent) {})
		ended <- fmt.Sprint(result.Outcome, err)
	}()
	var address string
	for deadline := time.Now().Add(20 * time.Second); address == ""; time.Sleep(20 * time.Millisecond) {
		data, _ := os.ReadFile(filepath.Join(listening.ArtifactsDir, "address"))
		if address = string(data); time.Now().After(deadline) {
			t.Fatal("the runner does not listen")
		}
	}
	var found string
	inspect(t, client, trying, biz.PlaywrightRun{}, fmt.Sprintf(`found = await connect('%s', 7000);`, address), &found)
	if found == "connected" {
		t.Error("a runner reached another one")
	}
	write(t, filepath.Join(listening.AssetsDir, "stop"), "")
	if outcome := <-ended; outcome != "completed<nil>" && outcome != "completed <nil>" {
		t.Errorf("the listening run: %s", outcome)
	}
}

func TestRunnerRefusesTheNetworkOfTheHost(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t)
	l := newLab(t, nil, func(o *docker.Options) { o.Network = "host" })
	_, err := l.Create(t.Context(), biz.RunnerSpec{Workspace: w, Limits: limits})
	if err == nil || !strings.Contains(err.Error(), "RUNNER_NETWORK") {
		t.Errorf("Create: %v", err)
	}
}
