# Configuration

How AEM Compose is configured: the config file, variables, overrides and settings for common needs.

## Defaults

Every option has a default built into AEM Compose. A project's config file lists them all, with the defaults commented out (`#timeout: 10m`): a default improved in a new release, such as a status Adobe adds, reaches the project by itself. Uncomment an option to set it; a project sets only what differs, such as its instances.

The [config file a project starts from](../pkg/project/instance/aem/default/etc/aem.yml) is the reference of all options, each with a comment.

## Variables in config file

Values in the config file may reference environment variables, using the [Compose Specification interpolation](https://github.com/compose-spec/compose-spec/blob/main/12-interpolation.md) syntax known from Docker Compose and shells:

| Syntax                | Result                                                    |
|-----------------------|-----------------------------------------------------------|
| `${VAR}`              | value of `VAR`, empty when not set                        |
| `${VAR:-default}`     | `default` when `VAR` is not set or empty                  |
| `${VAR-default}`      | `default` when `VAR` is not set                           |
| `${VAR:?message}`     | error with `message` when `VAR` is not set or empty       |
| `${VAR:+replacement}` | `replacement` when `VAR` is set and not empty, else empty |
| `$$`                  | a literal `$`                                             |

Variables are replaced in values only, after the file is parsed, so the file stays valid YAML for IDEs and a variable value cannot break its structure. 
An unquoted value is typed after the replacement (`active: ${AEM_AUTHOR_ACTIVE:-true}` is a boolean), a quoted one stays a string. 
A literal `$` in a value must be written as `$$`.

Environment variables could be defined in one or many [dotenv files](https://github.com/wttech/aemc/blob/main/pkg/common/osx/osx.go#L32): `.env` (personal, VCS-ignored), `.env.local` (VCS-ignored) and `local.env` (VCS-tracked), where `local` is the default value of `AEM_ENV`; the first file defining a variable wins. A variable already set in the environment is never overridden by a file.
These built-in variables are also available (reserved, not overridable):

| Variable           | Value                                               |
|--------------------|-----------------------------------------------------|
| `AEM_PROJECT_DIR` | absolute path of the project (working directory)    |
| `AEM_OS`          | operating system, e.g. `linux`, `darwin`, `windows` |
| `AEM_ARCH`        | CPU architecture, e.g. `amd64`, `arm64`             |
| `AEM_ARCHIVE_EXT` | `zip` on Windows, `tar.gz` elsewhere                |

## Overriding default configuration

By default, the VCS-tracked file is loaded: *aem.yml* in the project root or, when there is none, *aem/default/etc/aem.yml*.
However, occasionally developers might want to override the default config file and load a VCS-ignored file instead (*aem/home/etc/aem.yml*).

To do so, run the command:

```shell
aem config init
```

To run AEM Compose for a project in another directory, or with another config file, use the global flags:

```shell
aem --cd /opt/aem instance status       # like 'git -C' or 'mise -C': env files, config and relative paths are resolved there
aem --config ci/aem.yml instance status # takes precedence over env var 'AEM_CONFIG_FILE'
```

## Configuration precedence

All configuration options specified in file *aem.yml* could be overridden by environment variables.
Simply add prefix `AEM_` then each level of nested YAML object join with `_` and lowercase the name of each object.

For example: `instance.local.quickstart.dist_file` could be overridden by environment variable `AEM_INSTANCE_LOCAL_QUICKSTART_DIST_FILE`

A variable is named after a single option, never after a section: `AEM_CM_PIPELINE` would hide every option under `cm.pipeline` (e.g. `cm.pipeline.default`), so AEM Compose warns when such a variable is set.

Also note that some configuration options may be ultimately overridden by CLI flags, like `--output-format`.

## Context-specific customization

By default, fail-safe options are in use. However, consider using the configuration options listed below to achieve a more desired tool experience. 

### Improving performance

  ```shell
  export AEM_INSTANCE_PROCESSING_MODE=parallel
  ```

  This setting will significantly reduce command execution time. Although be aware that when deploying heavy AEM packages like Service Packs on the same machine in parallel, a heavy load could be observed, which could lead to unpredicted AEM CMS and AEM Compose tool behavior.

### Increasing verbosity

  ```shell
  export AEM_OUTPUT_VALUE=ALL
  ```

  Setting this environment variable will instruct the tool to request from the AEM instance descriptive information about the recently executed command subject.
  For example, if a recently executed command was `aem package deploy my-package.zip -A` the AEM Compose tool after doing the actual package deployment will request from CRX Package Manager the exact information about just deployed package.
  This feature is beneficial for clarity and debugging purposes.

### Installing content packages

To install larger AEM packages that may include content pages, assets, and more, you can adjust the HTTP timeout setting. 
By default, the timeout is set to `10m`, but you have the option to increase it (e.g., to `3h`) or disable it completely (by using `0`).

To set the timeout for a single AEMC command, use the following syntax:

```shell
AEM_INSTANCE_HTTP_TIMEOUT=0 aem package deploy --file my-package.zip
```

It's important to be aware that AEMaaCS also has its own timeout for requests made to the Package Manager UI. For detailed information, please refer to the [documentation](https://experienceleague.adobe.com/docs/experience-manager-cloud-service/content/implementing/developer-tools/package-manager.html?lang=en#aemaacs-packages).

To skip the instance health check after running a command that would normally trigger it, `AEM_INSTANCE_CHECK_SKIP` environment variable can be used. This can save a lot of time when deploying a lot of packages sequentially.

To skip the instance health check for a single AEMC command, use the following syntax:

```shell
AEM_INSTANCE_CHECK_SKIP=true aem package deploy --file my-package.zip
```

### Seeing why a package install failed

AEM answers a failed package install with one line, while the cause, often with a stack trace, lands in its error log. On a local instance, AEMC shows exactly what AEM logged during the failed install, right under the error, with no extra flag and without opening `crx-quickstart/logs/error.log`:

```console
$ aem package deploy --file my-package.zip
INFO[...] local_author > installing package '/etc/packages/my-group/my-package-1.0.0.zip'
WARN[...] local_author > error log has entries from installing package 'my-package-1.0.0.zip'
local_author > error log while installing package 'my-package-1.0.0.zip':
10.12.2026 10:17:44.212 *ERROR* [qtp184249454-4988] org.apache.jackrabbit.vault.packaging.impl.JcrPackageImpl Refusing to install package my-group:my-package:1.0.0: required dependencies missing: [my-group:my-dependency:[1.0.0,2.0.0)]
ERRO[...] local_author > cannot install package '/etc/packages/my-group/my-package-1.0.0.zip'; unexpected status: Refusing to install package ...
```

In CI the lines are a collapsible section under the error annotation (see [CI output](#ci-output)).

- Only lines of this install: the position in the log is remembered before the install and the log is read from there, not its last lines, so nothing older is shown and nothing logged during the install is missed. A log rotated in between is followed.
- On by default; `instance.package.install.log.enabled: false` turns it off.
- Free when the install succeeds: the log is read only after a failure. Works with the default JSON endpoint and the HTML one alike.
- Whole entries: of a long log, the last entries that fit in `instance.package.install.log.tail_lines` (2000 by default) are kept, stack traces never cut at their start, and the title says how many earlier lines were cut.
- Lines of other threads logged meanwhile are included as they are, as they may be part of the cause.
- Remote and AEM as a Cloud Service instances expose no log files, so nothing is shown for them; neither for a local instance whose files are not on this machine, such as AEM in a container.

### Installing packages with troubleshooting

Starting from version 1.4.0 (see [#177](https://github.com/wttech/aemc/pull/177)), AEMC now supports AEM package installations using an HTML report serving endpoint, similar to CRX Package Manager's. While this method may result in slightly extended installation times, it provides a comprehensive HTML report detailing the package installation process.

This new feature offers two distinct modes for leveraging its benefits:

1. Saving HTML report to file:

   ```shell
   AEM_INSTANCE_PACKAGE_INSTALL_HTML_ENABLED=true aem package deploy --file my-package.zip
   ```

2. Direct console output of HTML report:

   ```shell
   AEM_INSTANCE_PACKAGE_INSTALL_HTML_ENABLED=true AEM_INSTANCE_PACKAGE_INSTALL_HTML_CONSOLE=true aem package deploy --file my-package.zip
   ```

## CI output

In CI, AEM Compose writes its console output the way the CI service renders it. Only the presentation changes, never what a command does.

| CI service | Detected by | Errors | Long excerpts (the end of a failed Cloud Manager step's log, the package install output of `instance.package.install_html.console`, a local instance's error log of a failed package install) |
|---|---|---|---|
| GitHub Actions (also Gitea and Forgejo Actions) | `GITHUB_ACTIONS=true` | `::error::` annotations | `::group::` |
| GitLab CI | `GITLAB_CI=true` | - | collapsed `section_start` |
| Azure Pipelines | `TF_BUILD=True` | `##vso[task.logissue]` issues | `##[group]` |
| TeamCity | `TEAMCITY_VERSION` | `##teamcity[message status='ERROR']` | `##teamcity[blockOpened]` |
| Buildkite | `BUILDKITE=true` | - | collapsed `---` group, followed by `+++ AEM Compose` |

- `output.ci` (`AEM_OUTPUT_CI`) is `auto` by default; set a service name to force its markers or `none` to write none.
- Markers are written only with `output.format: text` and logs on the console (`output.log.mode: console|both`; with `both` the log file gets them too), so `--output-format json|yml` and `--output-value` stay as they are.
- Colors are on in a detected CI, which renders them, so logs read as on a terminal (`INFO[...]` rather than `time=... level=...`). `NO_COLOR` turns them off ([no-color.org](https://no-color.org)); `FORCE_COLOR` turns them on in a CI that is not detected but renders colors (e.g. Jenkins with the AnsiColor plugin, [force-color.org](https://force-color.org)). An explicit `output.no_color` wins over both. Progress bars appear only on a terminal.
- A Cloud Manager step's log tail, a package install output and an error log come from elsewhere, so on GitHub workflow commands in them are not processed (`::stop-commands::`).
- In CI, the package install output is written as one section once the install ends, so that instances processed in parallel do not mix their sections; outside CI it is streamed as it comes.
- Nothing is written to `$GITHUB_STEP_SUMMARY`; use `aem cloudmanager execution summary --file "$GITHUB_STEP_SUMMARY"` for that.
