package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const ours = "# techo5-netbird: NetBird's resolver\nnameserver 100.64.3.254\n"

func TestResolverAddress(t *testing.T) {
	for in, want := range map[string]string{
		"100.64.0.20/16":  "100.64.255.254",
		"100.64.0.5/22":   "100.64.3.254",
		"100.64.3.255/22": "100.64.3.254",
		"10.0.0.1/30":     "10.0.0.2",
	} {
		if got, err := resolverAddress(in); err != nil || got.String() != want {
			t.Errorf("%s: %v %v, want %s", in, got, err, want)
		}
	}
	for _, in := range []string{"", "100.64.0.5", "100.64.0.5/33", "100.64.0.4/31", "100.64.0.5/32",
		"fd00::5/64", "::ffff:100.64.0.5/118", "kitchen/22", "10.0.0.2/30"} {
		if got, err := resolverAddress(in); err == nil {
			t.Errorf("%q: %v, want none", in, got)
		}
	}
}

func TestResolverEntry(t *testing.T) {
	const addr = "100.64.3.254"
	for name, c := range map[string]struct{ conf, want string }{
		"one server":         {"nameserver 192.168.1.1\n", ours + "nameserver 192.168.1.1\n"},
		"a search domain":    {"search lan\nnameserver 192.168.1.1\n", "search lan\n" + ours + "nameserver 192.168.1.1\n"},
		"three servers":      {"nameserver 192.168.1.1\nnameserver 192.168.1.2\nnameserver 192.168.1.3\n", ours + "nameserver 192.168.1.1\nnameserver 192.168.1.2\nnameserver 192.168.1.3\n"},
		"comments, options":  {"# by hand\n\noptions timeout:2\n;nameserver 192.168.1.9\n  nameserver\t192.168.1.1 # router\noptions ndots:1\n", "# by hand\n\noptions timeout:2\n;nameserver 192.168.1.9\n" + ours + "  nameserver\t192.168.1.1 # router\noptions ndots:1\n"},
		"no newline at end":  {"search lan\nnameserver 192.168.1.1", "search lan\n" + ours + "nameserver 192.168.1.1"},
		"IPv6 server":        {"nameserver fd00::1\n", ours + "nameserver fd00::1\n"},
		"after other server": {"nameserver 192.168.1.1\nsearch lan\n", ours + "nameserver 192.168.1.1\nsearch lan\n"},
	} {
		got, added := withResolver(c.conf, addr)
		if !added || got != c.want {
			t.Errorf("%s: added %v\n%s", name, added, got)
		}
		if again, added := withResolver(got, addr); !added || again != got {
			t.Errorf("%s: added a second time: %v\n%s", name, added, again)
		}
		if back := withoutResolver(got); back != c.conf {
			t.Errorf("%s: not as it was:\n%q\n%q", name, back, c.conf)
		}
		if other, _ := withResolver(strings.ReplaceAll(got, addr, "100.64.7.254"), addr); other != c.want {
			t.Errorf("%s: an entry with another address:\n%s", name, other)
		}
	}
	// With no other name server there is no entry, and one left alone goes.
	for _, conf := range []string{"", "\n", "search lan\n", "# nameserver 192.168.1.1\n", "nameserver\n"} {
		if got, added := withResolver(conf, addr); added || got != conf {
			t.Errorf("%q: %v %q", conf, added, got)
		}
		if got, added := withResolver(conf+ours, addr); added || got != conf {
			t.Errorf("%q with the entry: %v %q", conf, added, got)
		}
	}
	// What is not the add-on's stays: a comment like it, and the line after a mark that is no name server.
	for conf, want := range map[string]string{
		"nameserver 192.168.1.1\n":                         "nameserver 192.168.1.1\n",
		"# techo5-netbird\nnameserver 192.168.1.1\n":       "# techo5-netbird\nnameserver 192.168.1.1\n",
		dnsMark + "\nsearch lan\nnameserver 192.168.1.1\n": "search lan\nnameserver 192.168.1.1\n",
		"nameserver 192.168.1.1\n" + dnsMark:               "nameserver 192.168.1.1\n",
	} {
		if got := withoutResolver(conf); got != want {
			t.Errorf("%q: %q", conf, got)
		}
	}
}

// resolvSandbox is sandbox with a resolv.conf as TECHO5 has it: a link to a file in another folder,
// whose path it answers.
func resolvSandbox(t *testing.T, conf string) string {
	t.Helper()
	d := sandbox(t)
	target := filepath.Join(d, "etc-run", "resolv.conf")
	for _, p := range []string{filepath.Dir(resolvConf), filepath.Dir(target)} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(target, []byte(conf), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../etc-run/resolv.conf", resolvConf); err != nil {
		t.Fatal(err)
	}
	return target
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEditResolvConf(t *testing.T) {
	target := resolvSandbox(t, "nameserver 192.168.1.1\n")
	add := func(conf string) string { conf, _ = withResolver(conf, "100.64.3.254"); return conf }
	if err := editResolvConf(add); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, target); got != ours+"nameserver 192.168.1.1\n" {
		t.Errorf("%s", got)
	}
	if fi, err := os.Lstat(resolvConf); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link is gone: %v %v", fi, err)
	}
	fi, _ := os.Stat(target)
	if fi.Mode().Perm() != 0o644 {
		t.Errorf("mode %v", fi.Mode())
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(target), "*")); len(left) != 1 {
		t.Errorf("left behind: %v", left)
	}
	// Nothing to change writes nothing.
	if err := editResolvConf(add); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.Stat(target); !os.SameFile(fi, again) {
		t.Error("written again with no change")
	}
	// A new file from a new lease, between the read and the write: the edit is made on that one.
	edits := 0
	err := editResolvConf(func(conf string) string {
		if edits++; edits == 1 {
			if err := os.WriteFile(target, []byte("nameserver 10.1.1.1\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return withoutResolver(conf)
	})
	if got := readFile(t, target); err != nil || got != "nameserver 10.1.1.1\n" {
		t.Errorf("the new lease's servers are lost: %v %s", err, got)
	}
	// One that never rests is left alone.
	n := 0
	if err := editResolvConf(func(conf string) string {
		n++
		_ = os.WriteFile(target, []byte(strings.Repeat("#", n)+"\n"), 0o644)
		return "nameserver 192.0.2.1\n"
	}); err == nil || strings.Contains(readFile(t, target), "192.0.2.1") {
		t.Errorf("written over a file that changed: %v", err)
	}
	// No file (no network yet), and a link to none.
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := editResolvConf(add); err != nil {
		t.Errorf("a link to no file: %v", err)
	}
	if err := os.Remove(resolvConf); err != nil {
		t.Fatal(err)
	}
	if err := editResolvConf(add); err != nil {
		t.Errorf("no file: %v", err)
	}
	if _, err := os.Stat(target); err == nil {
		t.Error("made a resolv.conf of its own")
	}
}

// mesh makes the daemon's status and its resolver's answers the test's own, and the setting on.
type mesh struct {
	status daemonStatus
	err    error
	answer []netip.Addr
	dnsErr error
	asked  []string
}

func fakeMesh(t *testing.T) *mesh {
	t.Helper()
	st, err := parseStatus([]byte(`{"daemonStatus":"Connected","netbirdIp":"100.64.0.5/22","fqdn":"kitchen.netbird.cloud"}`))
	if err != nil {
		t.Fatal(err)
	}
	m := &mesh{status: st, answer: []netip.Addr{netip.MustParseAddr("100.64.0.5")}}
	wasStatus, wasLookup := status, lookup
	t.Cleanup(func() { status, lookup = wasStatus, wasLookup })
	status = func(context.Context) (daemonStatus, error) { return m.status, m.err }
	lookup = func(_ context.Context, addr netip.Addr, name string) ([]netip.Addr, error) {
		m.asked = append(m.asked, addr.String()+" "+name)
		return m.answer, m.dnsErr
	}
	if err := saveConfig(config{DNS: true}); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestPollDNS(t *testing.T) {
	const router = "search lan\nnameserver 192.168.1.1\n"
	const with = "search lan\n" + ours + "nameserver 192.168.1.1\n"
	target := resolvSandbox(t, router)
	log := logger.to.(*bytes.Buffer)
	m := fakeMesh(t)
	good := *m
	s := &supervisor{}
	poll := func(name, conf, problem string) {
		t.Helper()
		s.poll(context.Background())
		if got := readFile(t, target); got != conf {
			t.Errorf("%s: resolv.conf\n%s", name, got)
		}
		var st supervisorStatus
		if err := json.Unmarshal([]byte(readFile(t, statusPath())), &st); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(st.DNSProblem, problem) || (problem == "") != (st.DNSProblem == "") {
			t.Errorf("%s: reason %q, want %q", name, st.DNSProblem, problem)
		}
		if inUse := st.DNS == "100.64.3.254"; inUse != (conf == with) || (!inUse && st.DNS != "") {
			t.Errorf("%s: in use %q", name, st.DNS)
		}
		if !st.Running {
			t.Errorf("%s: NetBird not running", name)
		}
	}

	poll("answering", with, "")
	if !slices.Equal(m.asked, []string{"100.64.3.254 kitchen.netbird.cloud"}) {
		t.Errorf("asked %q", m.asked)
	}
	lines := strings.Count(log.String(), "\n")
	poll("still answering", with, "")
	if got := strings.Count(log.String(), "\n"); got != lines || lines == 0 {
		t.Errorf("%d log lines, then %d:\n%s", lines, got, log)
	}
	if err := os.WriteFile(target, []byte(router), 0o644); err != nil {
		t.Fatal(err)
	}
	poll("after a new lease", with, "")

	m.dnsErr = &net.DNSError{Err: "i/o timeout", IsTimeout: true}
	poll("not answering", router, "does not answer")
	m.dnsErr = &net.DNSError{Err: "no such host", IsNotFound: true}
	poll("name not known", router, "does not know")
	*m = good
	poll("answering again", with, "")
	m.answer = []netip.Addr{netip.MustParseAddr("100.64.0.6")}
	poll("another address", router, "another address")
	*m = good
	m.answer = []netip.Addr{netip.MustParseAddr("::ffff:100.64.0.5")}
	poll("its address in IPv6 form", with, "")
	*m = good
	m.status.DaemonStatus = "Connecting"
	poll("not connected", router, "not connected")
	*m = good
	poll("connected again", with, "")
	m.err = errors.New("no answer")
	m.status = daemonStatus{}
	poll("no status", router, "not connected")
	*m = good
	m.status.FQDN = ""
	poll("no name", router, "no name")
	*m = good
	m.status.Address = "100.64.0.5/32"
	poll("no room for a resolver", router, "too small")
	*m = good
	poll("on once more", with, "")

	if err := saveConfig(config{}); err != nil {
		t.Fatal(err)
	}
	asked := len(m.asked)
	poll("switched off", router, "")
	if len(m.asked) != asked {
		t.Error("asked the resolver with the setting off")
	}
	if err := saveConfig(config{DNS: true}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("search lan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	poll("no other name server", "search lan\n", "no other name server")

	// A write that fails is reported, and NetBird stays.
	if err := os.WriteFile(target, []byte(router), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(target+".part", 0o755); err != nil {
		t.Fatal(err)
	}
	poll("a write that fails", router, "changing ")
	if err := os.Remove(target + ".part"); err != nil {
		t.Fatal(err)
	}
	poll("a write that works again", with, "")
}

// fakeClient is a NetBird client that runs until it is told to stop, and then keeps what resolv.conf
// said at that moment in the file it answers.
func fakeClient(t *testing.T) (atStop string) {
	t.Helper()
	atStop = filepath.Join(t.TempDir(), "at-stop")
	script := "#!/bin/sh\ntrap 'cat \"" + resolvConf + "\" > \"" + atStop + "\"; exit 0' INT\nwhile :; do sleep 0.05; done\n"
	if err := os.MkdirAll(clientDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(clientBin(), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return atStop
}

// eventually waits for resolv.conf to read as it should.
func eventually(t *testing.T, name, target, conf string) {
	t.Helper()
	var got string
	for range 200 {
		if b, _ := os.ReadFile(target); string(b) == conf {
			return
		} else {
			got = string(b)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s: resolv.conf\n%s", name, got)
}

func TestRunOnceDNS(t *testing.T) {
	const router = "nameserver 192.168.1.1\n"
	target := resolvSandbox(t, router)
	fakeMesh(t)
	wasPoll := pollEvery
	pollEvery = 50 * time.Millisecond
	t.Cleanup(func() { pollEvery = wasPoll })
	atStop := fakeClient(t)
	run := func() (*supervisor, context.CancelFunc, chan error) {
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		s, done := &supervisor{reload: make(chan struct{}, 1)}, make(chan error, 1)
		go func() { done <- s.runOnce(ctx) }()
		return s, cancel, done
	}

	s, cancel, done := run()
	eventually(t, "connected", target, ours+router)
	// The setting is taken up by the running daemon.
	for _, c := range []struct {
		on   bool
		conf string
	}{{false, router}, {true, ours + router}} {
		if err := saveConfig(config{DNS: c.on}); err != nil {
			t.Fatal(err)
		}
		s.reload <- struct{}{}
		eventually(t, "the setting "+onOff(c.on), target, c.conf)
	}
	select {
	case err := <-done:
		t.Fatalf("the setting stopped NetBird: %v", err)
	default:
	}
	if _, err := os.Stat(atStop); err == nil {
		t.Error("the setting started NetBird again")
	}
	// A change that does start it again: the entry is out before the daemon is told to stop.
	if err := saveConfig(config{DNS: true, PQMLKEM: "permissive"}); err != nil {
		t.Fatal(err)
	}
	s.reload <- struct{}{}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, atStop); got != router {
		t.Errorf("resolv.conf when the daemon was stopped:\n%s", got)
	}
	eventually(t, "stopped", target, router)
	cancel()

	// The supervisor is stopped.
	_, cancel, done = run()
	eventually(t, "connected again", target, ours+router)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, target); got != router {
		t.Errorf("left behind by a supervisor that ended:\n%s", got)
	}

	// The daemon exits by itself.
	if err := os.WriteFile(clientBin(), []byte("#!/bin/sh\nsleep 1\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, _, done = run()
	eventually(t, "before the exit", target, ours+router)
	if err := <-done; err == nil {
		t.Error("the exit is not said")
	}
	if got := readFile(t, target); got != router {
		t.Errorf("left behind by a daemon that exited:\n%s", got)
	}
}

// TestLookup asks a name server of the test's own, over UDP as on the device.
func TestLookup(t *testing.T) {
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { pc.Close() })
	was := dnsPort
	t.Cleanup(func() { dnsPort = was })
	_, dnsPort, _ = net.SplitHostPort(pc.LocalAddr().String())
	asked := make(chan string, 10)
	go func() {
		b := make([]byte, 1500)
		for {
			n, from, err := pc.ReadFrom(b)
			if err != nil {
				return
			}
			// The question is the labels from byte 12 to an empty one, then type and class.
			end, name := 12, ""
			for end < n && b[end] != 0 {
				name += string(b[end+1:end+1+int(b[end])]) + "."
				end += 1 + int(b[end])
			}
			asked <- name
			q := b[12 : end+5]
			// An answer with one address: the question again, then the name by its place in the message,
			// type A, class IN, 60 seconds, 4 bytes.
			out := append([]byte{b[0], b[1], 0x81, 0x80, 0, 1, 0, 1, 0, 0, 0, 0}, q...)
			out = append(out, 0xc0, 12, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 100, 64, 0, 5)
			if strings.HasPrefix(name, "nobody.") {
				out = append([]byte{b[0], b[1], 0x81, 0x83, 0, 1, 0, 0, 0, 0, 0, 0}, q...)
			}
			if !strings.HasPrefix(name, "silent.") {
				_, _ = pc.WriteTo(out, from)
			}
		}
	}()
	local := netip.MustParseAddr("127.0.0.1")
	got, err := lookup(context.Background(), local, "kitchen.netbird.cloud")
	if err != nil || len(got) != 1 || got[0].Unmap().String() != "100.64.0.5" {
		t.Errorf("%v %v", got, err)
	}
	if name := <-asked; name != "kitchen.netbird.cloud." {
		t.Errorf("asked for %q", name)
	}
	st := daemonStatus{IP: "100.64.0.5"}
	for host, want := range map[string]string{"kitchen": "", "nobody": "does not know", "silent": "does not answer"} {
		st.FQDN = host + ".netbird.cloud"
		start := time.Now()
		err := checkResolver(context.Background(), local, st)
		if (want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v", host, err)
		}
		if took := time.Since(start); took > 3*time.Second {
			t.Errorf("%s: took %v", host, took)
		}
	}
}

// The add-on's DNS setting never reaches NetBird: its own handling of the system's DNS stays off.
func TestDNSNotNetBirds(t *testing.T) {
	sandbox(t)
	for _, on := range []bool{false, true} {
		if err := saveConfig(config{DNS: on}); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(upArgs("x", "y", false, pqOff), "--disable-dns") || profileSettings(false, pqOff)["DisableDNS"] != "true" {
			t.Errorf("setting %v: NetBird's DNS not off", on)
		}
	}
}

func TestDNSCmd(t *testing.T) {
	sandbox(t)
	if err := saveConfig(config{Joined: true, PQMLKEM: "strict", Routes: []string{"192.168.1.0/24"}}); err != nil {
		t.Fatal(err)
	}
	plain := readFile(t, configPath())
	for _, args := range [][]string{{"maybe"}, {"on", "off"}, {""}} {
		if err := dnsCmd(args); err == nil {
			t.Errorf("%q taken", args)
		}
	}
	if got := readFile(t, configPath()); got != plain {
		t.Errorf("changed by a wrong command: %s", got)
	}
	if err := dnsCmd([]string{"ON"}); err != nil {
		t.Fatal(err)
	}
	if c, err := loadConfig(); err != nil || !c.DNS || !c.Joined || c.PQMLKEM != "strict" || len(c.Routes) != 1 {
		t.Errorf("%+v %v", c, err)
	}
	if got := readFile(t, configPath()); !strings.Contains(got, `"dns": true`) {
		t.Errorf("config.json: %s", got)
	}
	if err := dnsCmd([]string{"off"}); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, configPath()); got != plain {
		t.Errorf("off is not as before: %s", got)
	}
}
