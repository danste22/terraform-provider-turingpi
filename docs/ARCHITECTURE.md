# How the provider is built

```mermaid
graph TD
    main[main.go] --> provider
    provider[provider/<br/>resources and data sources] --> bmcapi[internal/bmcapi/<br/>client of the board]
    provider --> answers[internal/answers/<br/>shape of each answer]
    bmcapi --> board[(BMC, /api/bmc)]
    tests[tests] --> provider
    tests --> bmctest[internal/bmctest/<br/>a board to test against]
```

## What is generated

bmcd describes its API in `openapi.json`. A copy of the file from the bmcd release is in `internal/bmcapi`, with
`overlay.yaml` for what that description leaves out or gets wrong. `make generate` makes from them:

| File | What it is |
|------|------------|
| `internal/bmcapi/client.gen.go` | Types and calls ([oapi-codegen](https://github.com/oapi-codegen/oapi-codegen)) |
| `internal/bmctest/spec.gen.go` | The description itself, for the test board |
| `internal/answers/answers.gen.json` | Names, types and descriptions of the data source attributes |
| `docs/` | The documentation ([tfplugindocs](https://github.com/hashicorp/terraform-plugin-docs)), from the schemas, `templates/` and `examples/`. Only this file, `MIGRATION.md` and `assets/` are written by hand. |

The generators are pinned in `tools/go.mod`, so they are not among the modules of the provider. CI fails if a generated
file is not current.

**To move to a new bmcd release**, replace `openapi.json`, drop from `overlay.yaml` what the release fixed, and run
`make generate`.

## The client, `internal/bmcapi`

Written by hand is only what a description cannot say:

- `client.go`: login. If the board answers 401 because a restart ended the session, it logs in again once and repeats the
  request. A refused password is not tried again, because the board bans whoever repeats it. A refusal of the board
  becomes a readable error.
- `retry.go`: repeats reads, and the few writes that are safe to repeat, on connection errors and on 502, 503 and 504.
- `away.go`: waiting for a restart, and a change of the board's address. A restart is over when the old session is refused
  and a new login works.
- `transfer.go`: images for nodes and firmware, as a stream, and their progress.

## Resources, `provider/`

- `resource.go`: **one** generic resource type. A resource is a `definition` with a model struct, a schema and the
  functions `write`, `read` and `remove`. Create, update, refresh, import and destroy come from there.
- `action.go`: a definition for things that happen, such as a reboot, with `run` instead of `write`. It runs on create and
  when a trigger changes.
- `data_answer.go`: **one** generic data source. Its attributes come from `internal/answers`.
- `resources_*.go`, `data_sources.go`: the definitions.

An import marks the resource. The first apply after it records the configuration, and actions do not run.

### Changes that the board takes back

The board tries a new address, switch configuration or QoS policy, and goes back unless it is confirmed in time.

```mermaid
sequenceDiagram
    participant T as Provider
    participant B as Board
    T->>B: apply the address (old address)
    B-->>B: moves to the new address, starts the clock
    T->>B: read the pending change (new address, same host name for TLS)
    T->>B: confirm (new address)
    Note over B: without this, back to the old address
```

## Tests

`internal/bmctest` is a board in memory. It checks **every request and every answer against the API description**, so a
test cannot pass with a field that bmcd does not have. The provider tests run the real Terraform against it: create, empty
second plan, drift, update, import and destroy for each resource.
