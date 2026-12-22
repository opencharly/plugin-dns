# plugin-dns — agent rules

> The org rulebook is the umbrella [`AGENTS.md`](https://github.com/opencharly/opencharly/blob/main/AGENTS.md)
> (opencharly/opencharly). It governs this repo. This file adds the rules only this repo has; read
> the org rulebook first. The D-numbers are rows of the umbrella's
> [`DESIGN.md`](https://github.com/opencharly/opencharly/blob/main/DESIGN.md).

## C0 for this repo

- `/charly-internals:plugin` — before any change to the verb or its manifest.
- `/charly-internals:go` — before any change to Go code or to `schema/dns.cue`.
- `/charly-check:check` — before a check is written or run.

## No answer is an error

*Enforces: C3 (D-ROLE-5, D-VENUE-5).* **When:** you change how the verb looks a name up. **Do:** ask core for `exec`
or `forward`, because core knows the place the check runs in, and never use the resolver of the process the
plugin runs in. Answer an error when nothing was learned about the name, because a check with `present: false`
would pass without an answer. **Done when:** `TestThePluginAsksTheNameServerOfTheCheck`,
`TestThePluginAsksTheResolverOfTheVenue` and `TestAPlaceWithoutAResolverIsNoResult` pass. *Detail:*
`/charly-internals:plugin`.

## The schema is the one source of the input

*Enforces: C4 (D-SCH-3, D-VERB-3, D-VERB-9).* **When:** you change what a check may write under `dns`.
**Do:** edit `#DnsCheck` in `schema/dns.cue` and run `go test ./params -update`, which writes
`params/cue_types_gen.go`. `#DnsCheck` describes the value under the word, never the word as a key, and
none of the check's own fields, such as `run_as`, `timeout` and `retry`: they are `spec`'s, the same for
every verb. **Done when:** `TestTheSchemaTakesANameAndItsAddresses` has a case for the change, and
`go test ./...` passes without `-update`. *Detail:* `/charly-internals:go`, `/charly-check:check`.

## The gate

Before a push, run the commands of every class the change has, in this repository's root.

| Change class | Command |
|---|---|
| Go code or the schema | `go vet ./...`, `golangci-lint run ./...`, `go test -race ./...` |
| A `charly.yml` | `charly box validate` |

## Where things are documented

- `README.md` — what the verb does and how a check uses it.
- `schema/dns.cue` — the input the verb takes.
