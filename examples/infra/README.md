# infra

Hosts of [modules/infra](../../modules/infra/README.md)'s Api over one small stack: a site's directory and its page, on this machine under `./.infra` (module [infra-local](../../modules/infra-local/README.md)'s drivers).

| Package | What |
| --- | --- |
| `site` | the stack, as an `infra.Deployment` over a file system |
| `cmd/infra` | the command line (`apicli`): `plan`, `refresh`, `apply`, `destroy`, `state`, `unlock`; `apply` and `destroy` need `--yes`; exit status 3 when another holds the lock |
| `cmd/infra-mcp` | the same operations as MCP tools (`apimcp`) on standard input and output |

```sh
infra plan dev
infra --yes apply dev me
infra state dev
infra --yes destroy dev me
```

The case `plan` plans a new stage, which writes nothing. The law `ToolsAnswerAsTheApi`, in `cmd/infra-mcp`, holds that a tool answers any call as the Api does.
