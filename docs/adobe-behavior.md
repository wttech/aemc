# Adobe behavior

Adobe services behave in ways their documentation does not say, and code that looks needlessly careful is often what copes with them. Each entry below names one such behavior, the code that handles it and the tests that fail when that handling is removed.

- The handling code carries `Adobe behavior <id>` in a comment, so whoever is about to simplify it finds the reason.
- A behavior observed anew gets an entry, a marker and a replay test before the fix, so it does not come back.
- `TestAdobeBehaviorRegister` keeps this file and the code in step: every entry is marked in the code, every marker has an entry, and every test named here exists.

## Cloud Manager API

### `cm-paging-next`

Every page of a list has a `next` link, the last one too.

- Handled in: `GetAll` (`pkg/cm/client.go`) ends paging on `_totalNumberOfItems`, an empty page or a page read before.
- Tests: `TestCloudManagerNavigation`, `TestCloudManagerPagingEndsOnRepeatedPage`

### `cm-step-status-empty`

A step may report an empty status for a moment while it settles between two statuses.

- Handled in: `NotStarted` (`pkg/cm/await.go`) takes it as not started instead of an unknown status.
- Tests: `TestCloudManagerReportSettlingStep`

### `cm-pipeline-locked`

A pipeline cannot be changed while an execution runs, even once its build is over: `400 Cannot update pipeline`.

- Handled in: `RefGuard` (`pkg/cm/ref_guard.go`) restores a ref only after the execution ends. A newer execution started right after is the same lock: the ref is left to it, and only other failures to restore are errors.
- Tests: `TestCloudManagerRefGuardNotRestoredWhileRunning`, `TestCloudManagerRefGuardLeavesRefToNewerExecution`, `TestCloudManagerRefGuardRestoreFailureIsError`

### `cm-start-refused-idle`

A start is refused with 412, as for a pipeline running an execution, also when none runs, e.g. while the pipeline's environment is updating after a variable change (`CANNOT_START_EXECUTION_ENVIRONMENT_INVALID_STATE`, `status=UPDATING`). The reason is only in the problem's `errors[].message`.

- Handled in: `PipelineBusyError` (`pkg/cm/errors.go`) tells Cloud Manager's reason instead of the advice for a busy pipeline; `errorDetail` (`pkg/cm/client.go`) reads `errors[].message`.
- Tests: `TestCloudManagerRunStartRefusedWithoutExecution`

### `cm-execution-user`

`execution.user` of an execution started through the API is the `user_id` claim of the access token, e.g. `<id>@techacct.adobe.com`.

- Handled in: `Identity` (`pkg/cm_manager.go`) reads the claim, so a run recognizes the executions its credentials started.
- Tests: `TestCloudManagerIdentityAndURL`, `TestCloudManagerRunAttachOwn`, `TestTokenUserID`

### `cm-system-user`

An execution a push started records the trigger `ON_COMMIT` and a system user, `__CloudManagerAutoRestart__`, as `user`.

- Handled in: `Execution.StartedBy` (`pkg/cm/model.go`) names the trigger instead of a system user.
- Tests: `TestCloudManagerRunAttachOwn`

### `cm-web-address-tenant`

The web interface addresses an execution by the `imsTenantId` of the tenant a program is listed under; the program itself does not carry it.

- Handled in: `Program.IMSTenantID` (`pkg/cm/model.go`) is kept from the listing.
- Tests: `TestCloudManagerNavigation`, `TestCloudManagerIdentityAndURL`

### `cm-step-log-address`

A step log is served from a short-lived signed address outside the API.

- Handled in: `pkg/cm/model.go` and `pkg/cm/client.go` read it without the API credentials and keep the address out of logs.
- Tests: `TestClientSendsCredentialsOnlyToAPI`, `TestLogReaderHidesAddress`, `TestRedactSignedAddresses`

### `cm-build-commit`

The build step reports `commitId` and `branch` from its start; the execution itself carries neither.

- Handled in: `Execution.CommitID` and `Execution.Branch` (`pkg/cm/model.go`) read them from the build step.
- Tests: `TestCloudManagerRunCommitFollowsItsBuild`, `TestCloudManagerRefGuardMismatch`

### `cm-pending-push`

A push is remembered: a push to a branch made before a pipeline is pointed at it, or while the pipeline is busy, is built on commit as soon as the pipeline is free, also right after a manual execution of the same commit.

- Handled in: `buildsCommit` (`pkg/cm/run.go`) follows such an execution when it builds the published commit and refuses it, naming both commits, when it builds an earlier one.
- Tests: `TestCloudManagerRunCommitFollowsStartOnCommit`, `TestCloudManagerRunCommitRefusesAnotherCommit`

### `cm-pipeline-variable-service`

A pipeline variable saved without a service is listed with the service `build`.

- Handled in: `PipelineDefaultService` (`pkg/cm/variable.go`) qualifies such variables before comparing, so an unchanged file sends nothing.
- Tests: `TestCloudManagerVariablesPipelineDefaultService`

### `cm-variable-apply-lag`

Right after a variable change the environment may still be `ready` and the variable listed with its old value as settled.

- Handled in: `VariableSettings.applied` (`pkg/cm/variable.go`) waits for each changed variable to leave the pending statuses with its new value, not for the environment status.
- Tests: `TestCloudManagerVariablesAwait`

### `cm-environment-update-failed`

An environment whose update failed ends `deploy_failed` and its changed variables stay `creating`; neither changes by waiting.

- Handled in: the default of `cm.environment.status.failure` (`pkg/cfg/defaults.go`) ends every wait on the environment and its variables at once.
- Tests: `TestCloudManagerFailedEnvironmentEndsWaits`

### `cm-rde-reset-address`

A Rapid Development Environment has no link to reset it; Adobe's RDE plugin resets it with `PUT <environment>/reset`.

- Handled in: `ResetEnvironment` (`pkg/cm/api.go`) builds the address from the environment's `self` link.
- Tests: `TestCloudManagerResetRDE`

### `cm-rde-reset-lag`

Right after a reset is accepted, the environment may still read `ready` for a moment.

- Handled in: `AwaitEnvironmentChange` (`pkg/cm/environment.go`) takes `ready` only after another status was seen or `cm.rde.restart_settle` passed.
- Tests: `TestCloudManagerResetRDE`

### `cm-log-query-lists`

The templated link to an environment's logs takes one service and one name, while the API selects several only by repeated parameters (`service=author&service=publish`) and refuses a comma-separated or empty value.

- Handled in: `logQuery` (`pkg/cm/env_log.go`) puts the selected services and names into the expanded link as repeated parameters, and leaves them out to select all.
- Tests: `TestCloudManagerLogList`

### `cm-log-download-unlisted`

The download link of a day without a log still redirects, to an unsigned storage address that refuses the request.

- Handled in: `EnvironmentLogs.Download` (`pkg/cm/env_logs.go`) downloads only days the listing names and tells which days have a log.
- Tests: `TestCloudManagerLogDownloadUnlistedDate`

### `cm-log-gzip-lag`

The compressed copy of a log, which the download link leads to, lags the log being written by about half an hour.

- Handled in: `EnvironmentLogs.download` (`pkg/cm/env_logs.go`) reads the newest day from its live file instead.
- Tests: `TestCloudManagerLogDownloadNewestReadsLiveFile`

### `cm-log-live-newest`

Only the newest day of a log has a link to its live file, a storage address whose signature expires after a day; each day (UTC) is a new file.

- Handled in: `LogReader.FollowLive` (`pkg/cm/env_log_reader.go`) renews a refused address and, once the followed day is over, looks up the next day's file, reads the rest of the past day and follows the new one from its start.
- Tests: `TestLogReaderFollowLiveRenews`, `TestLogReaderFollowLiveRollover`

### `cm-log-day-without-file`

A day on which nothing was logged has no log at all, e.g. while the environment is hibernated, so the newest log may be of a past day.

- Handled in: `EnvironmentLogs.warnPastDay` (`pkg/cm/env_logs.go`) tells it with the environment status, and following still begins with the newest day.
- Tests: `TestCloudManagerLogTailOfPastDay`

### `cm-log-suffix-range`

The storage of logs ignores a suffix range (`Range: bytes=-N`) and sends the whole log, which may be tens of megabytes.

- Handled in: `LogReader.TailLive` (`pkg/cm/env_log_reader.go`) reads the length first and the end of the log by an absolute range.
- Tests: `TestLogReaderTailLive`

## Cloud Manager git

### `cm-git-refused-credential`

When the server refuses a password, git erases it from the credential helper that supplied it and then reports only that it cannot read a user name or password.

- Handled in: `remoteError` (`pkg/cm/publish.go`) tells every such message as refused access, and credentials given to aemc replace git's credential helpers.
- Tests: `TestPublishTellsRefusedAccess`, `TestRemoteCredentials`

## AEM Developer Console API

### `devconsole-path`

The API is undocumented and its base path names an expiry date that has passed while the path still works.

- Handled in: the default of `instance.cloud.devconsole.path` (`pkg/cfg/defaults.go`), so a changed path needs no release; a 404 of a path naming no resource, or a page instead of JSON, names that option (`APIError`, `pkg/devconsole/client.go`).
- Tests: `TestCloudAuthorHibernationPage`, `TestClientTellsAMovedAPI`

### `devconsole-release-state`

`releaseState` turns `running` only after every tier runs, while author and publish serve earlier; a tier state is derived from several fields, as the console does it.

- Handled in: `Tier.Phase` (`pkg/devconsole/client.go`); awaiting can stop at the tiers it needs.
- Tests: `TestTierPhase`, `TestClientStatus`, `TestReleaseHibernating`

### `devconsole-action-in-progress`

A hibernation or wake-up repeated while its job runs is refused with `ok: false` and the job's Kubernetes conflict inside the message (`HTTP-Code: 409`, `AlreadyExists`), while the release state does not show it yet.

- Handled in: `act` (`pkg/devconsole/client.go`) turns a refusal naming one of `instance.cloud.release.in_progress_reasons` into `ErrInProgress`; `CloudEnvironment.Hibernate` and `Dehibernate` (`pkg/cloud_environment.go`) take it as already on the way, so a repeated command is not an error.
- Tests: `TestClientActionInProgress`

## AEM Developer Console API of a Rapid Development Environment

### `rde-update-retry-after`

An update tells that it is still being applied only by `Retry-After` on its answer, also `Retry-After: 0`.

- Handled in: `UpdateStep` (`pkg/devconsole/rde.go`) keeps any `Retry-After`; `awaitUpdate` (`pkg/rde/rde.go`) reads the update again until it is gone, waiting at most `cm.rde.retry_after_max`.
- Tests: `TestRDEInstallAwaitsUpdate`, `TestRDEDeleteEveryMatch`

### `rde-update-log-late`

The log of an applied update may answer `404` for a while, e.g. for a dispatcher configuration or a frontend.

- Handled in: `updateLog` (`pkg/rde/rde.go`) reads it again for up to `cm.rde.update_log_wait`, then names the command that reads it later.
- Tests: `TestRDEInstallAwaitsUpdate`

### `rde-restart-lag`

Right after a restart or a reset through the RDE API, the release still reads `running`.

- Handled in: `AwaitRestarted` (`pkg/rde/rde.go`) takes `running` only after another state was seen or `cm.rde.restart_settle` passed.
- Tests: `TestRDERestartAwaitsNewRelease`

### `rde-log-limit`

A service holds only a few log configurations and refuses another one with `405 Method Not Allowed`; one left behind by an interrupted client stays.

- Handled in: `createLog` (`pkg/rde/logs.go`) lists them and removes the oldest with `--replace`; `FollowLog` removes its own also when interrupted.
- Tests: `TestRDEFollowLogReplacesOldest`

### `rde-content-path-relative`

A content file or content XML given a relative repository path (`content/acme/logo.png`), as Adobe's plugin tells it from `jcr_root`, is reported `completed` while nothing is put anywhere in the repository.

- Handled in: `absolute` (`pkg/rde/artifact.go`) makes every repository path start at the root.
- Tests: `TestPrepareContent`, `TestRDEInstallContentFile`

### `rde-runtime-allowlist`

The runtime endpoints (`/runtime/<service>/...`, among them the logs) answer `403` with the detail "IMS Client ID not allowlisted" until the credential's client ID is listed under `allowedClientIDs` in a configuration of kind `API`, deployed by the config pipeline or, on an RDE, installed as `env-config`; access to the instance alone is not enough, while the RDE endpoints (`/rde-updates`, `/rde-runtime`) answer without it.

- Handled in: `APIError` (`pkg/devconsole/client.go`) shows the detail of the problem document and tells what to deploy.
- Tests: `TestRDEFollowLogTellsAllowlist`

## AEM as a Cloud Service

### `aemcs-hibernation-page`

A hibernated environment answers `200 text/html` with a small page on every path, so no status code signals hibernation.

- Handled in: `recognizeHibernation` (`pkg/http_transport.go`) recognizes the page and confirms it with the release state.
- Tests: `TestCloudAuthorHibernationPage`, `TestCloudHibernationCycle` (live)

### `aemcs-osgi-console`

The OSGi Web Console (`/system/console`) is not exposed.

- Handled in: the instance transport (`pkg/http_transport.go`) refuses such requests without sending them.
- Tests: `TestCloudAuthorOSGiConsoleRefused`
