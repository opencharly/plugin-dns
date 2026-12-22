package dns

import (
	"encoding/binary"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/net/dns/dnsmessage"

	"github.com/opencharly/sdk/plugintest"
	pb "github.com/opencharly/spec/proto"
)

// nameServer answers over TCP for a few names, each for a case, and returns its address.
func nameServer(t *testing.T) string {
	t.Helper()
	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = conn.Close() }()
				answer(t, conn)
			}()
		}
	}()
	return ln.Addr().String()
}

func answer(t *testing.T, conn net.Conn) {
	var size [2]byte
	if _, err := io.ReadFull(conn, size[:]); err != nil {
		t.Errorf("the length of the question: %v", err)
		return
	}
	raw := make([]byte, binary.BigEndian.Uint16(size[:]))
	if _, err := io.ReadFull(conn, raw); err != nil {
		t.Errorf("the question: %v", err)
		return
	}
	var m dnsmessage.Message
	if err := m.Unpack(raw); err != nil || len(m.Questions) != 1 || !m.RecursionDesired {
		t.Errorf("the question is %+v, %v", m, err)
		return
	}
	q := m.Questions[0]
	m.Response = true
	add := func(name dnsmessage.Name, body dnsmessage.ResourceBody) {
		m.Answers = append(m.Answers, dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: name, Class: q.Class, TTL: 1}, Body: body})
	}
	v4, v6 := &dnsmessage.AResource{A: [4]byte{192, 0, 2, 7}}, &dnsmessage.AAAAResource{AAAA: [16]byte{0x20, 1, 0xd, 0xb8, 15: 7}}
	switch name := q.Name.String(); name {
	case "both.test.":
		if q.Type == dnsmessage.TypeA {
			add(q.Name, v4)
		} else {
			add(q.Name, v6)
		}
	case "six.test.":
		if q.Type == dnsmessage.TypeAAAA {
			add(q.Name, v6)
		}
	case "alias.test.":
		target := dnsmessage.MustNewName("both.test.")
		add(q.Name, &dnsmessage.CNAMEResource{CNAME: target})
		if q.Type == dnsmessage.TypeA {
			add(target, v4)
		}
	case "mail.test.": // it exists and has no address
	case "refused.test.":
		m.RCode = dnsmessage.RCodeRefused
	case "broken.test.":
		if q.Type == dnsmessage.TypeAAAA {
			m.RCode = dnsmessage.RCodeServerFailure
		} else {
			add(q.Name, v4)
		}
	case "other.test.":
		m.ID++
	case "echo.test.":
		m.Response = false
	case "silent.test.":
		return
	default:
		m.RCode = dnsmessage.RCodeNameError
	}
	packed, err := m.AppendPack(make([]byte, 2))
	if err != nil {
		t.Errorf("the answer: %v", err)
		return
	}
	binary.BigEndian.PutUint16(packed, uint16(len(packed)-2))
	if strings.HasPrefix(q.Name.String(), "half.") {
		packed = packed[:len(packed)-1]
	}
	if _, err := conn.Write(packed); err != nil {
		t.Errorf("the answer: %v", err)
	}
}

const (
	met     = "met"
	unmet   = "unmet"
	invalid = "invalid"
	unknown = "unavailable"
	denied  = "denied"
)

// result is what became of a check: met, unmet or the code of its error.
func result(t *testing.T, plugin pb.CharlyClient, input map[string]any) (result, text string) {
	t.Helper()
	seen, failed := plugintest.Check(t.Context(), t, plugin, "dns", input, map[string]any{"run_as": "daemon"})
	switch {
	case failed != "":
		code, _, _ := strings.Cut(failed, ":")
		return code, failed
	case seen.ExitStatus == 0:
		return met, seen.Stdout
	}
	return unmet, seen.Stderr
}

func TestThePluginAsksTheNameServerOfTheCheck(t *testing.T) {
	venue := plugintest.NewVenue("")
	venue.Listen("ns.internal:53", nameServer(t))
	closed, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	venue.Listen("dead.internal:53", closed.Addr().String())
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	plugin := plugintest.Start(t, "./cmd/serve", venue)

	for _, c := range []struct {
		name          string
		present       bool
		address       any
		want, mention string
	}{
		{"both.test", true, nil, met, "192.0.2.7 2001:db8::7"},
		{"both.test", false, nil, unmet, "192.0.2.7 2001:db8::7"},
		{"both.test", true, map[string]any{"equals": "2001:db8::7"}, met, ""},
		{"both.test", true, []any{map[string]any{"equals": "192.0.2.7"}, map[string]any{"matches": "^2001:"}}, met, ""},
		{"both.test", true, []any{map[string]any{"equals": "192.0.2.7"}, map[string]any{"equals": "192.0.2.8"}}, unmet, "192.0.2.8"},
		{"both.test", true, map[string]any{"not": map[string]any{"equals": "192.0.2.7"}}, unmet, "192.0.2.7"},
		{"both.test", false, map[string]any{"equals": "192.0.2.7"}, invalid, "present"},
		{"six.test", true, map[string]any{"equals": "2001:db8::7"}, met, ""},
		{"alias.test", true, map[string]any{"equals": "192.0.2.7"}, met, ""},
		{"mail.test", true, nil, unmet, "does not resolve"},
		{"nobody.test", false, nil, met, "does not resolve"},
		{"nobody.test", true, nil, unmet, "does not resolve"},
		// An answer that says nothing about the name is no result, also when the check expects none.
		{"refused.test", false, nil, unknown, "ns.internal"},
		{"broken.test", true, nil, unknown, "ns.internal"},
		{"other.test", false, nil, unknown, "no question"},
		{"echo.test", false, nil, unknown, "no question"},
		{"silent.test", false, nil, unknown, "no answer"},
		{"half.test", false, nil, unknown, "half an answer"},
	} {
		input := map[string]any{"name": c.name, "present": c.present, "server": "ns.internal"}
		if c.address != nil {
			input["address"] = c.address
		}
		if got, text := result(t, plugin, input); got != c.want || !strings.Contains(text, c.mention) {
			t.Errorf("%v: %s %q, want %s with %q", input, got, text, c.want, c.mention)
		}
	}
	if got, text := result(t, plugin, map[string]any{"name": "both.test", "present": false, "server": "dead.internal"}); got != unknown {
		t.Errorf("a server that does not listen: %s %q", got, text)
	}
	if asked := venue.Asked(); asked != nil {
		t.Errorf("the resolver of the venue was asked too: %+v", asked)
	}
}

func TestThePluginAsksTheResolverOfTheVenue(t *testing.T) {
	venue := plugintest.NewVenue("")
	plugin := plugintest.Start(t, "./cmd/serve", venue)

	d, err := plugin.Describe(t.Context(), &pb.Empty{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(d.GetDescribe()), `{"module":"`+module+`","method":{"verb":{"dns":["check"]}}}`; got != want {
		t.Errorf("describe answered %s, want %s", got, want)
	}
	for name, resolves := range map[string]bool{"localhost": true, "nobody.invalid": false} {
		for _, present := range []bool{true, false} {
			want := unmet
			if present == resolves {
				want = met
			}
			if got, text := result(t, plugin, map[string]any{"name": name, "present": present}); got != want || !strings.Contains(text, name) {
				t.Errorf("%s, present %v: %s %q, want %s", name, present, got, text, want)
			}
			if asked := venue.Asked(); len(asked) != 1 || asked[0].Run_as != "daemon" {
				t.Errorf("the venue was asked for %+v, want one command as daemon", asked)
			}
		}
	}
	if got, text := result(t, plugin, map[string]any{"name": "localhost", "present": true, "address": map[string]any{"equals": "127.0.0.1"}}); got != met || strings.Count(text, "127.0.0.1") != 1 {
		t.Errorf("localhost: %s %q, want 127.0.0.1 once", got, text)
	}
}

// A place without getent cannot say whether a name resolves.
func TestAPlaceWithoutAResolverIsNoResult(t *testing.T) {
	bin := t.TempDir()
	for _, shell := range []string{"sh", "bash"} {
		if err := os.Symlink("/bin/"+shell, filepath.Join(bin, shell)); err != nil {
			t.Fatal(err)
		}
	}
	plugin := plugintest.Start(t, "./cmd/serve", plugintest.NewVenue(""))
	t.Setenv("PATH", bin)
	if got, text := result(t, plugin, map[string]any{"name": "nobody.invalid", "present": false}); got != unknown || !strings.Contains(text, "127") {
		t.Errorf("without getent: %s %q", got, text)
	}
}

func TestThePluginAnswersAnErrorWhenItMayNotLook(t *testing.T) {
	plugin := plugintest.Start(t, "./cmd/serve", plugintest.NewVenue("venue shell does not serve it"))
	for _, input := range []map[string]any{{"name": "nobody.invalid", "present": false}, {"name": "nobody.invalid", "present": false, "server": "ns.internal"}} {
		if got, text := result(t, plugin, input); got != denied {
			t.Errorf("%v: %s %q, want denied", input, got, text)
		}
	}
	if seen, failed := plugintest.Check(t.Context(), t, plugin, "port", map[string]any{"name": "localhost"}, nil); !strings.HasPrefix(failed, "invalid: ") {
		t.Errorf("a call for another verb was served: %+v, error %q", seen, failed)
	}
}
