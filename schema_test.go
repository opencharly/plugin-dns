package dns

import (
	"testing"

	"github.com/opencharly/sdk/plugintest"
)

func TestTheSchemaTakesANameAndItsAddresses(t *testing.T) {
	plugintest.Schema(t, map[string]map[string]bool{"#DnsCheck": {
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
	}})
}
