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

- Handled in: `RefGuard` (`pkg/cm/ref_guard.go`) restores a ref only after the execution ends.
- Tests: `TestCloudManagerRefGuardNotRestoredWhileRunning`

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

## Cloud Manager git

### `cm-git-refused-credential`

When the server refuses a password, git erases it from the credential helper that supplied it and then reports only that it cannot read a user name or password.

- Handled in: `remoteError` (`pkg/cm/publish.go`) tells every such message as refused access, and credentials given to aemc replace git's credential helpers.
- Tests: `TestPublishTellsRefusedAccess`, `TestRemoteCredentials`

## AEM Developer Console API

### `devconsole-path`

The API is undocumented and its base path names an expiry date that has passed while the path still works.

- Handled in: the default of `instance.cloud.devconsole.path` (`pkg/cfg/defaults.go`), so a changed path needs no release.
- Tests: `TestCloudAuthorHibernationPage`

### `devconsole-release-state`

`releaseState` turns `running` only after every tier runs, while author and publish serve earlier; a tier state is derived from several fields, as the console does it.

- Handled in: `Tier.Phase` (`pkg/devconsole/client.go`); awaiting can stop at the tiers it needs.
- Tests: `TestTierPhase`, `TestClientStatus`, `TestReleaseHibernating`

## AEM as a Cloud Service

### `aemcs-hibernation-page`

A hibernated environment answers `200 text/html` with a small page on every path, so no status code signals hibernation.

- Handled in: `recognizeHibernation` (`pkg/http_transport.go`) recognizes the page and confirms it with the release state.
- Tests: `TestCloudAuthorHibernationPage`, `TestCloudHibernationCycle` (live)

### `aemcs-osgi-console`

The OSGi Web Console (`/system/console`) is not exposed.

- Handled in: the instance transport (`pkg/http_transport.go`) refuses such requests without sending them.
- Tests: `TestCloudAuthorOSGiConsoleRefused`
