# Cloud Manager

How to deliver to AEM as a Cloud Service with `aem cloudmanager` (alias `cm`). What it offers at a glance, and how it compares with Adobe's tools, is in the [README](../README.md#cloud-manager).

## Getting started

Get a [credential](#getting-a-cloud-manager-credential), put its values in `AEM_CM_CLIENT_ID`, `AEM_CM_CLIENT_SECRET` and `AEM_CM_ORG_ID` (`.env` locally, secrets in CI), then:

```shell
# Check the access
aem cm program list

# Deploy a branch and await the end
aem cm pipeline run --pipeline "Dev Deploy" --ref release/1.2 --await

# Release: stop at the production approval, approve it later, e.g. in a manual CI job
aem cm pipeline run --pipeline "Prod Deploy" --await --until step=approval:prod
aem cm execution advance --pipeline "Prod Deploy" --current --step approval:prod

# Save variables kept in the repository, follow a log
aem cm environment variable save --environment acme-dev --input-file variables/dev.yml --await
aem cm environment log tail --environment acme-dev --service publish --name aemerror
```

Programs, environments and pipelines are named by name or ID. Defaults spare the flags; like every option, they can come from environment variables, e.g. `AEM_CM_PIPELINE_DEFAULT` (all options: [configuration](configuration.md)):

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

Without a config file, as in a CI job outside an AEM Compose project, the three credential variables alone are enough. `type: bearer` takes a ready access token instead (`token` or `file`, with `client_id` and `org_id`), e.g. from `aio login`, acting with your own roles; it is never renewed.

Exit codes, also in the output field `status`, with `url` linking the execution in Cloud Manager:

| Code | Status | Meaning |
|---|---|---|
| 0 | `ok` | done |
| 1 | `error` | the command could not do its job, e.g. a refused credential |
| 2 | `failed` | the execution or a step failed |
| 3 | `cancelled` | the execution was cancelled |
| 4 | `timeout` | not done within `--timeout` |
| 5 | `busy` | the pipeline or environment is busy with something else |

What `--await` and `execution await` wait for (`--until`):

| `--until` | Waits until |
|---|---|
| `finished` (default) | the execution has ended |
| `waiting` | any step awaits a decision, such as an approval |
| `step=<action>[:<environmentType>]` | that step awaits a decision, or has already passed it |
| `step-finished=<action>[:<environmentType>]` | that step has finished |
| `deploy-command=<type>:<instance>` | an AMS deploy command has passed, e.g. `detach:dispatcher1` |

## Getting a Cloud Manager credential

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

## Running pipelines from CI

`pipeline run` is safe to repeat, so a CI job can simply be retried:

- When the pipeline already runs, `--if-busy fail` (the default) exits with 5. `--if-busy wait` starts once the running execution, and any started meanwhile, has ended (within `--timeout`, exit code 4 otherwise), for pipelines several jobs or people share. `--if-busy attach-own` follows the running execution only when the same credentials started it (and, with `--ref`, it builds that ref), so a retried job picks up what its first attempt started and never someone else's run. `--if-busy attach` follows any running execution.
- Starting an execution is never repeated blindly. A start Cloud Manager refuses with 503 (maintenance) or 429 is repeated, honouring `Retry-After`. When the answer to a start is lost, the running execution is read instead and taken as this run's only when these credentials started it at that moment; otherwise the command fails and says to check before running again.
- While awaiting, outages of the API (network errors, 5xx) are waited out until `--timeout`, while failures that will repeat (e.g. 403, 404, refused credentials) end the wait at once. Ctrl+C or a cancelled job (SIGTERM) ends the wait with the command to follow the execution again; the execution itself goes on.
- With `--ref` and `--await`, the branch the build step takes is checked against the requested one (exit code 2 when someone changed the pipeline at the same moment). `--ref-restore` points the pipeline back at its previous ref once the execution is over, as Cloud Manager refuses pipeline changes while one runs, so it needs `--until finished`; when the start is refused, at once; also when the job is cancelled after the execution ended. Meanwhile the pipeline keeps the ref, so a commit to the usual branch triggers no build until then. A retried job that attaches did not change the ref itself, so it knows the ref to restore only when named: `--ref-restore=main`. The ref is left as it is when someone else changed it meanwhile, when a newer execution already holds the pipeline (it restores the ref itself when run with `--ref-restore`; a warning names it), or when it cannot be told whether the start happened. When the ref cannot be restored for any other reason, the command exits with 1 (status `error`) although the execution succeeded, naming the ref the pipeline still builds.
- `--if-busy cancel` cancels the running execution of anyone else, waits until it has ended (within `--timeout`) and starts a new one. An execution the same credentials started on the requested ref is followed instead, so a retried job does not cancel its first attempt.
- `--mode emergency` starts a production pipeline in Adobe's emergency mode: the security and performance tests are skipped (the stage tests of a stage-only or production-only pipeline), approvals still wait. It exists only in Cloud Manager for Adobe Managed Services, where Adobe's Customer Success Engineer enables it per program; an AEM as a Cloud Service program refuses the start with 400. A running execution in another mode is never followed or taken over, and `--publish` to a pipeline every push starts is refused before anything is pushed, as the push would start it in Cloud Manager's own mode. The output field `execution.mode` tells the mode an execution runs in.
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

## Publishing code to Cloud Manager git

Cloud Manager builds from git. When the code lives in your own GitHub, GitLab, Bitbucket or Azure DevOps, prefer [Bring Your Own Git](https://experienceleague.adobe.com/en/docs/experience-manager-cloud-service/content/implementing/using-cloud-manager/managing-code/external-repositories): Cloud Manager reads your repository directly and nothing is pushed. Publishing is for the other cases: a git service Cloud Manager cannot reach, only part of a repository going to Adobe (e.g. the AEM folder of a monorepo), or code put together in CI.

```shell
aem cm pipeline run --pipeline "Dev Deploy" --publish --await          # publish the current directory, then deploy exactly that commit
aem cm pipeline run --pipeline "Dev Deploy" --publish=aem --await      # a folder of a monorepo
aem cm repository publish --pipeline "Dev Deploy"                      # code only, to the repository and branch the pipeline builds
aem cm repository publish --repository my-site --branch develop
```

<img src="demo/cloudmanager/publish.gif" alt="One command publishes an AEM project to Cloud Manager git as one commit and deploys exactly that commit; publishing it again pushes nothing"/>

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

## Variables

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

## CDN purge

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

## Environment logs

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

## Rapid Development Environments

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
