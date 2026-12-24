// Package dns is the `dns` check verb: it observes whether a name resolves where the check runs, and to
// which addresses (D-VERB-6).
//
// One server serves it in both places a plugin runs: core calls NewServer in its own process for
// the copy its binary carries, and cmd/serve starts the same server as a process of its own
// (D-CORE-4, D-PROTO-3).
package dns

import (
	"context"
	"embed"
	"fmt"
	"slices"
	"strings"

	"github.com/opencharly/plugin-dns/params"
	"github.com/opencharly/sdk"
	"github.com/opencharly/sdk/kit"
	"github.com/opencharly/spec/callerror"
	"github.com/opencharly/spec/matchers"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/shellquote"
	"github.com/opencharly/spec/spec"
)

//go:embed cue.mod schema
var module embed.FS

// NewServer is the plugin's method-table server.
func NewServer() pb.CharlyServer {
	return sdk.NewVerbServer("github.com/opencharly/plugin-dns", module, "schema", "dns", observe)
}

func observe(ctx context.Context, check *sdk.VerbCheck, in params.DnsCheck) (spec.CheckOutput, error) {
	if !in.Present && len(in.Address) > 0 {
		return spec.CheckOutput{}, callerror.Errorf("invalid", "a name that must not resolve has no address to compare: write present or address")
	}
	find := resolve
	if in.Server != "" {
		find = ask
	}
	addresses, err := find(ctx, check, in)
	if err != nil {
		return spec.CheckOutput{}, err
	}
	seen := fmt.Sprintf("%s does not resolve", in.Name)
	if len(addresses) > 0 {
		seen = fmt.Sprintf("%s resolves to %s", in.Name, strings.Join(addresses, " "))
	}
	if len(addresses) > 0 != in.Present {
		return kit.Failf("%s", seen), nil
	}
	if err := matchers.MatchEach(addresses, in.Address); err != nil {
		return kit.Failf("%s: %s", seen, err), nil
	}
	return kit.Observe(seen), nil
}

// resolve asks the resolver of the place the check runs in, as its programs do: getent reads its hosts
// file, its name servers and what else its /etc/nsswitch.conf names.
func resolve(ctx context.Context, check *sdk.VerbCheck, in params.DnsCheck) ([]string, error) {
	stdout, stderr, exit, err := check.Run(ctx, "getent ahosts -- "+shellquote.ShellQuote(string(in.Name)))
	if err != nil {
		return nil, err
	}
	switch exit { // getent(1): 2 is that the name was not found
	case 0:
		return firstWords(stdout), nil
	case 2:
		return nil, nil
	}
	return nil, callerror.Errorf("unavailable", "getent ended with exit status %d: %s", exit, strings.TrimSpace(stderr))
}

// firstWords is the first word of each line, each once.
func firstWords(lines string) []string {
	var words []string
	for line := range strings.Lines(lines) {
		if f := strings.Fields(line); len(f) > 0 && !slices.Contains(words, f[0]) {
			words = append(words, f[0])
		}
	}
	return words
}
