package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Names from the mesh, where the owner turned them on (config.DNS): the add-on puts NetBird's resolver
// first in resolv.conf, ahead of the name servers the device's own network gave it.
//
// NetBird's own handling of the system's DNS stays off either way (upArgs, profileSettings): it would
// make its resolver the only name server, and the device would have no names at all while NetBird is
// down. The resolver runs regardless. With WireGuard in the client (env) it opens no port: it answers
// inside the tunnel, on the second last address of the NetBird network. It refuses a name that is not
// NetBird's to answer, and the device then asks the next name server.
//
// The entry is there only while the resolver answers. TECHO5 writes resolv.conf anew with each DHCP
// lease, which takes the entry out: the next poll puts it back.

// resolvConf is where the device's programs find their name servers: on TECHO5 a link into /run, as the
// root filesystem is read-only. A variable, for tests.
var resolvConf = "/etc/resolv.conf"

// dnsPort is a variable, for tests.
var dnsPort = "53"

// dnsMark is the line over the add-on's name server in resolv.conf.
const dnsMark = "# techo5-netbird: NetBird's resolver"

// resolverAddress is where NetBird's resolver answers, from the device's own address with its network's
// prefix length, as the status gives it: the second last address of that network.
func resolverAddress(own string) (netip.Addr, error) {
	p, err := netip.ParsePrefix(own)
	if err != nil || !p.Addr().Is4() {
		return netip.Addr{}, fmt.Errorf("NetBird's address is no IPv4 address with a prefix length (%q)", own)
	}
	if p.Bits() > 30 {
		return netip.Addr{}, fmt.Errorf("NetBird's network is too small for a resolver (%s)", p.Masked())
	}
	a := p.Addr().As4()
	last := binary.BigEndian.Uint32(a[:]) | (uint32(1)<<(32-p.Bits()) - 1)
	binary.BigEndian.PutUint32(a[:], last-1)
	addr := netip.AddrFrom4(a)
	if addr == p.Addr() {
		return netip.Addr{}, fmt.Errorf("the device has the address of NetBird's resolver itself (%s)", addr)
	}
	return addr, nil
}

func isNameServer(line string) bool {
	f := strings.Fields(line)
	return len(f) > 1 && f[0] == "nameserver"
}

// withoutResolver is a resolv.conf without the add-on's entry, and otherwise byte for byte as it was.
func withoutResolver(conf string) string {
	var out strings.Builder
	lines := strings.SplitAfter(conf, "\n")
	for i := 0; i < len(lines); i++ {
		if strings.TrimRight(lines[i], "\r\n") != dnsMark {
			out.WriteString(lines[i])
			continue
		}
		if i+1 < len(lines) && isNameServer(lines[i+1]) {
			i++
		}
	}
	return out.String()
}

// withResolver is a resolv.conf with the add-on's entry for addr before the first name server. Without
// a name server of the network's own in it there is nothing to go ahead of, and no entry (false): the
// resolver alone would leave the device with the mesh's names and no others.
func withResolver(conf, addr string) (string, bool) {
	conf = withoutResolver(conf)
	var out strings.Builder
	added := false
	for _, line := range strings.SplitAfter(conf, "\n") {
		if !added && isNameServer(line) {
			out.WriteString(dnsMark + "\nnameserver " + addr + "\n")
			added = true
		}
		out.WriteString(line)
	}
	return out.String(), added
}

// editResolvConf changes the file resolvConf leads to, whole and only if edit changes anything. TECHO5
// may write a new one at any moment: an edit of a file that is no longer there is made again on the new
// one, so the name servers of a network the device has left are not brought back. No file is nothing to
// edit.
func editResolvConf(edit func(string) string) error {
	for range 5 {
		path, err := filepath.EvalSymlinks(resolvConf)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		before, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		after := edit(string(before))
		if after == string(before) {
			return nil
		}
		if now, err := os.ReadFile(path); err != nil || string(now) != string(before) {
			continue
		}
		return writeWhole(path, 0o644, strings.NewReader(after))
	}
	return errors.New("it keeps changing")
}

// lookup asks the name server at addr for a full name's IPv4 addresses. A variable, for tests.
var lookup = func(ctx context.Context, addr netip.Addr, name string) ([]netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	to := net.JoinHostPort(addr.String(), dnsPort)
	r := net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, to)
	}}
	// The dot at the end keeps resolv.conf's search domains out of it.
	return r.LookupNetIP(ctx, "ip4", strings.TrimSuffix(name, ".")+".")
}

// checkResolver is whether NetBird's resolver does its work: it knows the device's own name. What it
// answers is fixed for each kind of failure, since the caller logs it when it changes.
func checkResolver(ctx context.Context, addr netip.Addr, st daemonStatus) error {
	if st.FQDN == "" {
		return errors.New("NetBird gave the device no name")
	}
	got, err := lookup(ctx, addr, st.FQDN)
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
		return fmt.Errorf("NetBird's resolver (%s) does not know the device's own name", addr)
	}
	if err != nil {
		return fmt.Errorf("NetBird's resolver (%s) does not answer", addr)
	}
	if !slices.ContainsFunc(got, func(a netip.Addr) bool { return a.Unmap().String() == st.IP }) {
		return fmt.Errorf("NetBird's resolver (%s) has another address for the device's own name", addr)
	}
	return nil
}

// wantResolver is the address of NetBird's resolver if resolv.conf is to have it, or else why not:
// nothing to say with the setting off.
func wantResolver(ctx context.Context, st daemonStatus) (addr, why string) {
	cfg, err := loadConfig()
	if err != nil {
		return "", "reading the settings: " + err.Error()
	}
	if !cfg.DNS {
		return "", ""
	}
	if st.DaemonStatus != connected {
		return "", "NetBird is not connected"
	}
	a, err := resolverAddress(st.Address)
	if err == nil {
		err = checkResolver(ctx, a, st)
	}
	if err != nil {
		return "", err.Error()
	}
	return a.String(), ""
}

// useResolver puts NetBird's resolver first in resolv.conf, or with no address takes it out, for the
// reason given. It looks at the file each time, and logs only what is new.
func (s *supervisor) useResolver(addr, why string) {
	alone := false
	err := editResolvConf(func(conf string) string {
		if addr == "" {
			return withoutResolver(conf)
		}
		conf, added := withResolver(conf, addr)
		alone = !added
		return conf
	})
	switch {
	case err != nil:
		addr, why = "", fmt.Sprintf("changing %s: %v", resolvConf, err)
	case alone:
		addr, why = "", resolvConf+" has no other name server"
	}
	if addr == s.dns && why == s.dnsProblem {
		return
	}
	switch {
	case addr != "":
		logf("DNS: NetBird's resolver (%s) is asked first", addr)
	case why != "":
		logf("DNS: NetBird's resolver is not in use: %s", why)
	default:
		logf("DNS: NetBird's resolver is no longer in use")
	}
	s.dns, s.dnsProblem = addr, why
}
