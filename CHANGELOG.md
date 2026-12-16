# Changelog

Notable changes of AEM Compose, following [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and [Semantic Versioning](https://semver.org/).
How to move a project from one major version to the next is described in [UPGRADING.md](UPGRADING.md).

## [Unreleased]

### Added

- `aem cloudmanager pipeline run --mode emergency` starts a production pipeline in Adobe's emergency mode, which skips the security and performance tests where Adobe has enabled it for the program; a running execution in another mode is not followed, and executions show their mode. See [guide](docs/cloudmanager.md#running-pipelines-from-ci).

## [3.1.0] - 2026-12-16

### Added

- `aem cloudmanager` (alias `cm`) reads Cloud Manager programs, environments and pipelines, runs pipelines (optionally on another branch) and awaits executions until they finish, wait for an approval, pass a step or an AMS deploy command. Exit codes and the output field `status` tell a failed, cancelled, timed out or busy run apart. A run is safe to repeat from CI: `--if-busy attach-own` follows what the same credentials started, a start whose answer was lost is recognized instead of repeated, maintenance and rate limits are waited out, and `--ref` is checked against what the build takes (`--ref-restore` puts the previous ref back, never over someone else's change or a newer execution holding the pipeline, and exits with 1 when the ref cannot be restored otherwise). `--if-busy wait` starts once the pipeline is free. `execution advance` and `cancel` decide approvals, managed and paused deployments and quality gates, safe to repeat; `--auto-advance` decides named steps while awaiting and `--if-busy cancel` replaces someone else's running execution. A failed execution shows the end of the failed step's log; `execution step log|metrics`, `execution summary` (Markdown) and `execution report` (JUnit) serve CI views. The credentials go only to the Cloud Manager API and an environment's AEM Developer Console, never along a link or redirect to another host or to plain HTTP. See [guide](docs/cloudmanager.md#running-pipelines-from-ci).
- `aem cloudmanager environment variable` and `pipeline variable` list, save and delete Cloud Manager variables, one from flags or many from a file. `save` sends only what differs, in one request, keeps existing secrets unless `--force` is given, refuses type changes and invalid values before anything is sent, and `--await` waits until the changes are applied; `delete` is confirmed in a terminal or with `--yes`. Secret values never come from flags and are hidden in the debug log. See [guide](docs/cloudmanager.md#variables).
- `aem cloudmanager environment log list|download|tail` lists, downloads and follows the logs Cloud Manager keeps of an environment's author, publish, dispatcher and preview services. `download` reads the newest day as it is being written, so it is complete up to now, and writes several days one after another; `tail` shows the last lines and follows the log live, also past midnight (UTC), renewing expired storage addresses. Unknown services and log names are refused before any request with the ones the environment keeps, and a missing log of today (e.g. of a hibernated environment) is explained. See [guide](docs/cloudmanager.md#environment-logs).
- `aem cloudmanager repository list|read|publish`: `publish` pushes a directory, as it is on disk without what git ignores, to the branch of a Cloud Manager git repository the pipeline builds, as one commit naming its source; each snapshot is added on top of the branch (`--single-commit` replaces it instead), a snapshot already there is not pushed again, and a push raced by another job is repeated. Git credentials come from `cm.git.username` and `cm.git.password` or git's own credential helpers. `pipeline run --publish` publishes first and deploys exactly that commit, and pushes nothing onto a busy pipeline unless `--if-busy wait` or `cancel` frees it first; `pipeline run --commit` follows an execution building the commit, or one its push started, whatever `--if-busy` says, also one the same credentials started before its commit is known, and checks the build takes it. See [guide](docs/cloudmanager.md#publishing-code-to-cloud-manager-git).
- `aem cloudmanager cdn purge` purges paths, surrogate keys (`--soft` to mark them stale) or everything (`--all`, confirmed in a terminal or with `--yes`) from the CDN cache of an environment's publish or preview tier, or a custom domain, with the purge key of the project's `cdn.yaml`. See [guide](docs/cloudmanager.md#cdn-purge).
- `aem cloudmanager rde` develops on a Rapid Development Environment as Adobe's `aio aem rde` plugin does: `status`, `history`, `install` of content packages, OSGi bundles and configurations, content files and content XML (at `--path` or where they lie under `jcr_root`), dispatcher configurations, frontends and environment configurations of the config pipeline (a directory is zipped, an address downloaded, the type told from the file), `delete`, `restart`, `reset` (confirmed in a terminal or with `--yes`) and `logs`, which follows loggers on a service and removes its log configuration at the end. Changes are awaited until the RDE has applied them, with the exit codes of the other Cloud Manager commands. See [guide](docs/cloudmanager.md#rapid-development-environments).
- Adobe's states of an RDE update (`cm.rde.update.status.*`), its reasons for refusing a change while busy (`cm.rde.busy_reasons`) and the states of a release and its tiers (`instance.cloud.release.state.*`, `instance.cloud.release.tier.state.*`) are configuration, so a value Adobe adds needs no new release; an update ending in a status no set names fails and a tier in such a state is not taken as running, with a warning naming the option, instead of passing as success. `rde install --type` sends a type AEM Compose does not know as given. A moved AEM Developer Console API is reported with the option of its path (`instance.cloud.devconsole.path`).
- A warning when an environment variable named after a config section is set, such as `AEM_CM_PIPELINE`, which would hide every option under it.
- CI-aware console output (`output.ci`, detected by default): in GitHub Actions, GitLab CI, Azure Pipelines, TeamCity and Buildkite, logs are colored, errors become the service's annotations, and the end of a failed Cloud Manager step's log, the package install output (`instance.package.install_html.console`) and the error log of a failed install are collapsible sections. `NO_COLOR` and `FORCE_COLOR` are honoured. See [guide](docs/configuration.md#ci-output).
- A failed package install on a local instance shows why: exactly what AEM wrote to its error log during that install, right under the error (a collapsible section in CI), instead of a one-line message. The log position is remembered before the install and read only after a failure, a rotated log is followed, and whole entries such as stack traces are kept from the end up to `instance.package.install.log.tail_lines` (2000 by default); `instance.package.install.log.enabled: false` turns it off. See [guide](docs/configuration.md#seeing-why-a-package-install-failed).
- Every command's output has a `status` field (`ok` or `error`).
- `aem instance hibernate` and `aem instance dehibernate` put AEM as a Cloud Service sandbox environments to sleep and wake them (experimental). `aem instance list` shows the state of a cloud instance's tier, and a command on a hibernated environment says how to wake it, or wakes it with `instance.cloud.dehibernate.auto`. Repeating either while it runs is not an error. See [guide](docs/instances.md#aem-as-a-cloud-service-hibernation).
- Instance `credentials` with `type: basic | bearer | ims`, connecting to AEM as a Cloud Service with an AEM technical account (OAuth Server-to-Server or legacy JWT) or a Local Development Token from the AEM Developer Console. Credentials of every type go only to the instance's host (and, for AEM as a Cloud Service, the author of its environment), never along a redirect to another host or to plain HTTP from HTTPS. See [guide](docs/instances.md#instance-credentials).
- AEM as a Cloud Service instances are recognized by their Adobe-managed host or by `ims` or `bearer` credentials: OSGi commands report that the OSGi Web Console is not available, instance checks are limited to reachability and the health probe (`/system/probes/health`), and ad hoc URLs of authors get the author role.

### Changed

- Project templates list every option with its default commented out (`#key: value`), so a default improved in a release, such as a status Adobe adds, reaches a project by itself; a project sets only what differs. Existing projects keep their files: removing or commenting out the options they never changed lets them follow the defaults too.
- Debug output of instance requests (`instance.http.debug`) hides the `Authorization` and cookie headers.
- In a detected CI service, the console log is colored with short levels (`INFO[…]`) instead of `time=… level=…`; `NO_COLOR` (or `output.no_color: true`) keeps the previous format.

### Deprecated

- Top-level `user` and `password` of an instance, replaced by `credentials` with `type: basic`; removed in 4.0.

### Fixed

- A package installed with errors through the HTML endpoint with `instance.package.install_html.strict: false` warns with the path of the HTML report, instead of `%!s(<nil>)`.
- The package install output of `instance.package.install_html.console` follows `output.log.mode` and `--output-format` like other output, instead of going straight to the standard output, where it broke JSON and YML output.
- Finding a package by PID sees a package right after it is created or uploaded; on AEM as a Cloud Service the lookup by name went through an asynchronous index and missed it for seconds.
- `aem repo node read`, `aem osgi bundle|component|config read` and `aem oak index read` fail with the cause when the state cannot be read, instead of reporting success with "state cannot be read".
- Reading node properties fails when the response is not JSON, instead of returning no properties.

## [3.0.0] - 2026-11-26

### Changed

- **Breaking:** `aem instance upgrade` refuses instances in service mode (`instance.local.service_mode`), as the upgrade boots AEM outside the service. See [UPGRADING.md](UPGRADING.md#instance-upgrade-in-service-mode).
- **Breaking:** variables in the config file use the [Compose Specification interpolation](https://github.com/compose-spec/compose-spec/blob/main/12-interpolation.md) syntax (`${VAR:-default}`) instead of Go templates with `[[ ]]` delimiters, which IDEs could not parse or format as YAML ([#157](https://github.com/wttech/aemc/issues/157)). Variables are replaced after the file is parsed, in values only. See [UPGRADING.md](UPGRADING.md#variables-in-config-file).
- **Breaking:** dotenv files (`.env`, `.env.local`, `local.env`) no longer override variables already set in the environment, as in [Twelve-Factor App](https://12factor.net/config), Docker Compose and mise. See [UPGRADING.md](UPGRADING.md#dotenv-files).
- `aem instance backup perform` stops the running instances together, archives them honouring the instance processing mode and starts them together again, so it waits for one startup instead of one per instance; disk space is checked for all instances up front and old backups are pruned once at the end. `restore` honours the processing mode too ([#258](https://github.com/wttech/aemc/issues/258)).
- **Breaking:** supportive tools are downloaded to `aem/home/opt/vendor` (`base.tool_dir`), so `aem vendor clean` no longer deletes the AEM Compose and Task binaries of the wrapper scripts, which failed on Windows ([#322](https://github.com/wttech/aemc/issues/322)). See [UPGRADING.md](UPGRADING.md#tool-directory).

### Added

- Projects run by [mise](https://mise.jdx.dev), the default of `aem project scaffold --runner mise|task`: `mise.toml` with the project tasks and pinned tools (AEM Compose, Java, Maven) locked with checksums in `mise.lock`, AEM Compose and Maven on the Java installed by mise, and `bin/mise` to run it where mise is not installed, e.g. on CI. No wrapper scripts. See [guide](docs/project.md#choosing-a-task-runner) for a comparison with Task.
- Command `aem config migrate` converting 2.x config files to the 3.x syntax; reading a 2.x config file stops with a hint to run it. Removed in 4.0.
- Config file *aem.yml* in the project root, looked up before *aem/default/etc/aem.yml* ([#309](https://github.com/wttech/aemc/issues/309)).
- Global flags `-C, --cd` to run for a project in another directory and `--config` to choose the config file ([#98](https://github.com/wttech/aemc/issues/98)).
- Built-in variables `AEM_PROJECT_DIR`, `AEM_OS`, `AEM_ARCH` and `AEM_ARCHIVE_EXT` in the config file.

- The wrapper scripts of projects run by Task (`aemw`, `taskw`) verify TLS, with a clear error and the `AEM_INSECURE_DOWNLOAD=true` opt-out behind TLS-inspecting proxies, and the checksums of the downloaded archives; they refuse unsupported platforms. Task 3.54.0; Maven Wrapper 3.3.4 without the binary `maven-wrapper.jar`.

- Project files for AEM as a Cloud Service and instance projects use Java 21 (Temurin 21.0.13), as current AEM SDKs do not start on Java 11; classic projects keep Java 11.

- **Breaking:** the dispatcher of app projects is reached at `publish.localhost` (and `author.localhost` on classic projects) instead of `publish`, `publish.aem.local` and `author.aem.local`. Names under `.localhost` resolve to the machine itself ([RFC 6761](https://www.rfc-editor.org/rfc/rfc6761)), so the `dispatcher:hosts` task, which edited the hosts file with administrator rights, is removed. See [UPGRADING.md](UPGRADING.md#dispatcher-domains).

- The `dispatcher:check` task of app projects retries for up to 5 minutes while the dispatcher warms up and follows redirects, e.g. to the home page, instead of one request after a fixed 3-second wait, which failed on cold starts, especially on Windows ([#353](https://github.com/wttech/aemc/issues/353)).

- Java 25 accepted for running AEM (`vendor.java.version_constraints`), as AEM as a Cloud Service supports it; the Java used by default stays the same.

### Security

- Dependencies with known vulnerabilities updated: `golang.org/x/crypto` 0.52.0, `golang.org/x/net` 0.55.0, `github.com/klauspost/compress` 1.18.7.
- Archives (instance backups, downloaded Java, AEM SDK, `aem file`) are handled with [`github.com/mholt/archives`](https://github.com/mholt/archives), the successor of the abandoned `github.com/mholt/archiver/v3`, which has unfixed path traversal vulnerabilities ([CVE-2025-3445](https://github.com/advisories/GHSA-7vpp-9cxj-q8gv), [CVE-2024-0406](https://github.com/advisories/GHSA-rhh4-rh7c-7r5v)). Entries that would land outside the target dir or be written through a symlink are refused, as they are when unpacking content packages. File modes and symlinks are kept; backups stay compatible both ways.

### Removed

- Template functions in the config file (Sprig functions and `canonicalPath`).
- Unused setting `instance.local.tool_dir`.
- **Breaking:** setting `instance.local.backup_dir`, replaced by `instance.local.backup.dir`.
- **Breaking:** flag `--template` of `aem config value`; read a value with `--key` or filter all values with `aem config values --output-query`.

### Fixed

- `aem instance upgrade` boots the instance once from the new Quickstart JAR and shuts it down again, as Adobe's [in-place upgrade](https://experienceleague.adobe.com/en/docs/experience-manager-65-lts/content/implementing/deploying/upgrading/in-place-upgrade) requires; starting it from the unpacked app JAR applied the upgrade only partly, e.g. AEM 6.5 LTS 6.6.2 to 6.6.3 left over a third of the bundles unresolved ([#355](https://github.com/wttech/aemc/issues/355)). The installed build is recorded first where Quickstart expects it, so AEM runs its upgrade tasks (e.g. content migration) in upgrade mode instead of install mode. The upgrade therefore takes minutes and needs the instance HTTP port free. If the boot fails, the instance stays outdated: `instance start` refuses it and `instance upgrade` runs again. See [guide](docs/instances.md#upgrading-local-instances).
- The built-in Java version constraints, used when the config file does not set `vendor.java.version_constraints`, were malformed (`=>` instead of `>=`) so checking the Java version failed.
