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

One binary, written in Go, for every operating system and architecture, with nothing to install first ([releases](https://github.com/wttech/aemc/releases)).

# Table of Contents

- [Distributions](#distributions)
  - [CLI - Overview](#cli---overview)
  - [CLI - Screenshots](#cli---screenshots)
  - [CLI - AEM Project Quickstart](#cli---aem-project-quickstart)
  - [IaaC Providers](#iaac-providers)
  - [Ansible Collection](#ansible-collection)
  - [Go Scripting](#go-scripting)
- [Cloud Manager](#cloud-manager)
  - [Compared with Adobe's tools](#compared-with-adobes-tools)
- [Documentation](#documentation)
- [References](#references)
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
  - the cause of a failed install at hand: what AEM logged during that install, shown right under the error ([details](docs/configuration.md#seeing-why-a-package-install-failed))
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

Examples in the documentation run AEM Compose as `aem`: in a project run by mise it is on the `PATH` when mise is [activated](https://mise.jdx.dev/getting-started.html#activate-mise) in the shell, otherwise use `mise exec -- aem`. In a project run by Task, use `sh aemw` instead. [Choosing a task runner](docs/project.md#choosing-a-task-runner) compares the two.

To try AEM Compose without a project, there is a [Docker example](examples/docker), for experiments only.

## IaaC Providers

The tool is designed to be used in Infrastructure as a Code (IaaC) solutions such as [Terraform](https://www.terraform.io/) or [Pulumi](https://www.pulumi.com/).

See separate projects based on AEM Compose:

- [Terraform AEM Provider](https://github.com/wttech/terraform-provider-aem): higher environments, VMs and AEM instances, set up in the cloud (AWS, Azure, GCP and others)
- [Pulumi AEM Provider](https://github.com/wttech/pulumi-aem): the same with Pulumi

## Ansible Collection

The tool is designed to be used in Ansible playbooks and roles.

See a separate project based on AEM Compose: <https://github.com/wttech/aemc-ansible>, with a [Packer example](https://github.com/wttech/aemc-ansible/tree/main/examples/packer) baking an AWS EC2 image and a [local example](https://github.com/wttech/aemc-ansible/tree/main/examples/local), a sandbox for developing and testing.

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

# Cloud Manager

`aem cloudmanager` (alias `cm`) delivers to AEM as a Cloud Service through [Adobe Cloud Manager](https://developer.adobe.com/experience-cloud/cloud-manager/reference/api/), from any CI or your machine: one command runs a pipeline and follows it to the end, with an exit code CI can act on.

| You want to | AEM Compose |
|---|---|
| **Deploy from CI** | runs a pipeline on your branch, awaits it and points the pipeline back; a retried job never deploys twice ([more](docs/cloudmanager.md#running-pipelines-from-ci)) |
| **Release to production** | advances approvals and managed deployments by command, or by itself while awaiting |
| **Ship code to Adobe's git** | `--publish` pushes the project and deploys exactly that commit ([more](docs/cloudmanager.md#publishing-code-to-cloud-manager-git)) |
| **Know why it failed** | the failed step's log in the job, a Markdown summary and a JUnit report |
| **Configure environments** | variables kept as code ([more](docs/cloudmanager.md#variables)), the CDN cache purged after a release ([more](docs/cloudmanager.md#cdn-purge)) |
| **Read logs** | environment logs listed, downloaded and followed live ([more](docs/cloudmanager.md#environment-logs)) |
| **Develop on an RDE** | code and content installed in seconds ([more](docs/cloudmanager.md#rapid-development-environments)) |

Under the hood, Cloud Manager's maintenance, rate limits and outages are waited out, a status Adobe adds is handled by configuration and never taken as success, and the same binary runs on Linux, macOS and Windows.

A release to production in one command: a run someone else left on the pipeline is cancelled, the approval is advanced as soon as it waits, and a summary is printed.

<img src="docs/demo/cloudmanager/release.gif" alt="A release to production in one command: the busy pipeline is freed, the production approval is advanced automatically and a summary of the steps is printed"/>

A failed build says why in the job log, and exits with 2.

<img src="docs/demo/cloudmanager/failure.gif" alt="A failed build: the end of the build log with the compilation error is shown and the command exits with 2"/>

**[Cloud Manager guide →](docs/cloudmanager.md)** Getting started, the credential, and every command in detail.

## Compared with Adobe's tools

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

# Documentation

| Guide | What it covers |
|---|---|
| [AEM project](docs/project.md) | choosing mise or Task, problems met when setting a project up |
| [Configuration](docs/configuration.md) | the config file and its defaults, variables, overrides, settings for common needs, CI output |
| [AEM instances](docs/instances.md) | local and remote instances, instance IDs, credentials, starting and upgrading, backups, replication agents, crypto, SSL, trust store, hibernation |
| [Packages and content](docs/content.md) | packages, OSGi, repository operations, content synchronization |
| [Cloud Manager](docs/cloudmanager.md) | pipelines from CI, Cloud Manager git, variables, CDN purge, environment logs, Rapid Development Environments |
| [Upgrading](UPGRADING.md) | moving a project to a new major version |
| [Changelog](CHANGELOG.md) | changes of every release |
| [Development](DEVELOPMENT.md) | building, testing and releasing AEM Compose itself |

# References

* Blog Posts
  * [Get your AEM together with AEM Compose!](https://wttech.blog/blog/2023/get-your-aem-together-with-aem-compose/) by [Krystian Panek](mailto:krystian.panek@vml.com)
  * [Turning IDE into an AEM development powerhouse](https://wttech.blog/blog/2024/turning-ide-into-an-aem-development-powerhouse/) by [Krystian Panek](mailto:krystian.panek@vml.com) and [Dominik Przybył](mailto:dominik.przybyl@vml.com)
* Talk at AdaptTo 2024 Conference - [First-ever IaC Providers for AEM](https://adapt.to/2024/schedule/lightning-talks/first-ever-iaac-providers-for-aem) by [Krystian Panek](mailto:krystian.panek@vml.com)
* Talk at AdaptTo 2023 Conference - [Get Your AEM Together: AEM Compose, the Ultimate DevEx Tool](https://adapt.to/2023/schedule/get-your-aem-together-aem-compose-the-ultimate-devex-tool) by [Tomasz Sobczyk](mailto:tomasz.sobczyk@vml.com) & [Krystian Panek](mailto:krystian.panek@vml.com)

[![AdaptTo 2023 Video](docs/adapto-to-video.png)](https://www.youtube.com/watch?v=EH4ubsxNpbs)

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
