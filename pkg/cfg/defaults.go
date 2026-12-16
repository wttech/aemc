package cfg

import (
	"os"

	"github.com/spf13/viper"
	"github.com/wttech/aemc/pkg/common"
	"github.com/wttech/aemc/pkg/common/cix"
	"github.com/wttech/aemc/pkg/common/fmtx"
	"github.com/wttech/aemc/pkg/instance"
	"github.com/wttech/aemc/pkg/pkg"
	"github.com/wttech/aemc/pkg/sdk"
	"time"
)

func (c *Config) setDefaults() {
	v := viper.New()
	c.viper = v

	v.SetDefault("log.level", "info")
	v.SetDefault("log.timestamp_format", "2006-01-02 15:04:05")
	v.SetDefault("log.full_timestamp", true)

	v.SetDefault("base.lib_dir", common.LibDir)
	v.SetDefault("base.tmp_dir", common.TmpDir)
	v.SetDefault("base.tool_dir", common.VendorDir)
	v.SetDefault("base.cache_dir", common.CacheDir)

	v.SetDefault("input.format", fmtx.YML)
	v.SetDefault("input.file", common.STDIn)

	v.SetDefault("output.format", fmtx.Text)
	v.SetDefault("output.no_color", cix.ColorDisabled(os.Getenv, cix.Terminal(os.Stdout)))
	v.SetDefault("output.ci", string(cix.Auto))
	v.SetDefault("output.value", common.OutputValueAll)
	v.SetDefault("output.log.file", common.LogFile)
	v.SetDefault("output.log.mode", OutputLogConsole)
	v.SetDefault("output.query", "")

	v.SetDefault("vendor.quickstart.dist_file", common.QuickstartDistFile)
	v.SetDefault("vendor.quickstart.license_file", common.QuickstartLicenseFile)

	v.SetDefault("vendor.sdk.os", sdk.OSAuto)

	v.SetDefault("vendor.java.home_dir", "")
	v.SetDefault("vendor.java.version_constraints", []string{">= 1.8, < 1.9", ">= 11, < 12", ">= 17, < 18", ">= 21, < 22", ">= 25, < 26"})
	v.SetDefault("vendor.java.download.url", c.interpolateString("https://github.com/adoptium/temurin11-binaries/releases/download/jdk-11.0.25%2B9/OpenJDK11U-jdk_${AEM_ARCH}_${AEM_OS}_hotspot_11.0.25_9.${AEM_ARCHIVE_EXT}"))
	v.SetDefault("vendor.java.download.replacements", map[string]string{"darwin": "mac", "x86_64": "x64", "amd64": "x64", "386": "x86-32", "arm64": "x64", "aarch64": "x64"})

	v.SetDefault("vendor.oak_run.download_url", "https://repo1.maven.org/maven2/org/apache/jackrabbit/oak-run/1.72.0/oak-run-1.72.0.jar")
	v.SetDefault("vendor.oak_run.store_path", "crx-quickstart/repository/segmentstore")
	v.SetDefault("vendor.oak_run.jar_file", "")

	v.SetDefault("ims.http.timeout", time.Second*30)

	v.SetDefault("instance.processing_mode", instance.ProcessingAuto)

	v.SetDefault("instance.http.timeout", time.Minute*10)
	v.SetDefault("instance.http.debug", false)
	v.SetDefault("instance.http.disable_warn", true)
	v.SetDefault("instance.http.ignore_ssl_errors", true)

	v.SetDefault("cm.api.entry_url", "https://cloudmanager.adobe.io/api/tenants")
	v.SetDefault("cm.api.rel_prefix", "http://ns.adobe.com/adobecloud/rel/")
	v.SetDefault("cm.api.timeout", time.Minute)
	v.SetDefault("cm.api.retries", 3)
	v.SetDefault("cm.api.retry_wait", time.Second*2)
	v.SetDefault("cm.api.retry_max_wait", time.Second*30)
	v.SetDefault("cm.api.debug", false)
	v.SetDefault("cm.ims.endpoint", "ims-na1.adobelogin.com")
	v.SetDefault("cm.ims.scopes", []string{"openid", "AdobeID", "read_organizations", "additional_info.projectedProductContext", "read_pc.dma_aem_ams"})
	v.SetDefault("cm.ui.execution_url", "https://experience.adobe.com/#/@{tenant}/cloud-manager/pipelineexecution.html/program/{program}/pipeline/{pipeline}/execution/{execution}")
	v.SetDefault("cm.git.username", "")
	v.SetDefault("cm.git.password", "")
	v.SetDefault("cm.program.default", "")
	v.SetDefault("cm.environment.default", "")
	v.SetDefault("cm.environment.interval", time.Second*30)
	v.SetDefault("cm.environment.timeout", time.Hour)
	v.SetDefault("cm.environment.status.ready", []string{"ready"})
	// an environment whose update failed stays failed, with its variables pending (Adobe behavior cm-environment-update-failed)
	v.SetDefault("cm.environment.status.failure", []string{"failed", "deploy_failed", "reset_failed"})
	v.SetDefault("cm.environment.log.interval", time.Second*2)
	v.SetDefault("cm.environment.log.timeout", time.Minute*10)
	v.SetDefault("cm.environment.log.tail_lines", 10)
	v.SetDefault("cm.environment.variable.status.pending", []string{"creating", "updating", "deleting"})
	v.SetDefault("cm.environment.variable.status.failure", []string{"failed", "deleted_failed"})
	v.SetDefault("cm.environment.variable.status.deleted", []string{"deleted"})
	v.SetDefault("cm.rde.interval", time.Second*5)
	v.SetDefault("cm.rde.timeout", time.Minute*30)
	v.SetDefault("cm.rde.retry_after_max", time.Second*5)
	// the log of an applied update may appear only a while later (Adobe behavior rde-update-log-late)
	v.SetDefault("cm.rde.update_log_wait", time.Second*90)
	v.SetDefault("cm.rde.log_interval", time.Millisecond*500)
	// a release reads running for a moment after a restart (Adobe behavior rde-restart-lag)
	v.SetDefault("cm.rde.restart_settle", time.Minute)
	// an update is pending while answered with Retry-After, whatever its status (Adobe behavior rde-update-retry-after)
	v.SetDefault("cm.rde.update.status.pending", []string{"waiting", "processing"})
	v.SetDefault("cm.rde.update.status.success", []string{"completed"})
	v.SetDefault("cm.rde.update.status.staged", []string{"staged"})
	v.SetDefault("cm.rde.update.status.failure", []string{"failed"})
	v.SetDefault("cm.rde.busy_reasons", []string{"Deployment in progress", "Concurrent modification"})
	v.SetDefault("cm.pipeline.default", "")
	v.SetDefault("cm.cdn.url", "https://{tier}-p{program}-e{environment}.adobeaemcloud.com")
	v.SetDefault("cm.cdn.purge.key", "")
	v.SetDefault("cm.execution.interval", time.Second*30)
	v.SetDefault("cm.execution.timeout", time.Hour*2)
	v.SetDefault("cm.execution.start_skew", time.Minute)
	v.SetDefault("cm.execution.cancel_timeout", time.Minute*10)
	v.SetDefault("cm.execution.status.terminal", []string{"FINISHED", "CANCELLED", "ERROR", "FAILED"})
	v.SetDefault("cm.execution.status.success", []string{"FINISHED"})
	v.SetDefault("cm.execution.status.cancelled", []string{"CANCELLED", "CANCELLING"})
	v.SetDefault("cm.execution.step.status.waiting", []string{"WAITING"})
	v.SetDefault("cm.execution.step.status.success", []string{"FINISHED"})
	v.SetDefault("cm.execution.step.status.failure", []string{"ERROR", "FAILED", "CANCELLED", "ROLLED_BACK", "INCOMPLETE"})
	v.SetDefault("cm.execution.step.status.cancelled", []string{"CANCELLED"})
	v.SetDefault("cm.execution.step.log.interval", time.Second*5)
	v.SetDefault("cm.execution.step.log.timeout", time.Minute*10)
	v.SetDefault("cm.execution.step.log.tail_lines", 50)

	// the path names an expiry date that has passed and still works; Adobe may change it (Adobe behavior devconsole-path)
	v.SetDefault("instance.cloud.devconsole.path", "/adobe/experimental/devconsole-expires-20261015/devconsole")
	v.SetDefault("instance.cloud.devconsole.timeout", time.Second*30)
	v.SetDefault("instance.cloud.release.interval", time.Second*15)
	v.SetDefault("instance.cloud.release.timeout", time.Minute*30)
	// the release turns running only after every tier runs (Adobe behavior devconsole-release-state)
	v.SetDefault("instance.cloud.release.state.running", []string{"running"})
	v.SetDefault("instance.cloud.release.state.hibernated", []string{"hibernated"})
	v.SetDefault("instance.cloud.release.tier.state.running", []string{"running"})
	v.SetDefault("instance.cloud.release.tier.state.starting", []string{"starting"})
	v.SetDefault("instance.cloud.release.tier.state.stopped", []string{"stopped"})
	v.SetDefault("instance.cloud.release.tier.state.updating", []string{"updating"})
	v.SetDefault("instance.cloud.release.in_progress_reasons", []string{"AlreadyExists"})
	v.SetDefault("instance.cloud.hibernation.marker", "hibernated")
	v.SetDefault("instance.cloud.dehibernate.auto", false)

	v.SetDefault("instance.check.skip", false)
	v.SetDefault("instance.check.warmup", time.Second*1)
	v.SetDefault("instance.check.interval", time.Second*6)
	v.SetDefault("instance.check.done_threshold", 4)

	v.SetDefault("instance.check.await_started.timeout", time.Minute*30)
	v.SetDefault("instance.check.await_stopped.timeout", time.Minute*10)

	v.SetDefault("instance.check.reachable.skip", false)
	v.SetDefault("instance.check.reachable.timeout", time.Second*3)

	v.SetDefault("instance.check.bundle_stable.skip", false)
	v.SetDefault("instance.check.bundle_stable.symbolic_names_ignored", []string{})

	v.SetDefault("instance.check.event_stable.skip", false)
	v.SetDefault("instance.check.event_stable.received_max_age", time.Second*5)
	v.SetDefault("instance.check.event_stable.topics_unstable", []string{"org/osgi/framework/ServiceEvent/*", "org/osgi/framework/FrameworkEvent/*", "org/osgi/framework/BundleEvent/*"})
	v.SetDefault("instance.check.event_stable.details_ignored", []string{"*.*MBean", "org.osgi.service.component.runtime.ServiceComponentRuntime", "java.util.ResourceBundle"})

	v.SetDefault("instance.check.component_stable.skip", false)
	v.SetDefault("instance.check.component_stable.pids.include", []string{"com.day.crx.packaging.*", "org.apache.sling.installer.*"})
	v.SetDefault("instance.check.component_stable.pids.exclude", []string{"org.apache.sling.installer.hc.*", "org.apache.sling.installer.core.impl.console.*"})
	v.SetDefault("instance.check.component_stable.pids.match", map[string][]string{})

	v.SetDefault("instance.check.installer.skip", false)
	v.SetDefault("instance.check.installer.state", true)
	v.SetDefault("instance.check.installer.pause", true)

	v.SetDefault("instance.check.path_ready.timeout", time.Second*10)

	v.SetDefault("instance.check.login_page.skip", false)
	v.SetDefault("instance.check.login_page.path", "/libs/granite/core/content/login.html")
	v.SetDefault("instance.check.login_page.status_code", 200)
	v.SetDefault("instance.check.login_page.contained_text", "QUICKSTART_HOMEPAGE")
	v.SetDefault("instance.check.cloud_health.skip", false)
	v.SetDefault("instance.check.cloud_health.path", "/system/probes/health")
	v.SetDefault("instance.check.cloud_health.status_code", 200)
	v.SetDefault("instance.check.cloud_health.contained_text", `"ok":true`)

	v.SetDefault("instance.local.unpack_dir", common.VarDir+"/instance")
	v.SetDefault("instance.local.override_dir", common.DefaultDir+"/"+common.VarDirName+"/instance")
	v.SetDefault("instance.local.await_strict", true)
	v.SetDefault("instance.local.service_mode", false)
	v.SetDefault("instance.local.backup.dir", common.VarDir+"/backup")
	v.SetDefault("instance.local.backup.min_free", "")
	v.SetDefault("instance.local.backup.prune.auto", false)
	v.SetDefault("instance.local.backup.prune.keep_last", 0)
	v.SetDefault("instance.local.backup.prune.max_size", "")

	v.SetDefault("instance.status.timeout", time.Millisecond*500)

	v.SetDefault("instance.cache.enabled", true)

	v.SetDefault("instance.package.upload_optimized", true)

	v.SetDefault("instance.package.install_recursive", true)
	v.SetDefault("instance.package.install_save_threshold", 1024)
	v.SetDefault("instance.package.install_ac_handling", "")
	v.SetDefault("instance.package.install_dependency_handling", "required")
	v.SetDefault("instance.package.install_extract_only", pkg.InstallExtractOnlySnapshot)

	v.SetDefault("instance.package.install_html.enabled", false)
	v.SetDefault("instance.package.install_html.strict", true)
	v.SetDefault("instance.package.install_html.console", false)

	v.SetDefault("instance.package.install.log.enabled", true)
	v.SetDefault("instance.package.install.log.tail_lines", 2000)

	v.SetDefault("instance.package.snapshot_deploy_skipping", true)
	v.SetDefault("instance.package.snapshot_ignored", false)
	v.SetDefault("instance.package.snapshot_patterns", []string{"**/*-SNAPSHOT.zip"})

	v.SetDefault("instance.package.toggled_workflows", []string{})

	v.SetDefault("instance.repo.property_change_ignored", []string{"jcr:created", "cq:lastModified", "transportPassword"})

	v.SetDefault("instance.osgi.shutdown_delay", time.Second*3)
	v.SetDefault("instance.osgi.bundle.install.start", true)
	v.SetDefault("instance.osgi.bundle.install.start_level", 20)
	v.SetDefault("instance.osgi.bundle.install.refresh_packages", true)

	v.SetDefault("instance.osgi.bundle.snapshot_install_skipping", true)
	v.SetDefault("instance.osgi.bundle.snapshot_ignored", false)
	v.SetDefault("instance.osgi.bundle.snapshot_patterns", []string{"**/*-SNAPSHOT.jar"})

	v.SetDefault("instance.oak.index.await_not_reindexed_timeout", time.Minute*60)

	v.SetDefault("instance.ssl.setup_timeout", time.Second*30)

	v.SetDefault("instance.crypto.key_bundle_symbolic_name", "com.adobe.granite.crypto.file")
	v.SetDefault("instance.replication.bundle_symbolic_name", "com.day.cq.cq-replication")

	v.SetDefault("instance.workflow.launcher.lib_root", "/libs/settings/workflow/launcher")
	v.SetDefault("instance.workflow.launcher.config_root", "/conf/global/settings/workflow/launcher")
	v.SetDefault("instance.workflow.launcher.toggle_retry.delay", time.Second*10)
	v.SetDefault("instance.workflow.launcher.toggle_retry.timeout", time.Minute*10)

	v.SetDefault("content.clean.files_deleted", []any{
		map[string]any{
			"patterns": []string{
				"**/.vlt",
				"**/.vlt*.tmp",
				"**/install/*.jar",
			},
		},
	})
	v.SetDefault("content.clean.files_flattened", []string{
		"**/_cq_design_dialog/.content.xml",
		"**/_cq_dialog/.content.xml",
		"**/_cq_htmlTag/.content.xml",
		"**/_cq_template/.content.xml",
	})
	v.SetDefault("content.clean.properties_skipped", []any{
		map[string]any{
			"patterns":       []string{"jcr:uuid"},
			"excluded_paths": []string{"**/home/users/*", "**/home/groups/*"},
		},
		map[string]any{
			"patterns":       []string{"cq:lastModified*"},
			"excluded_paths": []string{"**/content/experience-fragments/*"},
		},
		map[string]any{
			"patterns":       []string{"dam:sha1", "dam:size"},
			"included_paths": []string{"**/content/dam/*.svg/*"},
		},
		map[string]any{
			"patterns": []string{
				"jcr:lastModified*",
				"jcr:created*",
				"jcr:isCheckedOut",
				"cq:lastReplicat*",
				"cq:lastRolledout*",
				"dam:extracted",
				"dam:assetState",
				"dc:modified",
				"*_x0040_*",
				"cq:name",
				"cq:parentPath",
				"dam:copiedAt",
				"dam:parentAssetID",
				"dam:relativePath",
			},
		},
	})

	v.SetDefault("content.clean.mixin_types_skipped", []any{
		map[string]any{
			"patterns": []string{
				"cq:ReplicationStatus",
				"mix:versionable",
			},
		},
	})
	v.SetDefault("content.clean.namespaces_skipped", true)
}
