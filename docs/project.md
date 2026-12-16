# AEM project

Setting up an AEM project with AEM Compose: choosing the task runner, and problems met on the way.

## Choosing a task runner

The project tasks and tools are run by [mise](https://mise.jdx.dev) (default) or [Task](https://taskfile.dev), chosen when scaffolding: `aem project scaffold --runner mise|task` (or `curl ... | AEM_RUNNER=task sh` when installing). Both share the same `aem.yml`, dotenv files and tasks; only the way tools and tasks are run differs.

|                         | mise (recommended)                                                                 | Task                                                                    |
|-------------------------|------------------------------------------------------------------------------------|-------------------------------------------------------------------------|
| Run a task              | `mise run setup`, list them with `mise tasks`                                      | `sh taskw setup`, list them with `sh taskw --list`                      |
| Run AEM Compose         | `aem instance status`                                                              | `aem instance status`                                               |
| First use of a clone    | `mise trust`                                                                       | nothing                                                                 |
| Fresh machine or CI     | nothing to install: `./bin/mise` downloads the pinned mise; on CI set `MISE_TRUSTED_CONFIG_PATHS` to the checkout | nothing to install: `taskw` and `aemw` download Task and AEM Compose |
| Tools                   | AEM Compose, Java and Maven, pinned in `mise.toml`; any other tool is one line more | AEM Compose (`aemw`), Task (`taskw`), Maven (`mvnw`); Java downloaded by AEM Compose |
| Java                    | installed by mise, shared by AEM, Maven and the IDE                                | downloaded by AEM Compose, used by AEM and `mvnw`                       |
| Download verification   | checksums of every tool for every platform in `mise.lock`                          | checksums of AEM Compose and Task published with their releases         |
| Behind a TLS-inspecting proxy | the company certificate in the system trust store                            | `CURL_CA_BUNDLE`, or the opt-out `AEM_INSECURE_DOWNLOAD=true`           |
| Variables from the shell vs dotenv files | dotenv files win (mise semantics); override in `.env`              | shell wins over dotenv files in AEM Compose; Taskfile `env` wins over the shell |
| Windows                 | tasks need Git Bash: set `windows_default_inline_shell_args = "bash -c"` in the global mise config | wrappers need `sh` (e.g. Git Bash); tasks run in Task's own shell |
| Offline                 | a mirror or a prefilled mise cache; or `aem` on the `PATH` with tools set by paths in `aem.yml` | archives placed by hand where the wrappers say; tools set by paths in `aem.yml` |
| Choose it when          | starting a project, or one tool for all the tools of a project is wanted           | the team or CI already relies on Task and the wrapper scripts           |

## Troubleshooting

### Dispatcher setup after migrating from Gradle plugins

If you're migrating from [Gradle AEM Plugin](https://github.com/wttech/gradle-aem-plugin) you may run into issue with setting up dispatcher.
In case of error when running task dispatcher:start or dispatcher:setup:

```
2024-01-22 16:37:23 dispatcher  | 2024/01/22 15:37:23 Dispatcher configuration validation failed:
2024-01-22 16:37:23 dispatcher  | 2024/01/22 15:37:23   /mnt/dev/src/conf.d/variables/default.vars: lstat /etc/httpd.extra: no such file or directory
2024-01-22 16:37:23 dispatcher  |
2024-01-22 16:37:23 dispatcher  | ERROR Mon Jan 22 15:37:23 UTC 2024 Configuration invalid, please fix and retry,
2024-01-22 16:37:23 dispatcher  |               Line numbers reported are correct for your configuration files.
```

Check if there is a broken symlink/file in `dispatcher/src/variables/default.vars`. If the file exists, delete it and
run the task again.

### Exception while unpacking dispatcher on Linux

If you're setting up your instance for the first time on a Linux OS (i.e. Ubuntu with Gnome Shell), you may stumble upon the following error:

```
INFO[2025-02-27 13:17:09] preparing new SDK 'aem/home/lib/aem-sdk-2025.2.19687.20250225T164325Z-250100.zip'
INFO[2025-02-27 13:17:09] unpacking SDK ZIP 'aem/home/lib/aem-sdk-2025.2.19687.20250225T164325Z-250100.zip' to dir 'aem/home/opt/vendor/sdk'
INFO[2025-02-27 13:17:09] unpacked SDK ZIP 'aem/home/lib/aem-sdk-2025.2.19687.20250225T164325Z-250100.zip' to dir 'aem/home/opt/vendor/sdk'
INFO[2025-02-27 13:17:09] unpacking SDK dispatcher tools using script 'aem/home/opt/vendor/sdk/aem-sdk-dispatcher-tools-2.0.235-unix.sh' to dir 'aem/home/opt/vendor/sdk/dispatcher'
# Failed to parse arguments: Unknown option -title
ERRO[2025-02-27 13:17:10] cannot run SDK dispatcher tools unpacking script 'aem/home/opt/vendor/sdk/aem-sdk-dispatcher-tools-2.0.235-unix.sh': exit status 1
getting started
  AEM Compose project is not yet ready to use!

  Be sure to provide AEM files (SDK ZIP or Quickstart JAR + License + Service Packs) to directory 'aem/home/lib'.
task: Failed to run task "init": exit status 1
```

Important line is `Unknown option -title`.

To fix this, **make sure that `xterm` is installed and available on your system**, and re-run the task.
