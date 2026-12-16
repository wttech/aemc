# AGENTS.md

Guide for coding agents. Usage is in [README.md](README.md) and the guides in [docs](docs) it lists, setup and releasing in [DEVELOPMENT.md](DEVELOPMENT.md).

## Commands

- `mise run check` is the gate CI runs for every pull request; it must pass before a push.
- `mise run test` runs unit and replay tests. `test:int`, `test:cloud` and `test:cm` need real instances or credentials from `.env` (see `mise tasks`) and run only locally.

## Code layout

- `cmd/aem`: commands, flags, output and exit codes; no domain logic.
- `pkg/<area>` (e.g. `pkg/cm`, `pkg/ims`, `pkg/devconsole`): domain logic, taking plain settings instead of reading the config.
- `pkg/<area>_manager.go`: wires the config (`pkg/cfg`) into a domain package.

## Configuration

- Every option has a default in `pkg/cfg/defaults.go` and is listed, with a comment, in the project templates `pkg/project/*/aem/default/etc/aem.yml`, commented out as `#key: value` unless the template sets another value, so a changed default reaches existing projects. `aem/default/etc/aem.yml` copies the instance template, and the docs link it as the reference of all options. Tests in `pkg/cfg` enforce all of it.
- Adobe's contract (statuses, states, paths, reasons of refusals) is configuration, not code: a value Adobe adds is handled by a config change, and a value no set names is never taken as success.
- An environment variable sets one option: `AEM_` plus the key with `.` replaced by `_`. A variable named after a section (`AEM_CM_PIPELINE` for `cm.pipeline`) makes viper ignore every option under it, so values silently go missing. Templates and docs therefore name only option variables (`AEM_CM_PIPELINE_DEFAULT`), a test fails otherwise, and aemc warns when such a variable is set. Turning an existing option into a section breaks every user who sets its variable.

## Tests

- Replay fixtures (e.g. `pkg/cm/testdata`) are synthetic: no real program, environment or organization IDs, no tokens.
- Live tests run against shared environments: read-only, unless the owner says otherwise.
- Adobe services behave in undocumented ways. Before changing code that talks to them, read [docs/adobe-behavior.md](docs/adobe-behavior.md); a newly observed behavior gets an entry there, an `Adobe behavior <id>` marker at its handling and a replay test, which `TestAdobeBehaviorRegister` enforces.
