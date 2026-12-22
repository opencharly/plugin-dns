package dns

import (
	"os"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/opencharly/spec/schemacompose"
)

func TestTheSchemaTakesANameAndItsAddresses(t *testing.T) {
	ctx := cuecontext.New()
	module, err := schemacompose.ServedSchema(ctx, os.DirFS("."), "schema")
	if err != nil {
		t.Fatal(err)
	}
	def := module.LookupPath(cue.ParsePath("#DnsCheck"))
	if err := def.Err(); err != nil {
		t.Fatal(err)
	}
	for input, valid := range map[string]bool{
		`{"name":"db.internal"}`:                                                         true,
		`{"name":"db.internal","present":false}`:                                         true,
		`{"name":"db.internal","address":{"equals":"192.0.2.7"}}`:                        true,
		`{"name":"db.internal","address":[{"equals":"192.0.2.7"},{"matches":"^2001:"}]}`: true,
		`{"name":"db.internal","server":"127.0.0.53"}`:                                   true,
		`{"name":"db.internal","address":"192.0.2.7"}`:                                   false,
		`{"name":"db.internal","address":["192.0.2.7"]}`:                                 false,
		`{"name":"db.internal","server":""}`:                                             false,
		`{"name":"no host"}`:                                                             false,
		`{"name":""}`:                                                                    false,
		`{"present":true}`:                                                               false,
		`"localhost"`:                                                                    false,
		`{"name":"db.internal","resolvable":true}`:                                       false,
		`{"name":"db.internal","phase":"ready"}`:                                         false,
		`{"dns":{"name":"db.internal"}}`:                                                 false,
	} {
		err := def.Unify(ctx.CompileString(input)).Validate(cue.Concrete(true))
		if (err == nil) != valid {
			t.Errorf("%s: %v, want valid=%v", input, err, valid)
		}
	}
}
