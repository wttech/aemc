# AEM instances

Working with AEM instances, local and remote: naming, credentials, the local instance lifecycle, backups and security.

## Local vs Remote Instances

AEMC distinguishes between **local** and **remote** AEM instances:

| Type | Description | Operations |
|------|-------------|------------|
| **Local** | Instances running on developer's machine, fully managed by AEMC | Create, Start, Stop, Delete, Backup, filesystem access, JVM options, run modes |
| **Remote** | Any AEM instance accessible via HTTP (cloud, VMs, etc.) | HTTP-based operations only: packages, OSGi, repository, replication |

Commands like `instance create`, `start`, `stop`, `delete`, `backup` operate only on local instances. Commands like `package deploy`, `osgi config`, `repo node` work with any instance.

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

Backups take several GB each, so old ones are pruned and a backup that would fill the disk is not started. Both are set in `instance.local.backup` (see [defaults](configuration.md#defaults)).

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

## AEM as a Cloud Service Hibernation

Sandbox environments hibernate when unused. AEM Compose puts them to sleep and wakes them, acting once per environment for the selected instances; repeating either while it runs is not an error:

```shell
aem instance hibernate --await
aem instance dehibernate --await                # waits for the whole release, then for the instances
aem instance dehibernate --await --until author # waits for the author only (about 5 minutes instead of 11)
```

`aem instance list` shows the state of each cloud instance's tier (`running`, `starting`, `degraded`, `hibernated`) among its attributes.

A hibernated environment answers every request with Adobe's hibernation page, so a command on it fails with a message saying how to wake it. With `instance.cloud.dehibernate.auto: true`, AEM Compose wakes the environment itself and repeats the request.

This is experimental: Adobe offers no public API for hibernation, so AEM Compose uses the AEM Developer Console API on the author host, as the AEM Developer Console does. When Adobe moves it, set `instance.cloud.devconsole.path` to the new base path. The environment is found from the Adobe-managed host of an instance, so it is unknown for an instance behind a custom domain.
