//go:build contract

package contract

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"edgerunner/internal/biz"
	"edgerunner/internal/runner/protocol"
)

func TestRepositoriesAreReadOnlyAndNothingExecutes(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t)
	r := newLab(t, nil).create(t, w)
	var found map[string]string
	inspect(t, r, w, biz.PlaywrightRun{}, `
  const script = (dir: string) => {
    fs.writeFileSync(dir + '/x.sh', '#!/bin/sh\necho ran\n');
    fs.chmodSync(dir + '/x.sh', 0o755);
    return run(dir + '/x.sh');
  };
  found = {
    'read repository': attempt(() => fs.readFileSync('/repos/shop/README.md', 'utf8')),
    'create in repository': attempt(() => fs.writeFileSync('/repos/shop/new', '')),
    'change repository': attempt(() => fs.appendFileSync('/repos/shop/README.md', 'x')),
    'delete from repository': attempt(() => fs.unlinkSync('/repos/shop/README.md')),
    'execute in repository': run('/repos/shop/run.sh'),
    'execute QA Asset': script('/qa'),
    'execute artifact': script('/artifacts'),
    'execute in /tmp': script('/tmp'),
    'execute in /dev/shm': script('/dev/shm'),
    'execute in the home directory': script(process.env.HOME!),
    'change the image': attempt(() => fs.writeFileSync('/opt/runner/mcp/evil', '')),
    'change /repos': attempt(() => fs.mkdirSync('/repos/other')),
  };`, &found)
	want := map[string]string{
		"read repository": "The shop sells teapots.\n", "create in repository": "EROFS", "change repository": "EROFS", "delete from repository": "EROFS",
		"execute in repository": "EACCES", "execute QA Asset": "EACCES", "execute artifact": "EACCES", "execute in /tmp": "EACCES",
		"execute in /dev/shm": "EACCES", "execute in the home directory": "EACCES", "change the image": "EROFS", "change /repos": "EROFS",
	}
	compare(t, found, want)
	// The runner writes as the owner of the Workspace, who can clean up.
	if err := os.Remove(filepath.Join(w.AssetsDir, "x.sh")); err != nil {
		t.Error(err)
	}
}

func TestProgramsHaveNoPrivileges(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t)
	r := newLab(t, nil).create(t, w)
	var found map[string]string
	inspect(t, r, w, biz.PlaywrightRun{}, `
  const status = Object.fromEntries(fs.readFileSync('/proc/self/status', 'utf8').split('\n').map((line) => line.split(':\t')));
  found = {
    'user': String(process.getuid!()), 'groups': String(process.getgroups!().filter((id) => id !== process.getgid!())),
    'name': require('node:os').userInfo().username,
    'capabilities': [status.CapInh, status.CapPrm, status.CapEff, status.CapBnd, status.CapAmb].join(' '),
    'no new privileges': status.NoNewPrivs,
    'user namespace': run('unshare', '--user', 'true').includes('Operation not permitted') ? 'refused' : 'allowed',
    'remount': run('mount', '-o', 'remount,bind,rw,exec', '/repos/shop').endsWith('[0]') ? 'allowed' : 'refused',
    'firewall': run('/usr/sbin/nft', 'flush', 'ruleset').endsWith('[0]') ? 'allowed' : 'refused',
    'environment of the daemon': attempt(() => fs.readFileSync('/proc/1/environ')),
    'connection of the daemon': attempt(() => fs.readdirSync('/proc/1/fd')),
    'kill the daemon': attempt(() => process.kill(1, 'SIGKILL')),
    'memory': fs.readFileSync('/sys/fs/cgroup/memory.max', 'utf8').trim(),
    'swap': fs.readFileSync('/sys/fs/cgroup/memory.swap.max', 'utf8').trim(),
    'processes': fs.readFileSync('/sys/fs/cgroup/pids.max', 'utf8').trim(),
  };`, &found)
	none := "0000000000000000"
	compare(t, found, map[string]string{
		"user": strconv.Itoa(w.UserID), "groups": "", "name": "runner",
		"capabilities": strings.Join([]string{none, none, none, none, none}, " "), "no new privileges": "1",
		"user namespace": "refused", "remount": "refused", "firewall": "refused",
		"environment of the daemon": "EACCES", "connection of the daemon": "EACCES",
		// The signal is sent, but the kernel protects the main process.
		"kill the daemon": "true",
		"memory":          "1073741824", "swap": "0", "processes": "256",
	})
}

func TestRunnerSeesOnlyItsWorkspace(t *testing.T) {
	t.Parallel()
	w := newWorkspace(t)
	r := newLab(t, nil).create(t, w)
	var found struct {
		Repositories []string
		Disks        []string
	}
	inspect(t, r, w, biz.PlaywrightRun{}, `
  const mounts = fs.readFileSync('/proc/self/mountinfo', 'utf8').trim().split('\n').map((line) => line.split(' '));
  const virtual = ['proc', 'sysfs', 'tmpfs', 'devpts', 'mqueue', 'cgroup2', 'cgroup'];
  found = {
    Repositories: fs.readdirSync('/repos'),
    Disks: mounts.filter((m) => !virtual.includes(m[m.indexOf('-') + 1])).map((m) => m[4])
      .filter((target) => !['/etc/hostname', '/etc/hosts', '/etc/resolv.conf'].includes(target)).sort(), // Docker's.
  };`, &found)
	if !slices.Equal(found.Repositories, []string{"shop"}) {
		t.Errorf("/repos holds %v", found.Repositories)
	}
	if want := []string{"/", "/artifacts", "/qa", "/repos/shop"}; !slices.Equal(found.Disks, want) {
		t.Errorf("mounted are %v, want %v", found.Disks, want)
	}
}

// TestRunnerThatCannotBeClosedDoesNotStart takes away what the setup needs,
// as an engine or a security module of the host may.
func TestRunnerThatCannotBeClosedDoesNotStart(t *testing.T) {
	t.Parallel()
	setup := `{"userId":1000,"groupId":1000,"readOnly":[],"writable":["/qa"]}`
	volume := "--tmpfs=/qa"
	for name, c := range map[string]struct {
		args  []string
		setup string
		want  string
	}{
		"closed":             {[]string{"--read-only", volume, "--cap-add=SYS_ADMIN", "--cap-add=NET_ADMIN"}, setup, protocol.ReadyLine},
		"no mounting":        {[]string{"--read-only", volume, "--cap-add=NET_ADMIN"}, setup, "operation not permitted"},
		"no firewall":        {[]string{"--read-only", volume, "--cap-add=SYS_ADMIN"}, setup, "close the network"},
		"writable image":     {[]string{volume, "--cap-add=SYS_ADMIN", "--cap-add=NET_ADMIN"}, setup, "the root file system is writable"},
		"missing Workspace":  {[]string{"--read-only", "--cap-add=SYS_ADMIN", "--cap-add=NET_ADMIN"}, setup, "make /qa noexec"},
		"root":               {[]string{"--read-only", volume, "--cap-add=SYS_ADMIN", "--cap-add=NET_ADMIN"}, `{"userId":0,"groupId":0}`, "must not run as root"},
		"unexpected mount":   {[]string{"--read-only", volume, "--tmpfs=/repos/shop", "--cap-add=SYS_ADMIN", "--cap-add=NET_ADMIN"}, setup, "unexpected mount at /repos/shop"},
		"daemon as its user": {[]string{"--read-only", volume, "--user=1000"}, setup, "operation not permitted"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			args := slices.Concat([]string{"run", "--rm", "--cap-drop=ALL", "--cap-add=SETUID", "--cap-add=SETGID", "--cap-add=SETPCAP"}, c.args,
				[]string{runnerImage, protocol.CommandStart, c.setup})
			// Its input is empty, so a daemon that starts ends at once.
			out, err := exec.Command("docker", args...).CombinedOutput()
			if !strings.Contains(string(out), c.want) || (err == nil) != (name == "closed") {
				t.Errorf("%v: %s", err, out)
			}
			if name != "closed" && strings.Contains(string(out), protocol.ReadyLine) {
				t.Error("the daemon started")
			}
		})
	}
}

func compare(t *testing.T, found, want map[string]string) {
	t.Helper()
	for name, expected := range want {
		if found[name] != expected {
			t.Errorf("%s: %q, want %q", name, found[name], expected)
		}
	}
	for name := range found {
		if _, ok := want[name]; !ok {
			t.Errorf("%s is not expected", name)
		}
	}
}
