![AEM Compose Logo](https://github.com/wttech/aemc-ansible/raw/main/docs/logo-with-text.png)
<a href="https://enterprisesolutions.wpp.com/" target="_blank"><picture><source srcset="https://raw.githubusercontent.com/wttech/aemc/main/docs/wpp-es-primary-white.svg" media="(prefers-color-scheme: dark)"><img src="https://raw.githubusercontent.com/wttech/aemc/main/docs/wpp-es-primary-navy.svg" alt="WPP Enterprise Solutions" height="100"></picture></a>

[![Apache License, Version 2.0, January 2004](https://github.com/wttech/aemc-ansible/raw/main/docs/apache-license-badge.svg)](http://www.apache.org/licenses/)

**AEM Compose**

Universal tool to manage AEM instances everywhere!

# Developer setup

## Prerequisites

1. Install [mise](https://mise.jdx.dev/getting-started.html); it provides the pinned Go and tool versions from `mise.toml` and runs the project tasks (`mise tasks` lists them),
2. Set up shell, append lines *~/.zshrc* with content below then restart IDE/terminals,

    ```shell
    export GOPATH="$HOME/go"
    export PATH="$GOPATH/bin:$PATH"
    ```
   
3. Setup IDE:
   - IntelliJ IDEA
     - Install [Go Plugin](https://plugins.jetbrains.com/plugin/9568-go)
     - Remember to  "Enable Go Modules" in settings to fix syntax highlighting and autocompletion.

## Building & OS-wide installation

### Manual installation (recommended)

Use this method to develop comfortably the tool.

1. Clone repository: `git clone git@github.com:wttech/aemc.git`
2. Enter cloned directory and run command: `mise run all` (tidies dependencies, tests, vets, formats, lints, then installs the binary to `$GOPATH/bin`)

Before pushing, run `mise run check`: the gate CI runs for every pull request (tidy dependencies, tests, vet, formatting, lint, build), which only checks and never changes files (see [workflows](.github/workflows)).

### Go installation

Use this method to check particular commit/version of the tool.

- latest released version: `go install github.com/wttech/aemc/cmd/aem@latest`,
- specific released version: `go install github.com/wttech/aemc/cmd/aem@v1.1.9`,
- recently committed version: `go install github.com/wttech/aemc/cmd/aem@main`,

After installing AEM CLI by one of above methods, a project run by mise uses it with a personal, VCS-ignored `mise.local.toml` pointing to the directory whose `bin` holds `aem`:

```toml
[settings]
# a local path cannot be locked for other platforms
lockfile = false

[tools]
"github:wttech/aemc" = "path:/Users/me/go"
```

Delete the file to use again the version defined in `mise.toml`.

A project run by Task instructs its [wrapper script](pkg/project/runner/task/common/aemw) to use it by running the following command:

```shell
export AEM_CLI_VERSION=installed
```

To start using again version defined in wrapper file, simply unset the environment variable:

```shell
unset AEM_CLI_VERSION
```

## Releasing

Simply run task:

```shell
mise run release <major.minor.patch>
```

First give the version its section in [CHANGELOG.md](CHANGELOG.md), with the release date, through a pull request; the task refuses a version without one. It will:

* bump the version in source files,
* commit the changes, if any (a bump already merged through the pull request leaves none),
* push the release tag that starts the [release workflow](.github/workflows/release-perform.yml).

The release notes on GitHub are the version's section of the changelog, with links pinned to its tag (`mise run release-notes <version>` prints them).

The release workflow first runs the [end-to-end test](.github/workflows/test.yml) and publishes nothing if it fails. The test sets up real AEM instances with the binary built in the same run, in a project scaffolded for each task runner and AEM version (the latest AEM SDK and AEM 6.6), each on the newest Java it supports. It takes over 15 minutes, so it does not run for pull requests: run it on demand from any branch with the *Run workflow* button. AEM distributions and the license come from S3, read through a GitHub OIDC role named by the repository variables `AWS_ROLE_ARN`, `AWS_REGION` and `AWS_S3_BUCKET_NAME`; without them the test fails at its first step.

# Coding Conventions

## File Naming

| Pattern | Purpose | Example |
|---------|---------|--------|
| `local_*.go` | Local instance-specific functionality | `local_instance.go`, `local_instance_manager.go` |
| `*_manager.go` | Manager classes handling collections/operations | `package_manager.go`, `osgi_bundle_manager.go` |
| `*_test.go` | Unit tests | `instance_test.go` |
| `*_int_test.go` | Integration tests (require running AEM) | `osgi_int_test.go` |

## Architectural Patterns

### Manager Hierarchy

Three types of managers exist:

1. **AEM-level** - owned by `AEM` facade, operate globally (`VendorManager`, `ContentManager`)
2. **Instance-level** - owned by `Instance`, operate via HTTP (`PackageManager`, `OSGiBundleManager`)
3. **Sub-entity** - owned by facade types (`OSGi` owns `BundleManager`, `ConfigManager`, etc.)

### Entity + EntityState

Domain entities have paired `*State` structs for serialization:

```go
type OSGiBundle struct { manager *OSGiBundleManager; symbolicName string }
type OSGiBundleState struct { SymbolicName string `yaml:"symbolic_name"` }
```

### WithChanged Pattern

Methods returning `(bool, error)` indicate if change was made (for idempotent operations):

```go
func (b OSGiBundle) Start() error { ... }           // Always attempts
func (b OSGiBundle) StartWithChanged() (bool, error) // Returns false if already started
```

### Facade Pattern

`OSGi`, `Sling`, `Repo`, `Auth` group related managers:

```go
type OSGi struct {
    bundleManager    *OSGiBundleManager
    componentManager *OSGiComponentManager
    configManager    *OSGiConfigManager
}
```

## Utility Packages

Packages in `pkg/common/` use `*x` suffix for extended stdlib functionality:

`pathx`, `fmtx`, `httpx`, `stringsx`, `timex`, `osx`, `filex`, `cryptox`, `execx`, `tplx`, `netx`

## Sub-packages

`pkg/{domain}/` contains pure data types without AEM dependencies:

- `pkg/osgi/` - OSGi data structures
- `pkg/instance/` - Instance constants and utilities  
- `pkg/content/` - Content manipulation
- `pkg/keystore/` - Keystore types
