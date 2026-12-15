<p align="center">
<picture><source srcset="docs/logo-with-text-white.png" media="(prefers-color-scheme: dark)"><img src="docs/logo-with-text.png" alt="AEM Compose Logo" height="100"></picture>
</p>

<p align="center">
<strong>One CLI for every AEM: local SDK, on-premise and AEM as a Cloud Service.</strong><br>
Instances · Packages · Content · OSGi · Cloud Manager · Rapid Development Environments
</p>

<p align="center">
<a href="https://github.com/wttech/aemc/releases"><img src="https://img.shields.io/github/downloads/wttech/aemc/total" alt="GitHub All Releases"></a>
<a href="https://github.com/wttech/aemc/releases"><img src="https://img.shields.io/github/v/release/wttech/aemc?color=lightblue&label=Last%20Release" alt="Last Release Version"></a>
<img src="https://img.shields.io/github/go-mod/go-version/wttech/aemc" alt="Go Version">
<a href="http://www.apache.org/licenses/"><img src="https://github.com/wttech/aemc-ansible/raw/main/docs/apache-license-badge.svg" alt="Apache License, Version 2.0, January 2004"></a>
<br>
<sub>Proudly sponsored by:</sub>
<br><br>
<a href="https://enterprisesolutions.wpp.com/" target="_blank">
<picture><source srcset="docs/wpp-es-primary-white.svg" media="(prefers-color-scheme: dark)"><img src="docs/wpp-es-primary-navy.svg" alt="WPP Enterprise Solutions" height="20"></picture>
</a>
</p>

---

**AEM Compose**

AEM Compose (AEMC) is one tool for Adobe Experience Manager wherever it runs: on a developer's machine, on your own servers or as a Cloud Service.

- **Develop locally:** AEM SDK or quickstart instances set up, started and backed up in minutes, with the JDK tied to the project; packages, OSGi and content synchronized both ways.
- **Deploy anywhere:** the same commands install packages, configure OSGi and replicate on local, on-premise and AMS instances alike, from a laptop or CI.
- **Deliver to AEM as a Cloud Service:** Cloud Manager pipelines run and awaited from any CI, releases approved, variables kept as code, code published to Cloud Manager git, the CDN purged, logs followed, and Rapid Development Environments updated in seconds ([details](#cloud-manager)).
- **Automate:** Terraform, Pulumi and Ansible build on the same core.

- Reusable core designed to handle advanced dev-ops operations needed to manage AEM instances
- Various distributions based on core for context-specific use cases:
  - [*CLI*](#cli---overview) - for developer workstations, shell scripting
    - [AEM Project Quickstart](https://github.com/wttech/aemc#cli---aem-project-quickstart) - add development environment automation to the existing AEM projects
    - [Docker Example](examples/docker) - for experiments only
  - [*Terraform AEM Provider*](https://github.com/wttech/terraform-provider-aem) - set up with ease higher environments (VMs and AEM instances) in the cloud (AWS, Azure, GCP, etc.)
  - [*Pulumi AEM Provider*](https://github.com/wttech/pulumi-aem-native) - working the same as Terraform AEM Provider but with Pulumi
  - [*Ansible Collection/Modules*](#ansible-collection) - for managing higher AEM environments
    - [Packer Example](https://github.com/wttech/aemc-ansible/tree/main/examples/packer) - starting point for baking AWS EC2 image using Ansible
    - [Local Example](https://github.com/wttech/aemc-ansible/tree/main/examples/local) - development & testing sandbox for AEM Compose project
- Fast & lightweight
- Usable on all operating systems and architectures without pre-installing any dependencies

# References

* Blog Posts
  * [Get your AEM together with AEM Compose!](https://wttech.blog/blog/2023/get-your-aem-together-with-aem-compose/) by [Krystian Panek](mailto:krystian.panek@vml.com)
  * [Turning IDE into an AEM development powerhouse](https://wttech.blog/blog/2024/turning-ide-into-an-aem-development-powerhouse/) by [Krystian Panek](mailto:krystian.panek@vml.com) and [Dominik Przybył](mailto:dominik.przybyl@vml.com)
* Talk at AdaptTo 2024 Conference - [First-ever IaC Providers for AEM](https://adapt.to/2024/schedule/lightning-talks/first-ever-iaac-providers-for-aem) by [Krystian Panek](mailto:krystian.panek@vml.com)
* Talk at AdaptTo 2023 Conference - [Get Your AEM Together: AEM Compose, the Ultimate DevEx Tool](https://adapt.to/2023/schedule/get-your-aem-together-aem-compose-the-ultimate-devex-tool) by [Tomasz Sobczyk](mailto:tomasz.sobczyk@vml.com) & [Krystian Panek](mailto:krystian.panek@vml.com)

[![AdaptTo 2023 Video](docs/adapto-to-video.png)](https://www.youtube.com/watch?v=EH4ubsxNpbs)

# Table of Contents

- [References](#references)
- [Table of Contents](#table-of-contents)
- [Distributions](#distributions)
  - [CLI - Overview](#cli---overview)
  - [CLI - Screenshots](#cli---screenshots)
  - [CLI - AEM Project Quickstart](#cli---aem-project-quickstart)
  - [IaaC Providers](#iaac-providers)
  - [Ansible Collection](#ansible-collection)
  - [Go Scripting](#go-scripting)
- [Dependencies](#dependencies)
- [Configuration](#configuration)
  - [Defaults](#defaults)
  - [Overriding default configuration](#overriding-default-configuration)
  - [Configuration precedence](#configuration-precedence)
  - [Context-specific customization](#context-specific-customization)
    - [Improving performance](#improving-performance)
    - [Increasing verbosity](#increasing-verbosity)
    - [Installing content packages](#installing-content-packages)
    - [Seeing why a package install failed](#seeing-why-a-package-install-failed)
    - [Installing packages with troubleshooting](#installing-packages-with-troubleshooting)
- [Concepts](#concepts)
  - [Local vs Remote Instances](#local-vs-remote-instances)
  - [Instance Credentials](#instance-credentials)
  - [AEM as a Cloud Service Hibernation](#aem-as-a-cloud-service-hibernation)
  - [Cloud Manager](#cloud-manager)
    - [Compared with Adobe's tools](#compared-with-adobes-tools)
    - [Getting a Cloud Manager credential](#getting-a-cloud-manager-credential)
    - [Variables](#variables)
    - [CDN purge](#cdn-purge)
    - [Environment logs](#environment-logs)
    - [Running pipelines from CI](#running-pipelines-from-ci)
    - [Publishing code to Cloud Manager git](#publishing-code-to-cloud-manager-git)
    - [Rapid Development Environments](#rapid-development-environments)
  - [CI output](#ci-output)
  - [Instance ID Naming Convention](#instance-id-naming-convention)
    - [Example Instance IDs](#example-instance-ids)
    - [Using Instance IDs](#using-instance-ids)
- [Examples](#examples)
  - [Managing Local Instances](#managing-local-instances)
  - [Deploying Packages](#deploying-packages)
  - [OSGi Configuration](#osgi-configuration)
  - [Repository Operations](#repository-operations)
  - [Content Synchronization](#content-synchronization)
  - [Instance Backups](#instance-backups)
    - [Basic Commands](#basic-commands)
    - [Backup \& Restore Cycle](#backup--restore-cycle)
    - [Named Backups](#named-backups)
    - [Retention and Disk Space](#retention-and-disk-space)
  - [Replication agents](#replication-agents)
  - [SSL by Default](#ssl-by-default)
  - [Global Trust Store](#global-trust-store)
- [Troubleshooting](#troubleshooting)
  - [Migration from Gradle plugins](#migration-from-gradle-plugins)
  - [Exception while unpacking dispatcher on Linux](#exception-while-unpacking-dispatcher-on-linux)
- [Contributing](#contributing)
- [Authors](#authors)
- [License](#license)

# Distributions

## CLI - Overview

Provides complete set of commands to comfortably work with CRX packages, OSGi configurations, repository nodes and more.

Key assumptions:

- Idempotent and fast
- Rich configuration options
- Self-describing, both machine & human-readable 
- Multiple input & output formats (text/yaml/json)

Main features:

- easy & declarative setup of:
  - JDK (isolated, version tied to project)
  - AEM instances (run modes, JVM & start opts, env & secret vars, Sling props, custom admin password)
  - OSGi (configurations, bundles, components)
  - Crypto Support, Trust Store, SSL by Default
  - replication agents 
  - any repository nodes
- deploying AEM packages with:
  - efficiently upload with optimized memory usage (constant and independent of package size)
  - automatic workflow toggling - avoiding DAM asset renditions regeneration
  - advanced snapshot handling - avoiding redeploying the same package by checksum verification
  - customizable instance health checking
  - the cause of a failed install at hand: what AEM logged during that install, shown right under the error ([details](#seeing-why-a-package-install-failed))
- building AEM packages with:
  - source code change detection - avoiding rebuilding application when it is not needed (task `sources` of [mise](https://mise.jdx.dev/tasks/task-configuration.html#sources) or [Task](https://taskfile.dev/usage/#prevent-unnecessary-work))
- delivering to AEM as a Cloud Service through [Cloud Manager](#cloud-manager):
  - pipelines run and awaited from any CI, safe to retry, with exit codes telling failed, cancelled, timed out and busy runs apart
  - approvals and managed deployments decided by command, Markdown and JUnit reports for CI views
  - environment and pipeline variables as code, CDN purge, environment logs, code published to Cloud Manager git
  - Rapid Development Environments: packages, bundles, configurations, content, dispatcher and frontend installed in seconds
  - sandbox environments hibernated and woken
- making AEM instance backups (with restoring)
  - advanced archive format to speed up performance and storage efficiency ([ZSTD](https://github.com/facebook/zstd) used by default)
  - instance state aware - stopping, archiving then starting again AEM instances automatically (if needed)
- content synchronization between running instance and local file system

Worth knowing:

- On Windows use it with [Git Bash](https://gitforwindows.org/) ([CMD](https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/cmd) and [PowerShell](https://learn.microsoft.com/en-us/powershell/scripting/overview) are not supported nor tested)

## CLI - Screenshots

Help command:

<img src="docs/cli-help-home.png" alt="CLI Help Home" width="600"/>

Instance commands:

<img src="docs/cli-help-instance.png" alt="CLI Help Instance" width="320"/>

Package commands:

<img src="docs/cli-help-pkg.png" alt="CLI Help Package" width="320"/>

Setup task:

- AEM instances are provisioned only when the configuration is changed
- AEM dispatcher set up using container engine, redeployed only when there are configuration changes as well
- Health checks executed to confirm the stability of the environment as a whole

<img src="docs/cli-demo-short.gif" alt="CLI Demo"/>

## CLI - AEM Project Quickstart

Supported project types:

- with structure based on [Adobe AEM Project Archetype](https://github.com/adobe/aem-project-archetype#usage), compatibility:

  | AEM Compose | AEM Project Archetype  |
  |-------------|------------------------|
  | >= 1.2.0    | 41, 42, 43, 47, 48, 51 |

- with any type of structure, however afterwards only a little customizations in *mise.toml* (or *Taskfile.yml*) need to be done to reflect configuration related to built AEM application artifact path and AEM dispatcher files location,
- empty folder; the project kind will be needed to be specified explicitly during scaffolding.

---

Run command below to install the AEM Compose tool in your project:

```shell
curl https://raw.githubusercontent.com/wttech/aemc/main/project-install.sh | sh
```

Then scaffold the AEM Compose files in the project, as the installation prints. Scaffolding:

- sets up ready-to-use tasks, which aggregate one or many AEM Compose CLI commands into useful procedures,
- provides configuration for provisioning AEM instances (installing service pack, setting replication agents, etc.),
- provides configuration for running AEM Dispatcher on [Podman](https://podman-desktop.io/) (by default) or [Docker](https://www.docker.com/products/docker-desktop/) (remember to install one of these tools before running the setup task).

Usually, the first steps to take are:

```shell
mise trust      # once per clone
mise run init
mise run setup
```

Examples in this document run AEM Compose as `aem`: in a project run by mise it is on the `PATH` when mise is [activated](https://mise.jdx.dev/getting-started.html#activate-mise) in the shell, otherwise use `mise exec -- aem`. In a project run by Task, use `sh aemw` instead.

### Choosing a task runner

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

## IaaC Providers

The tool is designed to be used in Infrastructure as a Code (IaaC) solutions such as [Terraform](https://www.terraform.io/) or [Pulumi](https://www.pulumi.com/).

See separate projects based on AEM Compose:

- Terraform Provider: <https://github.com/wttech/terraform-provider-aem>
- Pulumi Provider: <https://github.com/wttech/pulumi-aem>

## Ansible Collection

The tool is designed to be used in Ansible playbooks and roles.

See a separate project based on AEM Compose: <https://github.com/wttech/aemc-ansible>

## Go Scripting

Consider implementing any application on top of AEM Compose API like using snippet below:

File: *aem.go*

```go
package main

import "fmt"
import "os"
import aemc "github.com/wttech/aemc/pkg"

func main() {
    aem := aemc.DefaultAEM()
    instance, _ := aem.InstanceManager().NewByIDAndURL("remote_author", "http://admin:admin@192.168.1.2:4502")
    changed, err := instance.PackageManager().DeployWithChanged("/tmp/my-package.zip")
    if err != nil {
        fmt.Printf("cannot deploy package: %s\n", err)
        os.Exit(1)
    }
    if changed {
      if err := aem.InstanceManager().AwaitStartedOne(*instance); err != nil {
		  fmt.Printf("instance not stable after deploying package: %s\n", err)
		  os.Exit(1)
      }
    }
    fmt.Println("package deployed properly")
    os.Exit(0)
}
```

Then to run application use command:

```shell
go run aem.go
```

# Dependencies

This tool is written in Go. Go applications are very often self-sufficient which means that they are not relying on platform-specific libraries/dependencies. 
The only requirement is to use proper tool binary distribution for each operating system and architecture.
Check out [releases page](https://github.com/wttech/aemc/releases) to review available binary distributions.

# Configuration

## Defaults

Every option has a default built into AEM Compose. A project's config file lists them all, with the defaults commented out (`#timeout: 10m`): a default improved in a new release, such as a status Adobe adds, reaches the project by itself. Uncomment an option to set it; a project sets only what differs, such as its instances.

Below are listed all available configuration options ([source](pkg/project/instance/aem/default/etc/aem.yml)):

```shell
# AEM instances to work with
instance:

  # Full details of local or remote instances
  config:
    local_author:
      active: ${AEM_AUTHOR_ACTIVE:-true}
      http_url: ${AEM_AUTHOR_HTTP_URL:-http://127.0.0.1:4502}
      credentials:
        type: basic
        user: ${AEM_AUTHOR_USER:-admin}
        password: ${AEM_AUTHOR_PASSWORD:-admin}
      run_modes: [ local ]
      jvm_opts:
        - -server
        - -Djava.awt.headless=true
        - -Djava.io.tmpdir=${AEM_PROJECT_DIR}/aem/home/tmp
        - -agentlib:jdwp=transport=dt_socket,server=y,suspend=n,address=${AEM_AUTHOR_DEBUG_ADDR:-0.0.0.0:14502}
        - -Duser.language=en
        - -Duser.country=US
        - -Duser.timezone=UTC
      start_opts: []
      secret_vars:
        - ACME_SECRET=value
      env_vars:
        - ACME_VAR=value
      sling_props: []
    local_publish:
      active: ${AEM_PUBLISH_ACTIVE:-true}
      http_url: ${AEM_PUBLISH_HTTP_URL:-http://127.0.0.1:4503}
      credentials:
        type: basic
        user: ${AEM_PUBLISH_USER:-admin}
        password: ${AEM_PUBLISH_PASSWORD:-admin}
      run_modes: [ local ]
      jvm_opts:
        - -server
        - -Djava.awt.headless=true
        - -Djava.io.tmpdir=${AEM_PROJECT_DIR}/aem/home/tmp
        - -agentlib:jdwp=transport=dt_socket,server=y,suspend=n,address=${AEM_PUBLISH_DEBUG_ADDR:-0.0.0.0:14503}
        - -Duser.language=en
        - -Duser.country=US
        - -Duser.timezone=UTC
      start_opts: []
      secret_vars:
        - ACME_SECRET=value
      env_vars:
        - ACME_VAR=value
      sling_props: []

  # Tuning performance & reliability
  # 'auto'     - for more than 1 local instances - 'serial', otherwise 'parallel'
  # 'parallel' - for working with remote instances
  # 'serial'   - for working with local instances
  #processing_mode: auto

  # HTTP client settings
  #http:
    #timeout: 10m
    #debug: false
    #disable_warn: true
    # Skip verifying TLS certificates of instances accessed with basic credentials (e.g. self-signed ones)
    #ignore_ssl_errors: true

  # In-memory caching of instance values that are constant while it is running (system properties, AEM version, run modes)
  #cache:
    #enabled: true

  # State checking
  check:
    # Skip awaiting instances to be started or stopped
    #skip: false
    # Time to wait before first state checking (to avoid false-positives)
    #warmup: 1s
    # Time to wait for next state checking
    #interval: 6s
    # Number of successful check attempts that indicates end of checking
    #done_threshold: 4
    # Max time to wait for the instance to be healthy after executing the start script or e.g deploying a package
    #await_started:
      #timeout: 30m
    # Max time to wait for the instance to be stopped after executing the stop script
    #await_stopped:
      #timeout: 10m
    # Max time in which socket connection to instance should be established
    #reachable:
      #skip: false
      #timeout: 3s
    # Bundle state tracking
    #bundle_stable:
      #skip: false
      #symbolic_names_ignored: []
    # OSGi events tracking
    #event_stable:
      #skip: false
      # Topics indicating that instance is not stable
      #topics_unstable:
        #- "org/osgi/framework/ServiceEvent/*"
        #- "org/osgi/framework/FrameworkEvent/*"
        #- "org/osgi/framework/BundleEvent/*"
      # Ignored service names to handle known issues
      #details_ignored:
        #- "*.*MBean"
        #- "org.osgi.service.component.runtime.ServiceComponentRuntime"
        #- "java.util.ResourceBundle"
      #received_max_age: 5s
    # OSGi components state tracking
    component_stable:
      #skip: false
      pids:
        #include: ['com.day.crx.packaging.*', 'org.apache.sling.installer.*']
        #exclude: ['org.apache.sling.installer.hc.*', 'org.apache.sling.installer.core.impl.console.*']
        match:
          "disabled": []
          "no config": []
          "unsatisfied (reference)": []
          "satisfied": []
    # Sling Installer tracking
    #installer:
      #skip: false
      # JMX state checking
      #state: true
      # Pause Installation nodes checking
      #pause: true
    # Specific endpoints / paths (like login page)
    #path_ready:
      #timeout: 10s
    #login_page:
      #skip: false
      #path: "/libs/granite/core/content/login.html"
      #status_code: 200
      #contained_text: QUICKSTART_HOMEPAGE
    # Health probe of AEM as a Cloud Service instances (instead of the login page, not served by publish)
    #cloud_health:
      #skip: false
      #path: "/system/probes/health"
      #status_code: 200
      #contained_text: '"ok":true'

  # Managed locally (set up automatically)
  local:
    # Wait only for those instances whose state has been changed internally (unaware of external changes)
    #await_strict: true
    # Current runtime dir (Sling launchpad, JCR repository)
    #unpack_dir: "aem/home/var/instance"
    # Files copied to the runtime dir on its first boot and whenever they change:
    # subdir 'common' to every instance, a subdir named after an instance (e.g. 'author') to that instance only
    #override_dir: "aem/default/var/instance"
    # Instances are started and stopped by an OS service (e.g. systemd), so only their availability is awaited
    #service_mode: false
    # Archived runtime dirs (AEM instance backups)
    backup:
      # Directory holding backup files '*.aemb.tar.zst'
      #dir: "aem/home/var/backup"
      # Free space that must remain on the disk of 'dir' after a backup is made,
      # as a percentage of the disk or an absolute size (e.g. '50GB'); empty = no check.
      # 10% keeps the disk below the 90% at which AEM's DiskSpaceCheck health check turns critical.
      min_free: "10%"
      prune:
        # Prune old backups right after 'backup make' / 'backup perform'
        auto: true
        # Newest backups kept per instance and backup name; 0 = keep all.
        # 2 keeps one fallback in case the newest backup captured an already broken state.
        keep_last: 2
        # Optional cap on the total size of backups (e.g. '100GB'); empty = no cap.
        # Oldest backups are pruned first, but never the newest one of an instance and backup name.
        #max_size: ""

  # Status discovery (timezone, AEM version, etc)
  #status:
    #timeout: 500ms

  # JCR Repository
  #repo:
    #property_change_ignored:
      # AEM assigns them automatically
      #- "jcr:created"
      #- "cq:lastModified"
      # AEM encrypts it right after changing by replication agent setup command
      #- "transportPassword"

  # CRX Package Manager
  package:
    # Stream package files while uploading instead of buffering them in memory
    #upload_optimized: true
    # Force re-uploading/installing of snapshot AEM packages (just built / unreleased)
    #snapshot_patterns: [ "**/*-SNAPSHOT.zip" ]
    #snapshot_ignored: false
    # Use checksums to avoid re-deployments when snapshot AEM packages are unchanged
    #snapshot_deploy_skipping: true
    # Disable following workflow launchers for a package deployment time only
    toggled_workflows: [/libs/settings/workflow/launcher/config/asset_processing_on_sdk_*,/libs/settings/workflow/launcher/config/update_asset_*,/libs/settings/workflow/launcher/config/dam_*]
    # Also sub-packages
    #install_recursive: true
    # Use slower HTML endpoint for deployments but with better troubleshooting
    #install_html:
      #enabled: false
      # Print HTML directly to console instead of writing to file
      #console: false
      # Fail on case 'installed with errors'
      #strict: true
    #install:
      # Show what a local instance wrote to its error log while a package install that failed ran
      #log:
        #enabled: true
        # Lines kept from the end, in whole entries such as a stack trace
        #tail_lines: 2000
    # Number of changes after which the commit to the repository is performed
    #install_save_threshold: 1024
    # Allows to relax dependency handling if needed
    #install_dependency_handling: required
    # Controls how 'rep:policy' nodes are handled during import
    #install_ac_handling: ''
    # Determines whether a copy of the package is created during installation (saves disk space but prevents uninstallation)
    #install_extract_only: snapshot

  # 'SSL By Default'
  #ssl:
    #setup_timeout: 30s

  # OSGi Framework
  #osgi:
    #shutdown_delay: 3s

    #bundle:
      #install:
        #start: true
        #start_level: 20
        #refresh_packages: true

      # Force re-uploading/installing of snapshot OSGi bundles (just built / unreleased)
      #snapshot_patterns: [ "**/*-SNAPSHOT.jar" ]
      #snapshot_ignored: false
      # Use checksums to avoid re-installations when snapshot OSGi bundles are unchanged
      #snapshot_install_skipping: true

  # OAK Repository
  #oak:
    #index:
      #await_not_reindexed_timeout: 60m

  # Crypto Support
  #crypto:
    #key_bundle_symbolic_name: com.adobe.granite.crypto.file

  # Replication
  #replication:
    #bundle_symbolic_name: com.day.cq.cq-replication

  # Workflow Manager
  #workflow:
    #launcher:
      #lib_root: /libs/settings/workflow/launcher
      #config_root: /conf/global/settings/workflow/launcher
      #toggle_retry:
        #timeout: 10m
        #delay: 10s

  # AEM as a Cloud Service environments
  #cloud:
    # Developer Console API, used to hibernate and wake sandbox environments (experimental, no public API)
    #devconsole:
      #path: "/adobe/experimental/devconsole-expires-20261015/devconsole"
      #timeout: 30s
    # Awaiting a release (e.g. after waking an environment)
    #release:
      #interval: 15s
      #timeout: 30m
      # States of the release and its tiers, so a state Adobe adds is handled by configuration; a tier in a state none names is not taken as running
      #state:
        #running: ["running"]
        #hibernated: ["hibernated"]
      #tier:
        #state:
          #running: ["running"]
          #starting: ["starting"]
          #stopped: ["stopped"]
          #updating: ["updating"]
    # Text of the page AEM shows instead of content while the environment is hibernated
    #hibernation:
      #marker: "hibernated"
    # Wake a hibernated environment on demand, when a command needs it
    #dehibernate:
      #auto: false

#base:
  # Location of library files (AEM SDK ZIP, Quickstart JAR & License, Crypto keys, service packs, additional packages, etc.)
  #lib_dir: aem/home/lib
  # Location of temporary files (downloaded AEM packages, etc)
  #tmp_dir: aem/home/tmp
  # Location of supportive tools (downloaded Java, OakRun, unpacked AEM SDK), deleted by 'aem vendor clean'
  # A subdirectory of 'aem/home/opt', so the binaries downloaded there by the wrapper scripts are kept
  #tool_dir: aem/home/opt/vendor
  # Location of files kept per instance (deployment checksums of remote instances, reports of package installations)
  #cache_dir: aem/home/var/cache

#log:
  #level: info
  #timestamp_format: "2006-01-02 15:04:05"
  #full_timestamp: true

#input:
  #format: yml
  #file: STDIN

#output:
  #format: text
  # Text output of a command: 'ALL' (result and data), 'NONE' (result only), 'ONLY' (data only) or the name of a single data value
  #value: ALL
  # JMESPath query filtering the output (only JSON and YML formats)
  #query: ""
  # CI service whose log markers to write: error annotations and collapsible sections (auto|github|gitlab|azure|teamcity|buildkite|none)
  #ci: auto
  #log:
    # File path of logs written especially when output format is different than 'text'
    #file: aem/home/var/log/aem.log
    # Controls where outputs and logs should be written to when format is 'text' (console|file|both)
    #mode: console

vendor:
  # AEM instance source files
  #quickstart:
    # AEM SDK ZIP or JAR
    #dist_file: 'aem/home/lib/{aem-sdk,cq-quickstart}-*.{zip,jar}'
    # AEM License properties file
    #license_file: "aem/home/lib/license.properties"

  # AEM SDK source files
  #sdk:
    # Controls which distribution of dispatcher is unpacked (auto|unix|windows)
    #os: auto

  # JDK used to: run AEM instances, build OSGi bundles, assemble AEM packages
  java:
    # Require following versions before e.g running AEM instances
    #version_constraints: [">= 1.8, < 1.9", ">= 11, < 12", ">= 17, < 18", ">= 21, < 22", ">= 25, < 26"]

    # Pre-installed local JDK dir
    # a) keep it empty to download open source Java automatically for current OS and architecture
    # b) set it to absolute path or to env var '${JAVA_HOME}' to indicate where closed source Java like Oracle is installed
    #home_dir: ""

    # Auto-installed JDK options
    download:
      # Source URL, may use built-in variables like '${AEM_OS}'
      url: "https://github.com/adoptium/temurin21-binaries/releases/download/jdk-21.0.13%2B9/OpenJDK21U-jdk_${AEM_ARCH}_${AEM_OS}_hotspot_21.0.13_9.${AEM_ARCHIVE_EXT}"
      # Map values of built-in variables in source URL to be compatible with Adoptium Java
      #replacements:
        # Variable 'AEM_OS' (GOOS)
        #"darwin": "mac"
        # Variable 'AEM_ARCH' (GOARCH)
        #"x86_64": "x64"
        #"amd64": "x64"
        #"386": "x86-32"
        # enforce non-ARM Java as some AEM features are not working on ARM (e.g Scene7)
        #"arm64": "x64"
        #"aarch64": "x64"

  # Oak Run tool options (offline instance management)
  #oak_run:
    #download_url: "https://repo1.maven.org/maven2/org/apache/jackrabbit/oak-run/1.72.0/oak-run-1.72.0.jar"
    #store_path: "crx-quickstart/repository/segmentstore"

    # Pre-installed local JAR file
    # a) keep it empty to download it automatically
    # b) set it to an absolute path to skip downloading
    #jar_file: ""

# Content-related options
content:
  clean:
    # File patterns to be deleted
    #files_deleted:
      #- patterns:
          #- "**/.vlt"
          #- "**/.vlt*.tmp"
          #- "**/install/*.jar"
    # File patterns to be flattened
    #files_flattened:
      #- "**/_cq_design_dialog/.content.xml"
      #- "**/_cq_dialog/.content.xml"
      #- "**/_cq_htmlTag/.content.xml"
      #- "**/_cq_template/.content.xml"
    # Property patterns to be skipped, removed from cleaned file
    properties_skipped:
      - patterns: "jcr:uuid"
        excluded_paths: [ "**/home/users/*", "**/home/groups/*" ]
      - patterns: "cq:lastModified*"
        excluded_paths: [ "**/content/experience-fragments/*" ]
      - patterns: [ "dam:sha1", "dam:size" ]
        included_paths: [ "**/content/dam/*.svg/*" ]
      - patterns:
          - "jcr:lastModified*"
          - "jcr:created*"
          - "jcr:isCheckedOut"
          - "cq:lastReplicat*"
          - "cq:lastRolledout*"
          - "dam:extracted"
          - "dam:assetState"
          - "dc:modified"
          - "*_x0040_*"
          - "cq:name"
          - "cq:parentPath"
          - "dam:copiedAt"
          - "dam:parentAssetID"
          - "dam:relativePath"
    # Mixin type patterns to be skipped, removed from cleaned file
    #mixin_types_skipped:
      #- patterns:
          #- "cq:ReplicationStatus"
          #- "mix:versionable"
    # Unused namespaces to be skipped, removed from cleaned file
    #namespaces_skipped: true

# Adobe IMS, issuing access tokens for AEM as a Cloud Service instance credentials
#ims:
  #http:
    #timeout: 30s

# Adobe Cloud Manager options ('aem cloudmanager', alias 'cm')
cm:
  # Credential of an Adobe Developer Console project with the Cloud Manager API
  # a) 'oauth': OAuth Server-to-Server, with a product profile granting a Cloud Manager role (e.g. Deployment Manager to run pipelines)
  # b) 'bearer': a ready access token ('token' or 'file', with 'client_id' and 'org_id'), e.g. from 'aio login'; never renewed
  credentials:
    type: oauth
    client_id: ${AEM_CM_CLIENT_ID:-}
    client_secret: ${AEM_CM_CLIENT_SECRET:-}
    org_id: ${AEM_CM_ORG_ID:-}

  # Git credentials for 'repository publish': user name and password from 'Access Repo Info' in Cloud Manager
  # (a person's own, valid for a year, invalidated by generating a new one); when empty, git's own credential helpers answer
  git:
    username: ${AEM_CM_GIT_USERNAME:-}
    password: ${AEM_CM_GIT_PASSWORD:-}

  # Cloud Manager API
  #api:
    #entry_url: "https://cloudmanager.adobe.io/api/tenants"
    # Namespace of Adobe's link relations
    #rel_prefix: "http://ns.adobe.com/adobecloud/rel/"
    # Time limit of one request
    #timeout: 1m
    # Repeating requests that failed in passing (network errors, 5xx, 429); a start is repeated only on 429 and 503
    #retries: 3
    #retry_wait: 2s
    #retry_max_wait: 30s
    # Log requests and responses, with credentials redacted
    #debug: false

  # Adobe IMS issuing OAuth Server-to-Server tokens
  #ims:
    #endpoint: "ims-na1.adobelogin.com"
    #scopes: ["openid", "AdobeID", "read_organizations", "additional_info.projectedProductContext", "read_pc.dma_aem_ams"]

  # Link to an execution in Cloud Manager's web interface
  #ui:
    #execution_url: "https://experience.adobe.com/#/@{tenant}/cloud-manager/pipelineexecution.html/program/{program}/pipeline/{pipeline}/execution/{execution}"

  # Each of program, environment and pipeline has a 'default': its name or ID, used when a command gets no '--program', '--environment' or '--pipeline'
  program:
    default: ${AEM_CM_PROGRAM_DEFAULT:-}

  environment:
    default: ${AEM_CM_ENVIRONMENT_DEFAULT:-}
    # Awaiting an environment, e.g. after waking it
    #interval: 30s
    #timeout: 1h
    #status:
      #ready: ["ready"]
      # Statuses after which an environment does not become ready by waiting, e.g. a failed update
      #failure: ["failed", "deploy_failed", "reset_failed"]
    # Reading environment logs ('environment log download|tail')
    #log:
      # How often a followed log is read again
      #interval: 2s
      # Time limit of reading a log
      #timeout: 10m
      # Lines of the log shown before following it
      #tail_lines: 10
    # Awaiting variable changes ('variable save|delete --await'), by the status of each changed variable
    #variable:
      #status:
        #pending: ["creating", "updating", "deleting"]
        #failure: ["failed", "deleted_failed"]
        #deleted: ["deleted"]

  # Rapid Development Environments ('cm rde'), reached through the AEM Developer Console API on the environment's author host
  #rde:
    # How often an update or the release is read when the RDE names no time, and how long a change is awaited
    #interval: 5s
    #timeout: 30m
    # Longest wait between two reads an RDE may ask for ('Retry-After')
    #retry_after_max: 5s
    # How long the log of an applied update may take to appear, e.g. for a dispatcher configuration
    #update_log_wait: 90s
    # How often a followed log ('rde logs') is read
    #log_interval: 500ms
    # How long a release still running right after a restart or reset is not taken as restarted
    #restart_settle: 1m
    # Statuses of an update, so a status Adobe adds is handled by configuration; an update ending in a status none names is an error
    #update:
      #status:
        #pending: ["waiting", "processing"]
        #success: ["completed"]
        #staged: ["staged"]
        #failure: ["failed"]
    # Reasons the RDE gives when it refuses a change as another one is being applied; the command then exits with 5 (busy)
    #busy_reasons: ["Deployment in progress", "Concurrent modification"]

  pipeline:
    default: ${AEM_CM_PIPELINE_DEFAULT:-}

  cdn:
    # Address of an environment's tier ('publish' or 'preview') that purges go to, unless '--domain' names another
    #url: https://{tier}-p{program}-e{environment}.adobeaemcloud.com
    purge:
      # Purge key of the 'purge' authenticator in the project's 'cdn.yaml'; read from standard input when empty
      key: ${AEM_CM_CDN_PURGE_KEY:-}

  #execution:
    # How often a running execution is read and how long it is awaited
    #interval: 30s
    #timeout: 2h
    # When the answer to a start is lost, how much earlier than the start the running execution may be created to be taken as this run's
    #start_skew: 1m
    # How long 'execution cancel' waits for a step to run when none does yet, e.g. right after the start
    #cancel_timeout: 10m
    # Statuses judging an execution and its steps, so a status Adobe adds is handled by configuration
    #status:
      #terminal: ["FINISHED", "CANCELLED", "ERROR", "FAILED"]
      #success: ["FINISHED"]
      #cancelled: ["CANCELLED", "CANCELLING"]
    #step:
      #status:
        #waiting: ["WAITING"]
        #success: ["FINISHED"]
        #failure: ["ERROR", "FAILED", "CANCELLED", "ROLLED_BACK", "INCOMPLETE"]
        #cancelled: ["CANCELLED"]
      #log:
        # How often a followed step log is read again
        #interval: 5s
        # Time limit of reading a step log
        #timeout: 10m
        # Lines of the failed step's log shown when an execution fails (0 shows none)
        #tail_lines: 50
```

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

# Concepts

## Local vs Remote Instances

AEMC distinguishes between **local** and **remote** AEM instances:

| Type | Description | Operations |
|------|-------------|------------|
| **Local** | Instances running on developer's machine, fully managed by AEMC | Create, Start, Stop, Delete, Backup, filesystem access, JVM options, run modes |
| **Remote** | Any AEM instance accessible via HTTP (cloud, VMs, etc.) | HTTP-based operations only: packages, OSGi, repository, replication |

Commands like `instance create`, `start`, `stop`, `delete`, `backup` operate only on local instances. Commands like `package deploy`, `osgi config`, `repo node` work with any instance.

## Instance Credentials

Each instance authenticates with `credentials`, whose `type` selects the variant:

```yaml
instance:
  config:
    # User and password (HTTP Basic); the only type for local instances, as the password is also set on the instance
    local_author:
      http_url: http://127.0.0.1:4502
      credentials:
        type: basic
        user: ${AEM_AUTHOR_USER:-admin}
        password: ${AEM_AUTHOR_PASSWORD:-admin}

    # AEM as a Cloud Service with a technical account, e.g. on CI;
    # the JSON from the AEM Developer Console (OAuth Server-to-Server or legacy JWT), as a file path or as content
    cloud_author:
      http_url: https://author-p123-e456.adobeaemcloud.com
      credentials:
        type: ims
        file: ${AEM_CLOUD_CREDENTIALS_FILE:-}
        json: ${AEM_CLOUD_CREDENTIALS_JSON:-}

    # AEM as a Cloud Service with your own permissions, e.g. on a laptop;
    # a Local Development Token from the AEM Developer Console (its JSON or the token itself), valid for 24 hours
    cloud_author_dev:
      http_url: https://author-p123-e456.adobeaemcloud.com
      credentials:
        type: bearer
        file: ${AEM_CLOUD_TOKEN_FILE:-}
        token: ${AEM_CLOUD_TOKEN:-}
```

Exactly one of `file` and `json` (or `file` and `token`) is set; the other stays empty. Keep secrets out of the config file: it only references environment variables, set e.g. in `.env` or as CI variables. The `credentials` block itself stays in the config file; environment variables fill its values but cannot add it.

- `ims` tokens are obtained from Adobe IMS once per run and renewed when AEM rejects them.
- A `bearer` token is never renewed: when it expires, AEM Compose says so; get a new one in the AEM Developer Console.
- With `ims` or `bearer`, TLS is always verified, regardless of `instance.http.ignore_ssl_errors`.
- AEM as a Cloud Service is recognized by its Adobe-managed host (`author-p…-e….adobeaemcloud.com`), or by `ims` or `bearer` credentials, e.g. for a publish behind a custom domain. It has no OSGi Web Console (`/system/console`), so OSGi commands report that, and instance checks are limited to reachability and the health probe (`/system/probes/health`), which author and publish both serve.
- The top-level `user` and `password` of an instance still work as `basic` credentials until the next major version; setting them together with `credentials` is an error.

Getting an `ims` credential for an environment:

1. In Cloud Manager, open the **Developer Console** of the environment, tab **Integrations**, and create a technical account. This works only while the environment runs, not while it is hibernated.
2. Download its JSON and point `AEM_CLOUD_CREDENTIALS_FILE` at it (or put its content into `AEM_CLOUD_CREDENTIALS_JSON`, e.g. as a CI secret).
3. Grant it write access, otherwise it sees no packages and cannot install any: in the [Adobe Admin Console](https://adminconsole.adobe.com), add the technical account (`…@techacct.adobe.com`) to the "AEM Administrators" product profile of the environment. AEM syncs the group within about 5 minutes; a group in AEM itself works too.
4. Check it: `aem package list` on the instance lists packages.

## AEM as a Cloud Service Hibernation

Sandbox environments hibernate when unused. AEM Compose puts them to sleep and wakes them, acting once per environment for the selected instances:

```shell
aem instance hibernate --await
aem instance dehibernate --await                # waits for the whole release, then for the instances
aem instance dehibernate --await --until author # waits for the author only (about 5 minutes instead of 11)
```

`aem instance list` shows the state of each cloud instance's tier (`running`, `starting`, `degraded`, `hibernated`) among its attributes.

A hibernated environment answers every request with Adobe's hibernation page, so a command on it fails with a message saying how to wake it. With `instance.cloud.dehibernate.auto: true`, AEM Compose wakes the environment itself and repeats the request.

This is experimental: Adobe offers no public API for hibernation, so AEM Compose uses the AEM Developer Console API on the author host, as the AEM Developer Console does. When Adobe moves it, set `instance.cloud.devconsole.path` to the new base path. The environment is found from the Adobe-managed host of an instance, so it is unknown for an instance behind a custom domain.

## Cloud Manager

`aem cloudmanager` (alias `cm`) reads programs, environments and pipelines of [Adobe Cloud Manager](https://developer.adobe.com/experience-cloud/cloud-manager/reference/api/), runs pipelines, awaits, advances and cancels their executions and reports them, e.g. to deploy from any CI and continue once the release is out.

- **One-click deployment:** one command starts a pipeline on the branch of the CI job and follows it to the end, with exit codes a job can act on and a link to the execution in Cloud Manager.
- **Safe to retry:** a retried job picks up the execution its first attempt started, and a start is never sent twice, also when its answer was lost ([details](#running-pipelines-from-ci)).
- **Resilient:** Cloud Manager maintenance, rate limits and outages are waited out; errors that will not pass end the wait at once.
- **Branch deployments without a mess:** the branch the build takes is checked, and the pipeline is pointed back at its previous branch, never over someone else's change.
- **Await exactly what you need:** the end of an execution, an approval, a step on an environment or an AMS deploy command, within a time limit.
- **Code to Cloud Manager git in one command:** `pipeline run --publish` pushes the project, or a folder of a monorepo, as one commit naming its source, to the branch the pipeline builds, and deploys exactly that commit ([details](#publishing-code-to-cloud-manager-git)).
- **Releases decided from CI:** approvals, managed and paused deployments are advanced or cancelled by a command that is safe to repeat; a quality gate is overridden only when asked.
- **Variables as code:** environment and pipeline variables are kept in a file in the repository and saved from CI, sending only what changed, so an environment is not updated for nothing ([details](#variables)).
- **CDN cache purged after a release:** pages, surrogate keys or everything, on an environment's publish or preview tier or a custom domain ([details](#cdn-purge)).
- **Why it failed, in the job log:** the end of the failed step's log is shown, and a Markdown summary and a JUnit report put steps and quality-gate metrics into the CI's own views.
- **Environment logs at hand:** the logs of author, publish, dispatcher and CDN are listed, downloaded complete up to now, and followed live across midnight ([details](#environment-logs)).
- **Rapid Development Environments in seconds:** packages, bundles, configurations, content, dispatcher and frontend installed and awaited, with the update's log and the same exit codes ([details](#rapid-development-environments)).
- **Survives Adobe's changes:** statuses, states and API paths are configuration, so a value Adobe adds is handled without a new release, and never taken as success meanwhile.
- **One binary:** the same command on Linux, macOS and Windows, in GitHub Actions, GitLab CI or locally, instead of scripts around `curl` and `jq`.

A release to production from CI in one command: a run someone else left on the pipeline is cancelled, the production approval is advanced as soon as it waits, and the same summary goes to the CI job.

<img src="docs/demo/cloudmanager/release.gif" alt="A release to production in one command: the busy pipeline is freed, the production approval is advanced automatically and a summary of the steps is printed"/>

When a build fails, the job log already says why, and the exit code tells CI what happened.

<img src="docs/demo/cloudmanager/failure.gif" alt="A failed build: the end of the build log with the compilation error is shown and the command exits with 2"/>

### Compared with Adobe's tools

Adobe offers the [`aio` CLI](https://github.com/adobe/aio-cli) with the [Cloud Manager](https://github.com/adobe/aio-cli-plugin-cloudmanager) and [RDE](https://github.com/adobe/aio-cli-plugin-aem-rde) plugins, and GitHub Actions that start an execution or change a pipeline's branch. They map the API one call per command; AEM Compose is built around delivering a release from CI:

| | AEM Compose | Adobe's `aio` plugins |
|---|---|---|
| Start a pipeline and follow it to the end, an approval or a step | one command, `--await --until …` | start only; polling is up to the CI script |
| Outcome for CI | exit codes 0 ok, 2 failed, 3 cancelled, 4 timeout, 5 busy | error categories, not the deployment's outcome |
| A retried job | follows the execution its first attempt started; a lost start is never sent twice | starts again or fails as busy |
| Deploying a branch | the ref the build took is checked, the previous one restored | the pipeline's branch is changed for good |
| Variables | a file in the repository, only changes sent, awaited until applied | flags or a file, sent as given, not awaited |
| CI views | the failed step's log in the job, Markdown summary, JUnit report | none |
| Also covered | code published to Cloud Manager git, CDN purge, environment wake-up, local and on-premise AEM | pipeline settings, IP allowlists, content flows, RDE snapshots and inspection |
| Setup | one binary, one config file, credentials from environment variables | Node.js, `aio` and plugins, configuration stored per machine |

Both use the same Cloud Manager API and credentials, so they can be used side by side.

For example:

```shell
aem cm program list
aem cm pipeline run --pipeline "Dev Deploy" --ref release/1.2 --await
aem cm execution await --pipeline "Prod Deploy" --current --until step=approval:prod
aem cm execution advance --pipeline "Prod Deploy" --current --step approval:prod
aem cm execution step log --pipeline "Prod Deploy" --current --step deploy:prod --follow
aem cm environment await --environment acme-stage
aem cm environment variable save --environment acme-dev --input-file variables/dev.yml --await
aem cm environment log tail --environment acme-dev --service publish --name aemerror
aem cm pipeline run --pipeline "Dev Deploy" --publish --await
```

Programs, environments and pipelines are named by name or ID, with `--program`, `--environment` and `--pipeline` or by `default` in the config file (all options: [configuration](#configuration)):

```yaml
cm:
  credentials:
    type: oauth
    client_id: ${AEM_CM_CLIENT_ID:-}
    client_secret: ${AEM_CM_CLIENT_SECRET:-}
    org_id: ${AEM_CM_ORG_ID:-}
  program:
    default: ${AEM_CM_PROGRAM_DEFAULT:-}
  pipeline:
    default: ${AEM_CM_PIPELINE_DEFAULT:-}
```

- `oauth` is an OAuth Server-to-Server credential, see [getting a credential](#getting-a-cloud-manager-credential). `bearer` takes a ready access token instead (`token` or `file`, with `client_id` and `org_id`), e.g. from `aio login`, acting with your own roles; it is never renewed. As with instance credentials, the `credentials` block stays in the config file and only references environment variables. Without a config file, as in a CI job outside an AEM Compose project, `AEM_CM_CLIENT_ID`, `AEM_CM_CLIENT_SECRET` and `AEM_CM_ORG_ID` alone make an `oauth` credential.
- `--until` says what `--await` and `execution await` wait for: `finished` (the default), `waiting` (any step awaits a decision, such as an approval), `step=<action>[:<environmentType>]` (that step awaits a decision, or has already passed it), `step-finished=<action>[:<environmentType>]`, or `deploy-command=<type>:<instance>` (an AMS deploy command has passed, e.g. `detach:dispatcher1`).
- Exit codes tell outcomes apart: 0 ok, 1 error, 2 failed, 3 cancelled, 4 timeout, 5 busy. The output field `status` holds the same (`ok`, `error`, `failed`, …), and `url` links the execution in Cloud Manager.
- Environment variables override any key, e.g. `AEM_CM_PIPELINE_DEFAULT` for `cm.pipeline.default` (see [configuration precedence](#configuration-precedence)).
- Statuses are judged by `cm.execution.status.*` and `cm.execution.step.status.*`, so a status Adobe adds is handled by configuration; an unknown one is logged once.

### Getting a Cloud Manager credential

1. In the [Adobe Developer Console](https://developer.adobe.com/console), open or create a project in the organization of the program, choose **Add API**, then **Cloud Manager** with **OAuth Server-to-Server**.
2. Select the product profile **Cloud Manager - Deployment Manager Role** and save. Cloud Manager takes roles from these product profiles, so nothing is set in Cloud Manager itself.
3. Copy **Client ID**, **Client secret** and **Organization ID** from the credential's page to `AEM_CM_CLIENT_ID`, `AEM_CM_CLIENT_SECRET` and `AEM_CM_ORG_ID`: into `.env` locally, into secrets in CI.
4. Check it: `aem cm program list` shows the programs.

Deployment Manager is enough for every command but `rde reset`; give no more, as the credential lives in CI. Cloud Manager allows:

| Commands | Roles |
|---|---|
| `pipeline run`, `execution advance`, `execution cancel` | Deployment Manager, Business Owner, Program Manager |
| `pipeline cache-delete` | Deployment Manager |
| `execution step log`, the log tail of a failed step, `environment log list\|download\|tail` | Deployment Manager, Developer |
| `environment variable save\|delete`, `pipeline variable save\|delete` | Deployment Manager |
| `rde reset` (a reset through Cloud Manager; with `--keep-mutable-content` or `--force` it goes through the RDE and needs no role) | Developer |

`aem cm rde` works on the AEM instance of the RDE too, which takes access from the Admin Console, not from Cloud Manager roles:

1. In the [Admin Console](https://adminconsole.adobe.com), open **Products**, **Adobe Experience Manager as a Cloud Service**, the RDE's author instance (`<program name>-<environment name>-author`), the product profile **AEM Users - author - Program … - Environment …**, the tab **API credentials**, and add the credential (listed by its project's name). The profile's access to AEM is all the commands need; AEM Administrators is not needed.
2. For `logs`, allowlist the credential's client ID on the RDE with a configuration of kind `API` (a 403 "IMS Client ID not allowlisted" tells it is missing), installed by `aem cm rde install config`:

   ```yaml
   # config/api.yaml
   kind: "API"
   version: "1"
   metadata:
     envTypes: ["rde"]
   data:
     allowedClientIDs:
       author:
         - "<client ID>"
   ```

A 403 from Cloud Manager means the credential has no product profile with a role the command needs. Tokens from the AEM Developer Console (instance technical accounts, Local Development Tokens) are not accepted by Cloud Manager.

### Variables

`environment variable` and `pipeline variable` list, save and delete the variables Cloud Manager passes to an environment's services or a pipeline's steps. Many are saved at once from a file:

```yaml
# variables/dev.yml
- name: API_HOST
  value: api.dev.example.com
  service: publish   # author, publish or preview; omitted: every service
- name: SEARCH_ENABLED
  value: "true"
```

```shell
aem cm environment variable save --environment acme-dev --input-file variables/dev.yml --await
printenv API_TOKEN | aem cm environment variable save --environment acme-dev --name API_TOKEN --secret
aem cm pipeline variable save --name MAVEN_OPTS --value -Xmx2g
aem cm environment variable delete --environment acme-dev --name API_HOST --service publish --yes
```

- `save` reads the variables first and sends only new and changed values, in one request: each request updates an environment, so nothing differing means nothing sent and `changed: false`.
- A variable is a name on a service (an environment's author, publish or preview; a pipeline's step, `build` when none is given), so one name may hold a value per service.
- Cloud Manager never returns a secret's value, so an existing secret is kept and logged as not compared; `--force` overwrites it. A secret value is never a flag, which would stay in shell history and process lists: it is typed without echo in a terminal, piped in, or given in `--input-*`.
- Cloud Manager changes no type: a plain variable turning secret, or back, is refused until it is deleted. A refused or invalid variable stops the whole batch, so nothing is half saved.
- An environment must be ready to take a change: a hibernated one is refused with how to wake it, a busy one exits with 5 (busy) for a retry. Each change updates the environment, which takes a few minutes. `--await` waits until every change is applied, judged by `cm.environment.variable.status.*`; a failed change, or an environment whose update failed (`cm.environment.status.failure`, also ending `environment await`), exits with 2.
- `delete` skips an absent variable, so it is safe to repeat. A deleted secret cannot be restored, so `delete` asks in a terminal and, elsewhere, refuses without `--yes`, as `gh`, Terraform's `-auto-approve` and the Azure CLI do: a job file that deletes says so explicitly.
- The debug log of Cloud Manager requests hides secret values.

### CDN purge

`cdn purge` removes pages from the cache of Adobe's CDN in front of an environment, e.g. right after a release or a content import, instead of waiting for them to expire:

```shell
aem cm cdn purge --environment acme-prod --path /content/site/en.html --path /content/site/de.html
aem cm cdn purge --environment acme-prod --surrogate-key product-42 --soft
aem cm cdn purge --environment acme-prod --domain www.example.com --all --yes
```

The purge key comes from the project's `config/cdn.yaml`, deployed by a config pipeline; its value is a secret environment variable, saved with `environment variable save --secret`:

```yaml
kind: "CDN"
version: "1"
metadata:
  envTypes: ["dev", "stage", "prod"]
data:
  authentication:
    authenticators:
      - name: purge-auth
        type: purge
        purgeKey1: ${{CDN_PURGE_KEY}}
    rules:
      - name: purge-auth-rule
        when: { reqProperty: tier, equals: "publish" }
        action:
          type: authenticate
          authenticator: purge-auth
```

- The key is `cm.cdn.purge.key` (`AEM_CM_CDN_PURGE_KEY`), or read from standard input, hidden in a terminal; it never is a flag and is hidden in the debug log.
- Purges go to the environment's publish tier (`--tier preview` for preview, `--domain` for a custom domain), built from `cm.cdn.url`.
- A path is purged by its own request; surrogate keys go together in one. `--soft` marks the content stale instead of removing it, so the CDN still serves it while fetching a fresh copy. Purging everything empties the cache at once and loads the origin with every next request, so `--all` asks in a terminal and elsewhere refuses without `--yes`.
- A new or changed `cdn.yaml` takes a few minutes to reach the CDN after its config pipeline finishes; purges sent meanwhile are refused with 401.
- A refused purge (401 or 403) exits with 1 and says what to check: the key, and whether `cdn.yaml` has a purge rule for the tier or domain. Rate limits and outages are retried.

### Environment logs

`environment log` lists, downloads and follows the logs Cloud Manager keeps of an environment for the last seven days (UTC): `aemerror`, `aemaccess`, `aemrequest` and `cdn` of `author`, `publish` and `preview_publish`, and `httpderror`, `httpdaccess` and `aemdispatcher` of `dispatcher` and `preview_dispatcher`. `environment read` shows which ones an environment keeps.

```shell
aem cm environment log list --environment acme-dev --service publish --days 3
aem cm environment log download --environment acme-dev --service publish --name aemerror --file publish-error.log
aem cm environment log download --environment acme-dev --service dispatcher --name httpdaccess --date 2026-12-14 > access.log
aem cm environment log tail --environment acme-dev --service publish --name aemerror --lines 50
```

- `download` writes the newest day, the day of `--date`, or the last `--days` one after another, oldest first. The newest day is read as it is being written, so it is complete up to now; Cloud Manager's compressed copy lags it by about half an hour.
- `tail` shows the last lines (`--lines`, `cm.environment.log.tail_lines`) and then what is added, every `cm.environment.log.interval`, until Ctrl+C. After midnight (UTC) it goes on with the next day's log, and an expired storage address is renewed.
- The log goes to `--file`, else to the standard output, which needs the text output format.
- A day on which nothing was logged has no log at all, so a hibernated environment has none of today: the newest log is then shown with a warning naming the environment's status. `--days 1` means today and yesterday, as Cloud Manager counts it.
- Logs are read from the signed storage addresses Cloud Manager gives, without sending the credentials there; the addresses are hidden in the debug log.

### Running pipelines from CI

`pipeline run` is safe to repeat, so a CI job can simply be retried:

- When the pipeline already runs, `--if-busy fail` (the default) exits with 5. `--if-busy wait` starts once the running execution, and any started meanwhile, has ended (within `--timeout`, exit code 4 otherwise), for pipelines several jobs or people share. `--if-busy attach-own` follows the running execution only when the same credentials started it (and, with `--ref`, it builds that ref), so a retried job picks up what its first attempt started and never someone else's run. `--if-busy attach` follows any running execution.
- Starting an execution is never repeated blindly. A start Cloud Manager refuses with 503 (maintenance) or 429 is repeated, honouring `Retry-After`. When the answer to a start is lost, the running execution is read instead and taken as this run's only when these credentials started it at that moment; otherwise the command fails and says to check before running again.
- While awaiting, outages of the API (network errors, 5xx) are waited out until `--timeout`, while failures that will repeat (e.g. 403, 404, refused credentials) end the wait at once. Ctrl+C or a cancelled job (SIGTERM) ends the wait with the command to follow the execution again; the execution itself goes on.
- With `--ref` and `--await`, the branch the build step takes is checked against the requested one (exit code 2 when someone changed the pipeline at the same moment). `--ref-restore` points the pipeline back at its previous ref once the execution is over, as Cloud Manager refuses pipeline changes while one runs, so it needs `--until finished`; when the start is refused, at once; also when the job is cancelled after the execution ended. Meanwhile the pipeline keeps the ref, so a commit to the usual branch triggers no build until then. A retried job that attaches did not change the ref itself, so it knows the ref to restore only when named: `--ref-restore=main`. The ref is left as it is when someone else changed it meanwhile, when a newer execution already holds the pipeline (it restores the ref itself when run with `--ref-restore`; a warning names it), or when it cannot be told whether the start happened. When the ref cannot be restored for any other reason, the command exits with 1 (status `error`) although the execution succeeded, naming the ref the pipeline still builds.
- `--if-busy cancel` cancels the running execution of anyone else, waits until it has ended (within `--timeout`) and starts a new one. An execution the same credentials started on the requested ref is followed instead, so a retried job does not cancel its first attempt.
- `execution await --current --wait-start 10m` waits for an execution a git push triggers, then follows it.
- No single job should wait days for a person: a production release is `--until step=approval:prod` in one job, and `execution advance --step approval:prod` followed by `execution await` in a later, manual job. With `--step`, `advance` and `cancel` check which step waits and report a step already decided as unchanged, so they are safe to repeat; a lost answer is told by reading the execution again. A quality gate or a deployment runs before it waits, so `advance` on such a running step refuses instead of guessing. `cancel` without `--step` waits for a step to run when none does yet, e.g. right after the start (`cm.execution.cancel_timeout`). `--auto-advance approval,managed` advances the named steps while awaiting, for pipelines whose releases CI decides. A failed quality gate is overridden only with `--override-metrics`.
- When an execution fails, the end of the failed step's log is shown (`cm.execution.step.log.tail_lines`). `execution summary --file "$GITHUB_STEP_SUMMARY"` appends a Markdown summary of steps and quality-gate metrics, and `execution report --file cloudmanager-junit.xml` a JUnit report for the CI's test view. Logs are read from the signed addresses Cloud Manager gives, without sending the credentials there; the addresses are hidden in the debug log, and an expired one is renewed while following.
- Changing the ref and starting are two API calls, so run one deployment per pipeline at a time with the CI's own concurrency control:

```yaml
# .github/workflows/deploy-dev.yml
name: Deploy to dev
on: workflow_dispatch
concurrency:
  group: cloudmanager-dev-deploy
  cancel-in-progress: false # queue deployments; a cancelled job leaves its execution running in Cloud Manager
jobs:
  deploy:
    runs-on: ubuntu-latest
    timeout-minutes: 150 # longer than the await timeout, so AEM Compose reports the timeout itself
    env:
      AEM_CM_CLIENT_ID: ${{ secrets.AEM_CM_CLIENT_ID }}
      AEM_CM_CLIENT_SECRET: ${{ secrets.AEM_CM_CLIENT_SECRET }}
      AEM_CM_ORG_ID: ${{ secrets.AEM_CM_ORG_ID }}
      AEM_CM_PROGRAM_DEFAULT: "12345"
      AEM_CM_PIPELINE_DEFAULT: Dev Deploy
    steps:
      - uses: actions/checkout@v7.0.1
      - uses: jdx/mise-action@v5.6.0 # installs the tools pinned in mise.toml, AEM Compose among them
      - run: aem cloudmanager pipeline run --ref "${{ github.ref_name }}" --ref-restore=main --if-busy attach-own --await --timeout 2h
```

### Publishing code to Cloud Manager git

Cloud Manager builds from git. When the code lives in your own GitHub, GitLab, Bitbucket or Azure DevOps, prefer [Bring Your Own Git](https://experienceleague.adobe.com/en/docs/experience-manager-cloud-service/content/implementing/using-cloud-manager/managing-code/external-repositories): Cloud Manager reads your repository directly and nothing is pushed. Publishing is for the other cases: a git service Cloud Manager cannot reach, only part of a repository going to Adobe (e.g. the AEM folder of a monorepo), or code put together in CI.

```shell
aem cm pipeline run --pipeline "Dev Deploy" --publish --await          # publish the current directory, then deploy exactly that commit
aem cm pipeline run --pipeline "Dev Deploy" --publish=aem --await      # a folder of a monorepo
aem cm repository publish --pipeline "Dev Deploy"                      # code only, to the repository and branch the pipeline builds
aem cm repository publish --repository my-site --branch develop
```

<img src="docs/demo/cloudmanager/publish.gif" alt="One command publishes an AEM project to Cloud Manager git as one commit and deploys exactly that commit; publishing it again pushes nothing"/>

- **What is pushed:** the directory as it is on disk, without what git ignores and without `.git`. Each git checkout inside it, a nested clone even when the outer repository ignores it or a submodule, adds its own files by its own ignore rules, as plain files. After a clean checkout in CI this is exactly the committed content. The commit takes the subject, author and dates of the source commit and names it (`Source: <commit>`), so a build in Cloud Manager leads back to its code.
- **Nothing is overwritten:** each snapshot is a commit on top of the branch, whatever the branch held before, so no force push is needed. `--single-commit` replaces the branch with the snapshot alone instead, overwriting only what was there when it started (`--force-with-lease`).
- **Safe to repeat:** a snapshot the branch already holds is not pushed again, and a push refused because another job published meanwhile is repeated on the new tip. The commit on the branch is in the output field `commit`.
- **Checked deployment:** `pipeline run --publish` builds the commit it pushed, as `--commit <commit>` does after `repository publish`. An execution building that commit is followed whatever `--if-busy` says, and so is one the same credentials started before its commit is known, e.g. by an earlier attempt of a retried job; one building another commit is not attached to, and while awaiting the command exits with 2 when the build took another one, i.e. a newer push superseded it. Run one publish and deployment per branch at a time.
- **Nothing pushed onto a busy pipeline:** a running execution cannot build a snapshot not pushed yet, so when the pipeline is busy and a push is needed, `pipeline run --publish` pushes nothing and exits with 5, whatever `--if-busy fail`, `attach` or `attach-own` says; otherwise the snapshot would wait on the branch for whoever runs the pipeline next. `--if-busy wait` publishes once the running execution has ended, `--if-busy cancel` cancels it first. The pipeline is checked right before each push; one started in the seconds between the check and the push still gets the commit, which an on-commit pipeline builds later. A snapshot the branch already holds needs no push, so a retried job follows its build as above.
- **Pipelines triggered on commit** start by the push itself: the execution the push started is followed, and its commit is checked once Cloud Manager reports it. A `run` right after the push may still find the pipeline idle and start it, so a manual trigger suits pipelines fed by publishing better; to push only, use `repository publish`.
- **Credentials:** `cm.git.username` and `cm.git.password` (`AEM_CM_GIT_USERNAME`, `AEM_CM_GIT_PASSWORD`). The password comes from **Access Repo Info** in Cloud Manager, belongs to one person, expires after a year, and generating a new one invalidates the old one everywhere it is used. For CI, use a user meant for CI only, created by your organization's identity management where Adobe IDs are federated, whose login and recovery the team owns: Adobe cannot renew the git password of a user nobody can sign in as. Note the expiry in the team's calendar. The password reaches git only through the environment of the git process (`GIT_ASKPASS`), never in a URL, an argument or `.git/config`, and stored credential helpers are bypassed; without these options, git's own credential helpers answer, e.g. the macOS keychain on a developer's machine.
- **Requirements:** git on the `PATH`. Repositories of Bring Your Own Git are refused, as Cloud Manager reads them directly.

```yaml
# .github/workflows/deploy-dev.yml
name: Deploy to dev
on: workflow_dispatch
concurrency:
  group: cloudmanager-dev-deploy
  cancel-in-progress: false
jobs:
  deploy:
    runs-on: ubuntu-latest
    env:
      AEM_CM_CLIENT_ID: ${{ secrets.AEM_CM_CLIENT_ID }}
      AEM_CM_CLIENT_SECRET: ${{ secrets.AEM_CM_CLIENT_SECRET }}
      AEM_CM_ORG_ID: ${{ secrets.AEM_CM_ORG_ID }}
      AEM_CM_GIT_USERNAME: ${{ secrets.AEM_CM_GIT_USERNAME }}
      AEM_CM_GIT_PASSWORD: ${{ secrets.AEM_CM_GIT_PASSWORD }}
      AEM_CM_PROGRAM_DEFAULT: "12345"
      AEM_CM_PIPELINE_DEFAULT: Dev Deploy
    steps:
      - uses: actions/checkout@v7.0.1
        with:
          persist-credentials: false # the job's GitHub token stays out of '.git/config'; the default shallow checkout is enough
      - uses: jdx/mise-action@v5.6.0
      - run: aem cloudmanager pipeline run --publish=aem --await --timeout 2h
```

In GitLab CI, the same command runs in a job with `resource_group` in place of `concurrency`.

### Rapid Development Environments

`aem cm rde` puts code on a [Rapid Development Environment](https://experienceleague.adobe.com/en/docs/experience-manager-cloud-service/content/implementing/developing/rapid-development-environments) (RDE) in seconds, without a pipeline, as Adobe's `aio aem rde` plugin does, with the same credentials and exit codes as the other Cloud Manager commands.

```shell
aem cm rde status --environment acme-rde                                 # OSGi bundles and configurations installed, per service
aem cm rde install all/target/acme.all-1.0.0.zip                         # a content package; a .jar is a bundle, a .json an OSGi configuration
aem cm rde install dispatcher/src                                        # a dispatcher configuration or a built frontend, given as a directory
aem cm rde install core/target/acme.core-1.0.0.jar --service author      # on one service only
aem cm rde install ui.content/src/main/content/jcr_root/content/acme/en/.content.xml  # a node, put at '/content/acme/en'
aem cm rde install logo.png --path /content/dam/acme/logo.png            # a file, put at the repository path given
aem cm rde delete com.acme.core                                          # a bundle by symbolic name, or a configuration by PID
aem cm rde logs --logger debug=com.acme --duration 10m                   # follow the author's log
aem cm rde history --update 12                                           # an update with its log
aem cm rde restart
aem cm rde reset --yes                                                   # remove everything installed, content included
```

- **Awaited:** `install` and `delete` wait until the RDE has applied the change and show its log; a failed update exits with 2, a time-out with 4, and an RDE busy with another change with 5 (`--force` takes over an installation whose upload never came). Deleting what is not installed changes nothing; `delete` removes bundles and configurations, while content stays until a `reset`. A staged update, applied only after a restart, is a warning; `--restart` restarts at once.
- **Types:** content packages (`jcr_root/`), OSGi bundles (`.jar`), OSGi configurations (`.json` named after the PID), content files and content XML (`.xml`, such as `.content.xml`) lying under `jcr_root/` or given `--path`, dispatcher configurations (`conf.dispatcher.d/`), frontends (`dist/` and `package.json`) and environment configurations of the config pipeline (`.yaml` files, such as `cdn.yaml` or `api.yaml`, with `envTypes: ["rde"]`) are told from the file; `--type` names it otherwise. A directory is zipped, and an http(s) address downloaded, first.
- **Logs:** `logs` follows what the named loggers log from the moment it starts, until Ctrl+C or `--duration`. A service holds only a few log configurations: the one it adds is removed at the end, and `--replace` removes the oldest when none is free.
- **Reset** removes the code and the content and cannot be undone, so it is confirmed in a terminal, or with `--yes` elsewhere; `--keep-mutable-content` keeps the content.
- **Credentials:** the Cloud Manager credential reaches the RDE through the undocumented AEM Developer Console API on its author host (`instance.cloud.devconsole.path`), as Adobe's plugin does, so it also needs access to that AEM instance, and `logs` needs its client ID allowlisted; see [getting a credential](#getting-a-cloud-manager-credential).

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

## Instance ID Naming Convention

Each instance has a unique ID following the pattern: **`{location}_{role}[_{classifier}]`**

| Component | Required | Values | Description |
|-----------|----------|--------|-------------|
| **location** | Yes | `local`, `int`, `stg`, `prod`, or custom | Environment where instance runs |
| **role** | Yes | `author`, `publish` | AEM instance role |
| **classifier** | No | `1`, `2`, `preview`, or custom | Distinguishes multiple instances with same location and role |

> **⚠️ Important:** The `local` location prefix is **required** for local instance management commands (`aem instance create`, `start`, `stop`, `launch`, `delete`, `backup`, etc.). 
> 
> Instances with any other location (e.g., `int_`, `stg_`, `prod_`) are treated as **remote** and will be **skipped** by these commands, even if their `http_url` points to localhost.

### Example Instance IDs

| ID | Description |
|----|-------------|
| `local_author` | Local author instance (developer machine) |
| `local_publish` | Local publish instance (developer machine) |
| `int_author` | Integration environment author |
| `int_publish` | Integration environment publish |
| `int_publish_preview` | Integration publish preview instance |
| `stg_author` | Staging environment author |
| `prod_publish_1` | Production publish instance #1 |
| `prod_publish_2` | Production publish instance #2 |
| `prod_author_us` | Production author for US region |

### Using Instance IDs

Instance IDs can be used in multiple places:

**1. CLI flags:**
```shell
# Target specific instance by ID
aem package deploy --file my-package.zip --instance-id local_author

# Target by URL (ad-hoc)
aem package deploy --file my-package.zip --instance-url http://localhost:4502

# Filter by role
aem instance status --instance-author   # Only author instances
aem instance status --instance-publish  # Only publish instances
```

**2. Configuration in `aem.yml`:**
```yaml
instance:
  config:
    local_author:
      http_url: http://127.0.0.1:4502
      credentials:
        type: basic
        user: admin
        password: admin
      run_modes: [ local ]
    local_publish:
      http_url: http://127.0.0.1:4503
      credentials:
        type: basic
        user: admin
        password: admin
    int_author:
      http_url: https://author.int.example.com
      credentials:
        type: basic
        user: admin
        password: ${AEM_INT_PASSWORD}
    int_publish:
      http_url: https://publish.int.example.com
      credentials:
        type: basic
        user: admin
        password: ${AEM_INT_PASSWORD}
```

**3. Environment variables** (override config):
```shell
# Activate/deactivate specific instances
export AEM_INSTANCE_CONFIG_LOCAL_AUTHOR_ACTIVE=true
export AEM_INSTANCE_CONFIG_LOCAL_PUBLISH_ACTIVE=false
export AEM_INSTANCE_CONFIG_INT_AUTHOR_ACTIVE=true
```

# Examples

## Managing Local Instances

```shell
# Create and start local AEM instances
aem instance create
aem instance start

# Or do both in one command
aem instance launch

# Check instance status
aem instance status

# Stop instances
aem instance stop

# Delete instances (removes all data)
aem instance delete
```

### Upgrading Local Instances

After the distribution file (`vendor.quickstart.dist_file`) changes, e.g. to a newer AEM 6.5 LTS service pack, `instance upgrade` performs Adobe's [in-place upgrade](https://experienceleague.adobe.com/en/docs/experience-manager-65-lts/content/implementing/deploying/upgrading/in-place-upgrade) of the stopped local instances: it unpacks the new Quickstart JAR, boots AEM once from it until it is started, so that AEM applies the upgrade, and shuts it down. The boot takes minutes and needs the instance HTTP port free. Booting from the start script instead, as `instance start` does, applies the upgrade only partly.

```shell
aem instance stop
aem instance upgrade
aem instance start
```

If the upgrade boot fails, the instance stays outdated: `instance start` refuses it and `instance upgrade` runs again. Instances in service mode are not upgraded, as the boot would run AEM outside the service; stop the service, run the upgrade as the service user with `instance.local.service_mode` disabled, then start the service.

## Deploying Packages

```shell
# Deploy a single package
aem package deploy --file my-package.zip

# Deploy to specific instance
aem package deploy --file my-package.zip --instance-id local_author

# Deploy multiple packages
aem package deploy --file pkg1.zip --file pkg2.zip

# Deploy from URL
aem package deploy --url https://example.com/my-package.zip
```

## OSGi Configuration

```shell
# List all bundles
aem osgi bundle list

# Check specific bundle status
aem osgi bundle read --symbolic-name com.example.core

# Set OSGi configuration
aem osgi config save --pid com.example.MyService --input-string "enabled: true"
```

## Repository Operations

```shell
# Read node properties
aem repo node read --path /content/my-site

# Copy content between instances
aem content copy --filter-roots /content/my-site --instance-target-id local_publish
```

## Content Synchronization

Commands under `aem content` (alias `cnt`) keep JCR content on a running instance and in the local file system (FileVault serialization under a `jcr_root` directory) in sync.
They are the replacement for the legacy `vlt checkout` / `vlt update` / `vlt commit` workflow, and unlike VLT they need no `.vlt` metadata, checkout step or working copy.

| Command                          | Alias        | Description                                                                 |
|----------------------------------|--------------|-----------------------------------------------------------------------------|
| `content pull`                   | `pl`, `sync` | Download content from an instance and unpack it under `jcr_root` (like `vlt checkout`/`update`) |
| `content push`                   | `ps`         | Upload content from `jcr_root` (directory or single file) to instance(s) (like `vlt commit`)   |
| `content clean`                  | `cln`        | Normalize local content (remove volatile properties, `.vlt` files, etc.)    |
| `content download`               | `dl`         | Download content from an instance as a package ZIP file                     |
| `content copy`                   | `cp`         | Copy content from one instance to other instance(s)                         |

The local path passed with `--dir` / `--file` / `--path` must contain `jcr_root` (typically `ui.content/src/main/content/jcr_root/...`).
The Vault filter root is derived automatically from that path, e.g. `.../jcr_root/content/my-site` becomes `/content/my-site`.

```shell
# Pull a directory (a "checkout"/"update"); --path accepts a directory or a file
aem content pull --dir ui.content/src/main/content/jcr_root/content/my-site

# Pull and normalize the content (see 'content.clean' in the configuration)
aem content pull --dir ui.content/src/main/content/jcr_root/content/my-site --clean

# Pull and remove local content that no longer exists on the instance
aem content pull --dir ui.content/src/main/content/jcr_root/content/my-site --clean --replace

# Pull a single file from a specific instance
aem content pull --file ui.content/src/main/content/jcr_root/content/my-site/.content.xml --instance-id local_author

# Pull using explicit Vault filter roots instead of deriving them from the path
aem content pull --dir ui.content/src/main/content/jcr_root/content --filter-roots /content/my-site

# Push a directory (a "commit") to all instances
aem content push --dir ui.content/src/main/content/jcr_root/content/my-site

# Push a single file to a specific instance, normalizing it first
aem content push --file ui.content/src/main/content/jcr_root/content/my-site/.content.xml --clean --instance-id local_author

# Push overriding Vault filter mode (replace, merge or update)
aem content push --dir ui.content/src/main/content/jcr_root/content/my-site --filter-mode merge

# Clean content already present on the file system
aem content clean --dir ui.content/src/main/content/jcr_root/content/my-site

# Download content as a package ZIP
aem content download --filter-roots /content/my-site --target-file my-site.zip

# Copy content to another instance (by ID or ad-hoc URL)
aem content copy --filter-roots /content/my-site --instance-target-id local_publish
aem content copy --filter-roots /content/my-site --instance-target-url http://localhost:4503
```

Notes:

- `pull`, `download` and `copy` operate on one instance (selected with `--instance-id`, `--instance-url`, `--instance-author`, `--instance-publish`); `push` targets all selected instances.
- `--dir`, `--file` and `--path` are mutually exclusive; one of them is required for `pull`, `push` and `clean`.
- `--filter-roots` and `--filter-file` are mutually exclusive; `download` and `copy` require one of them.
- Content is only normalized when `--clean` is given; rules are configured in the `content.clean` section.

## Instance Backups

Backups allow you to save and restore the complete state of local AEM instances. 

**Format:** Backups use [Zstandard (zstd)](https://github.com/facebook/zstd) compression - optimized for excellent compression ratio with very fast decompression speed. Files are stored in `aem/home/var/backup` directory with `.aemb.tar.zst` extension.

**Automatic instance handling:** All backup commands automatically stop running instances before operation and restart them afterwards. No manual stop/start is required.

### Basic Commands

```shell
# List all available backups
aem instance backup list

# Create backup of a single instance
aem instance backup make --instance-id local_author

# Create backup with custom file path
aem instance backup make --instance-id local_author --file my-backup.aemb.tar.zst

# Restore instance from backup (instance must not exist)
aem instance backup use --instance-id local_author

# Restore from specific backup file
aem instance backup use --instance-id local_author --file my-backup.aemb.tar.zst

# Restore and delete existing instance first
aem instance backup use --instance-id local_author --delete-created
```

### Backup & Restore Cycle

Backups enable safe experimentation - break your instance, restore in 10-15 minutes:

```shell
# 1. Save current state before experimenting
aem instance backup perform

# 2. Experiment freely (install packages, change configs, break things...)
# ...

# 3. Something went wrong? Delete and restore from backup
aem instance delete --kill
aem instance backup restore
```

Use cases:
- Safe experimentation with risky configurations or packages
- Quick recovery from broken instances without full reinstall
- Testing different AEM versions or configurations
- Sharing pre-configured instances via cloud storage (S3, GCS, Azure Blob)

**Backup file naming:** `{instance}[-{name}][-{aem_version}]-{timestamp}.aemb.tar.zst`  
**Example:** `author-clean-with-prereqs-6.5.21-20260209143022.aemb.tar.zst`

The AEM version is included when the instance is running while the backup is made. The newest backup is picked by the timestamp; for a running instance only backups of its AEM version are considered.

### Named Backups

A name tells what state a backup captures, e.g. a baseline to return to:

```shell
# Make a named backup ('clean with prereqs' is stored as 'clean-with-prereqs')
aem instance backup perform --name "clean with prereqs"

# Restore the newest backup of that name
aem instance backup restore --name "clean with prereqs"
```

Without `--name`, `use` and `restore` pick the newest backup of the instance, whatever its name.

### Retention and Disk Space

Backups take several GB each, so old ones are pruned and a backup that would fill the disk is not started. Both are set in `instance.local.backup` (see [defaults](#defaults)).

- **Retention:** backups of the same instance and name form a group; `prune.keep_last` newest backups of each group are kept, so routine backups never push out a named baseline. `prune.max_size` optionally caps the total size, deleting the oldest backups first but never the newest of a group. With `prune.auto`, pruning runs right after `backup make` / `perform`, only once the new backup is complete.
- **Free space:** before stopping the instance, `backup make` / `perform` estimate the archive size (the newest backup of the instance, or else the instance directory size) and stop when less than `min_free` would remain on the disk. The default `10%` keeps the disk below the 90% at which AEM's `DiskSpaceCheck` health check turns critical. Keeping N backups needs space for N+1 while a backup is made, as old backups are deleted only after a new one succeeds.
- **Safety:** pruning touches only files in the backup directory that follow the naming above; other files there are never deleted. Leftover `tmp-*` files of interrupted backups are deleted once they are not modified for 15 minutes.

```shell
# Preview, then prune with the configured policy or flags
aem instance backup prune --dry-run
aem instance backup prune --keep-last 1 --max-size 100GB

# Make a backup despite the free space check
aem instance backup make --instance-id local_author --skip-space-check
```

## Replication agents

1. Configuring publish agent on AEM author:

    ```shell
    aem repl agent setup -A --location "author" --name "publish" --input-string "
    enabled: true
    transportUri: http://localhost:4503/bin/receive?sling:authRequestLogin=1
    transportUser: admin
    transportPassword: admin
    userId: admin
    "
    ```

2. Configuring flush agent on AEM publish:

    ```shell
    aem repl agent setup -P --location "publish" --name "flush" --input-string "
    enabled: true
    transportUri: http://localhost/dispatcher/invalidate.cache
    protocolHTTPHeaders:
    - 'CQ-Action: {action}'
    - 'CQ-Handle: {path}'
    - 'CQ-Path: {path}'
    - 'Host: flush'
    "
    ```
   If needed, update `localhost` to the value on which AEM dispatcher is available, e.g.`localhost:8080`.

## Crypto Support

AEM Compose supports managing Crypto Support for encrypting/decrypting sensitive values.

### Setup keys

To set up Crypto keys (required for encryption/decryption to work consistently across environments):

```shell
aem crypto setup --hmac-file aem/home/lib/crypto/data/hmac --master-file aem/home/lib/crypto/data/master
```

### Protect (encrypt) a value

```shell
aem crypto protect --value "secret"
```

### Unprotect (decrypt) a value

> **Note:** Unprotect is only available on AEM 6.5 LTS and AEM Cloud SDK.

```shell
aem crypto unprotect --value "{encrypted_value}"
```

## SSL by Default

AEM Compose supports *SSL by Default* feature of AEM.

This feature requires:
- certificate file in PEM format
- private key file in DER or PEM format
- password for keystore (has to be the same for each invocation of the tool)
- password for truststore (can be different for each invocation of the tool)
- hostname for HTTPS connector (used by AEM to check if the setup was successful; has to be reachable by AEM)
- port for HTTPS connector

To set up *SSL by Default*, run:

```shell
aem ssl setup \
   --instance-author
   --keystore-password password \
   --truststore-password password1 \
   --certificate-file localhost.crt \
   --private-key-file localhostprivate.key \
   --https-hostname localhost \
   --https-port 8443

aem ssl setup \
   --instance-publish
   --keystore-password password \
   --truststore-password password1 \
   --certificate-file localhost.crt \
   --private-key-file localhostprivate.key \
   --https-hostname localhost \
   --https-port 9443
```

Above example uses the self-signed certificate created as per the AEM docs.

See the reference documentation: [AEM 6.5 > Administering Guide > SSL by Default](https://experienceleague.adobe.com/docs/experience-manager-65/administering/security/ssl-by-default.html?lang=en)

For local environment remember to set different port numbers for author and publish instances.

## Global Trust Store

AEM Compose supports managing the trust store of AEM instances.

This feature supports:

- creation of the general trust store if it does not exist
    ```shell
    aem gts create --password PASSWORD_HERE -A
    ```

- getting the general trust store status
    ```shell
    aem gts status -A
    ```

- adding a certificate to the general trust store
    ```shell
    aem gts certificate add --path <path> -A
    ```
  
This command will add a certificate to the general trust store only if not exists in trust store and will return the alias of the certificate.
Command `certificate add` supports certificates in PEM and DER formats.

- reading a certificate from the general trust store (by alias)
    ```shell
    aem gts certificate read --alias <alias> -A
    ```

- removing a certificate from the general trust store (by alias)
    ```shell
    aem gts certificate remove --alias <alias> -A
    ```


# Troubleshooting

## Migration from Gradle plugins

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

## Exception while unpacking dispatcher on Linux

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

# Contributing

Issues reported or pull requests created will be very appreciated.

1. Fork plugin source code using a dedicated GitHub button.
2. See [development guide](DEVELOPMENT.md)
3. Do code changes on a feature branch created from *main* branch.
4. Create a pull request with a base of *main* branch.

# Authors

- Creator, owner, and maintainer: [Krystian Panek](mailto:krystian.panek@vml.com)
- Consultancy: [Tomasz Sobczyk](mailto:tomasz.sobczyk@vml.com), [Maciej Majchrzak](mailto:maciej.majchrzak@vml.com)
- Contributors: [&lt;see all&gt;](https://github.com/wttech/aemc/graphs/contributors)

# License

**AEM Compose** is licensed under the [Apache License, Version 2.0 (the "License")](https://www.apache.org/licenses/LICENSE-2.0.txt)
