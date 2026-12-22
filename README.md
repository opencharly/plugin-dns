# plugin-dns

The `dns` check verb: whether a name resolves where the check runs, and to which addresses.

## What it provides

- `verb:dns` — a check writes:

  | Field | Meaning |
  |---|---|
  | `name` | the host name to look up |
  | `present` | whether the check expects that the name resolves; `true` unless it writes `false` |
  | `address` | one comparison, or a list of them. Each must hold for at least one address of the name; with `not`, no address may satisfy it. It cannot stand beside `present: false` |
  | `server` | the name server to ask, on port 53, in place of the resolver of that place |

Without `server`, the verb runs `getent` where the check runs. So it sees what the programs there see: the
hosts file, the name servers and whatever else is set up there. `getent` gives one answer both for a name that
does not exist and for a name server that is not reached; both count as "does not resolve".

With `server`, the verb asks that name server itself, over TCP. A server that cannot be reached, or that
answers with an error, ends the check with an error; it never counts as "does not resolve". Neither does a
place without `getent`.

## Use it

The verb is built into charly, so a check in a candy or a deployment names only the host:

```yaml
- check: the database is known by its name
  dns: {name: db.internal}

- check: the web server has its two addresses
  dns: {name: web.internal, address: [{equals: 192.0.2.7}, {matches: '^2001:db8:'}]}

- check: the name server has forgotten the old name
  dns: {name: old.internal, present: false, server: 192.0.2.53}
```

Full reference: https://opencharly.ai/reference/plugin/github-com-opencharly-plugin-dns/plugin-dns/

## OpenCharly

**The hive coding tool for you and your agents.**

- Documentation: https://opencharly.ai
- Development happens in the [opencharly/opencharly](https://github.com/opencharly/opencharly) umbrella: its README is the development setup, its `AGENTS.md` is the rulebook.
- Issues: file them in this repository, through the org issue form.
