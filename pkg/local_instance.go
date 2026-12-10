package pkg

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/essentialkaos/go-jar"
	"github.com/magiconair/properties"
	"github.com/wttech/aemc/pkg/common"
	"github.com/wttech/aemc/pkg/common/cryptox"
	"github.com/wttech/aemc/pkg/common/execx"
	"github.com/wttech/aemc/pkg/common/filex"
	"github.com/wttech/aemc/pkg/common/netx"
	"github.com/wttech/aemc/pkg/common/pathx"
	"github.com/wttech/aemc/pkg/common/stringsx"
	"github.com/wttech/aemc/pkg/instance"

	"github.com/samber/lo"
	log "github.com/sirupsen/logrus"
	"github.com/wttech/aemc/pkg/common/osx"
)

type LocalInstance struct {
	instance *Instance

	Version    string
	JvmOpts    []string
	StartOpts  []string
	RunModes   []string
	EnvVars    []string
	SecretVars []string
	SlingProps []string
	UnpackDir  string
}

type LocalInstanceState struct {
	ID           string   `yaml:"id" json:"id"`
	URL          string   `json:"url" json:"url"`
	AemVersion   string   `yaml:"aem_version" json:"aemVersion"`
	Attributes   []string `yaml:"attributes" json:"attributes"`
	RunModes     []string `yaml:"run_modes" json:"runModes"`
	HealthChecks []string `yaml:"health_checks" json:"healthChecks"`
	Dir          string   `yaml:"dir" json:"dir"`
}

const (
	LocalInstanceScriptStart      = "start"
	LocalInstanceScriptStop       = "stop"
	LocalInstanceScriptStatus     = "status"
	LocalInstanceScriptQuickstart = "quickstart"
	LocalInstanceBackupExtension  = "aemb.tar.zst"
	LocalInstanceUser             = "admin"
	LocalInstanceWorkDirName      = common.AppId
	LocalInstanceNameCommon       = "common"
	LocalInstanceSecretsDir       = "conf/secret"
	LocalInstanceVersionDefault   = "1"
)

func (li LocalInstance) Instance() *Instance {
	return li.instance
}

func NewLocal(i *Instance) *LocalInstance {
	li := &LocalInstance{instance: i}
	li.Version = LocalInstanceVersionDefault
	li.StartOpts = []string{}
	li.RunModes = []string{}
	li.JvmOpts = []string{}
	li.EnvVars = []string{}
	li.SecretVars = []string{}
	li.SlingProps = []string{}
	return li
}

func (li LocalInstance) State() LocalInstanceState {
	if li.LocalOpts().ServiceMode {
		return LocalInstanceState{
			ID:         li.instance.ID(),
			URL:        li.instance.http.BaseURL(),
			Attributes: li.instance.Attributes(),
			AemVersion: li.instance.AemVersion(),
			Dir:        li.Dir(),
		}
	}
	return LocalInstanceState{
		ID:           li.instance.ID(),
		URL:          li.instance.http.BaseURL(),
		Attributes:   li.instance.Attributes(),
		AemVersion:   li.instance.AemVersion(),
		RunModes:     li.instance.RunModes(),
		HealthChecks: li.instance.HealthChecks(),
		Dir:          li.Dir(),
	}
}

func (li LocalInstance) LocalOpts() *LocalOpts {
	return li.instance.manager.LocalOpts
}

func (li LocalInstance) JavaManager() *JavaManager {
	return li.instance.manager.aem.VendorManager().JavaManager()
}

func (li LocalInstance) VendorManager() *VendorManager {
	return li.instance.manager.aem.VendorManager()
}

func (li LocalInstance) Name() string {
	id := li.instance.IDInfo()
	if id.Classifier != "" {
		return string(id.Role) + instance.IDDelimiter + id.Classifier
	}
	return string(id.Role)
}

func (li LocalInstance) Dir() string {
	if li.UnpackDir != "" {
		return li.UnpackDir
	}
	return pathx.Canonical(fmt.Sprintf("%s/%s", li.LocalOpts().UnpackDir, li.Name()))
}

func (li LocalInstance) WorkDir() string {
	return pathx.Canonical(fmt.Sprintf("%s/%s", li.Dir(), LocalInstanceWorkDirName))
}

func (li LocalInstance) OverrideDirs() []string {
	return lo.Map([]string{
		fmt.Sprintf("%s/%s", li.LocalOpts().OverrideDir, LocalInstanceNameCommon),
		fmt.Sprintf("%s/%s", li.LocalOpts().OverrideDir, li.Name()),
	}, func(p string, _ int) string { return pathx.Canonical(p) })
}

func (li LocalInstance) overrideDirsChecksum() (string, error) {
	return filex.ChecksumPaths(lo.Filter(li.OverrideDirs(), func(d string, _ int) bool { return pathx.Exists(d) }), []string{})
}

func (li LocalInstance) StateDir() string {
	oldDir := pathx.Canonical(fmt.Sprintf("%s/%s/lock", li.WorkDir(), common.VarDirName))
	newDir := pathx.Canonical(fmt.Sprintf("%s/%s/state", li.WorkDir(), common.VarDirName))
	if pathx.Exists(oldDir) && !pathx.Exists(newDir) {
		if err := os.Rename(oldDir, newDir); err != nil {
			log.Fatalf("%s > cannot migrate state dir from '%s' to '%s': %s", li.instance.IDColor(), oldDir, newDir, err)
		}
	}
	return newDir
}

func (li LocalInstance) QuickstartDir() string {
	return pathx.Canonical(fmt.Sprintf("%s/%s", li.Dir(), "crx-quickstart"))
}

func (li LocalInstance) ErrorLogFile() string {
	return pathx.Canonical(fmt.Sprintf("%s/logs/error.log", li.QuickstartDir()))
}

func (li LocalInstance) SlingPropsFile() string {
	return pathx.Canonical(fmt.Sprintf("%s/conf/sling.properties", li.QuickstartDir()))
}

func (li LocalInstance) QuickstartPropsFile() string {
	return pathx.Canonical(fmt.Sprintf("%s/conf/quickstart.properties", li.QuickstartDir()))
}

func (li LocalInstance) BundleDir(id int) string {
	return pathx.Canonical(fmt.Sprintf("%s/launchpad/felix/bundle%d", li.QuickstartDir(), id))
}

// crx-quickstart/launchpad/felix

func (li LocalInstance) binScriptWindows(name string) string {
	return pathx.Canonical(fmt.Sprintf("%s/bin/%s.bat", li.QuickstartDir(), name))
}

func (li LocalInstance) binScriptUnix(name string) string {
	return pathx.Canonical(fmt.Sprintf("%s/bin/%s", li.QuickstartDir(), name))
}

func (li LocalInstance) binCbpExecutable() string {
	return pathx.Canonical(fmt.Sprintf("%s/bin/%s", li.WorkDir(), instance.CbpExecutableFilename))
}

func (li LocalInstance) LicenseFile() string {
	return pathx.Canonical(li.Dir() + "/" + common.QuickstartLicenseFilename)
}

var (
	LocalInstancePasswordRegex = regexp.MustCompile("^[a-zA-Z0-9_]{5,}$")
)

func (li LocalInstance) CheckRecreationNeeded() error {
	createLock := li.createLock()
	if createLock.IsLocked() {
		state, err := createLock.State()
		if err != nil {
			return err
		}
		if !state.UpToDate {
			return fmt.Errorf("%s > outdated and need to be upgraded as distribution JAR changed from '%s' to '%s'; consider using upgrade command", li.instance.IDColor(), state.Locked.JarName, state.Current.JarName)
		}
	}
	return nil
}

func (li LocalInstance) IsUpgradeNeeded() (bool, error) {
	createLock := li.createLock()
	if createLock.IsLocked() {
		state, err := createLock.State()
		if err != nil {
			return false, err
		}
		return !state.UpToDate, nil
	}
	return false, nil
}

func (li LocalInstance) CheckPassword() error {
	if !LocalInstancePasswordRegex.MatchString(li.instance.Password()) {
		return fmt.Errorf("%s > password does not match regex '%s'", li.instance.IDColor(), LocalInstancePasswordRegex)
	}
	return nil
}

func (li LocalInstance) adapt() error {
	if err := li.adaptFiles(); err != nil {
		return err
	}
	return li.createLock().Lock()
}

func (li LocalInstance) adaptFiles() error {
	if err := li.copyCbpExecutable(); err != nil {
		return err
	}
	return li.correctFiles()
}

func (li LocalInstance) Create() error {
	log.Infof("%s > creating", li.instance.IDColor())
	if err := pathx.DeleteIfExists(li.Dir()); err != nil {
		return fmt.Errorf("%s > cannot delete its dir: %w", li.instance.IDColor(), err)
	}
	if err := pathx.Ensure(li.Dir()); err != nil {
		return fmt.Errorf("%s > cannot create its dir: %w", li.instance.IDColor(), err)
	}
	if err := li.unpackJarFile(); err != nil {
		return err
	}
	if err := li.copyLicenseFile(); err != nil {
		return err
	}
	if err := li.adapt(); err != nil {
		return err
	}
	log.Infof("%s > created", li.instance.IDColor())
	return nil
}

// Upgrade performs in-place upgrade of the AEM instance.
// See: https://experienceleague.adobe.com/en/docs/experience-manager-65/content/implementing/deploying/upgrading/in-place-upgrade
func (li LocalInstance) Upgrade() error {
	if !li.IsCreated() {
		return fmt.Errorf("%s > cannot upgrade as it is not created", li.instance.IDColor())
	}
	if li.IsRunning() {
		return fmt.Errorf("%s > cannot upgrade as it is running", li.instance.IDColor())
	}
	// The upgrade boots AEM once from this process, i.e. outside the service and as another user than the service runs it
	if li.LocalOpts().ServiceMode {
		return fmt.Errorf("%s > cannot upgrade in service mode, as the upgrade boots AEM outside the service; stop the service, run the upgrade as the service user with 'instance.local.service_mode' disabled, then start the service", li.instance.IDColor())
	}
	log.Infof("%s > upgrading", li.instance.IDColor())

	// Reset init lock to force re-initialization of sling.properties and other configs on next start.
	// This is needed because unpack overwrites sling.properties with default values from the new JAR
	if err := li.initLock().Unlock(); err != nil {
		return err
	}
	if err := li.recordInstalledBuild(); err != nil {
		return err
	}
	// Remove old bin scripts so that unpack can replace them with new versions
	if err := li.cleanupBinScripts(); err != nil {
		return err
	}
	if err := li.unpackJarFile(); err != nil {
		return err
	}
	if err := li.copyLicenseFile(); err != nil {
		return err
	}
	if err := li.adaptFiles(); err != nil {
		return err
	}
	if err := li.startUpgradeJar(); err != nil {
		return err
	}
	// Lock the new distribution only after the upgrade boot succeeded, so that after a failed one
	// the instance stays outdated: 'start' refuses it and 'upgrade' runs again instead of skipping it
	if err := li.createLock().Lock(); err != nil {
		return err
	}

	log.Infof("%s > upgraded", li.instance.IDColor())
	return nil
}

func (li LocalInstance) Import() error {
	log.Infof("%s > importing", li.instance.IDColor())

	if !pathx.Exists(li.QuickstartDir()) {
		return fmt.Errorf("%s > quickstart dir to be imported does not exist at path '%s'", li.instance.IDColor(), li.QuickstartDir())
	}

	if err := li.adapt(); err != nil {
		return err
	}

	log.Infof("%s > imported", li.instance.IDColor())

	return nil
}

func (li LocalInstance) createLock() osx.Lock[localInstanceCreateLock] {
	return osx.NewLock(fmt.Sprintf("%s/create.yml", li.StateDir()), func() (localInstanceCreateLock, error) {
		var zero localInstanceCreateLock
		jar, err := li.VendorManager().InstanceJar()
		if err != nil {
			return zero, err
		}
		return localInstanceCreateLock{JarName: filepath.Base(jar)}, nil
	})
}

type localInstanceCreateLock struct {
	JarName string `yaml:"jar_name"`
}

func (li LocalInstance) unpackJarFile() error {
	log.Infof("%s > unpacking files", li.instance.IDColor())
	jar, err := li.VendorManager().InstanceJar()
	if err != nil {
		return err
	}
	cmd, err := li.JavaManager().Command(
		"-Djava.awt.headless=true",
		"-jar", pathx.Canonical(jar), "-unpack",
	)
	if err != nil {
		return err
	}
	cmd.Dir = li.Dir()
	li.instance.manager.aem.CommandOutput(cmd)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s > cannot unpack files: %w", li.instance.IDColor(), err)
	}
	startScript := li.binScriptUnix("start")
	if !pathx.Exists(startScript) {
		return fmt.Errorf("%s > unpacking files went wrong as e.g start script does not exist '%s'", li.instance.IDColor(), startScript)
	}
	if err := li.cleanupOutdatedAppJars(); err != nil {
		return err
	}
	return nil
}

// cleanupOutdatedAppJars removes old JAR files from crx-quickstart/app after upgrade.
// When upgrading AEM, the new quickstart JAR unpacks a new app JAR but leaves the old one.
// This causes conflicts, so we keep only the newest JAR file.
func (li LocalInstance) cleanupOutdatedAppJars() error {
	appDir := filepath.Join(li.QuickstartDir(), "app")
	jarFiles, err := filepath.Glob(filepath.Join(appDir, "*.jar"))
	if err != nil {
		return fmt.Errorf("%s > error searching for JAR files in app dir: %w", li.instance.IDColor(), err)
	}
	if len(jarFiles) <= 1 {
		return nil
	}
	type jarInfo struct {
		path    string
		modTime time.Time
	}
	var jars []jarInfo
	for _, path := range jarFiles {
		info, err := os.Stat(path)
		if err == nil {
			jars = append(jars, jarInfo{path, info.ModTime()})
		}
	}
	sort.Slice(jars, func(i, j int) bool {
		return jars[i].modTime.After(jars[j].modTime)
	})
	for _, ji := range jars[1:] {
		log.Infof("%s > removing outdated JAR from app dir: %s", li.instance.IDColor(), ji.path)
		if err := os.Remove(ji.path); err != nil {
			return fmt.Errorf("%s > cannot remove outdated JAR '%s': %w", li.instance.IDColor(), ji.path, err)
		}
	}
	return nil
}

// recordInstalledBuild writes the build of the installed distribution to 'conf/quickstart.properties' if it is missing,
// as Quickstart does when booted from its JAR. Quickstart compares it with the build of the new JAR to run in upgrade mode,
// in which AEM runs its upgrade tasks (e.g. content migration); instances only ever booted by the start script lack it,
// so they would be upgraded in install mode. The build is the one of the app JAR, which unpacking replaces.
func (li LocalInstance) recordInstalledBuild() error {
	file := li.QuickstartPropsFile()
	if pathx.Exists(file) {
		return nil
	}
	appJars, err := filepath.Glob(filepath.Join(li.QuickstartDir(), "app", "*.jar"))
	if err != nil || len(appJars) != 1 {
		log.Warnf("%s > cannot determine installed build as app dir does not hold exactly one JAR, upgrading in install mode", li.instance.IDColor())
		return nil
	}
	manifest, err := jar.ReadFile(appJars[0])
	if err != nil {
		log.Warnf("%s > cannot read installed build from JAR '%s', upgrading in install mode: %s", li.instance.IDColor(), appJars[0], err)
		return nil
	}
	productVersion, productBuild := manifest["Product-Version"], manifest["Product-Build"]
	if productVersion == "" || productBuild == "" {
		log.Warnf("%s > JAR '%s' does not declare its build, upgrading in install mode", li.instance.IDColor(), appJars[0])
		return nil
	}
	build := productVersion + "." + productBuild
	log.Infof("%s > recording installed build '%s' in file '%s'", li.instance.IDColor(), build, file)
	if err := filex.WriteString(file, "quickstart.build="+build+"\n"); err != nil {
		return fmt.Errorf("%s > cannot record installed build in file '%s': %w", li.instance.IDColor(), file, err)
	}
	return nil
}

// cleanupBinScripts removes old bin scripts before upgrade so that unpack can replace them with new versions.
// Without this, AEM unpack detects modified files and creates .NEW_ copies instead of overwriting.
func (li LocalInstance) cleanupBinScripts() error {
	binDir := filepath.Join(li.QuickstartDir(), "bin")
	if !pathx.Exists(binDir) {
		return nil
	}
	scripts := []string{
		LocalInstanceScriptStart, LocalInstanceScriptStart + ".bat",
		LocalInstanceScriptStop, LocalInstanceScriptStop + ".bat",
		LocalInstanceScriptStatus, LocalInstanceScriptStatus + ".bat",
		LocalInstanceScriptQuickstart, LocalInstanceScriptQuickstart + ".bat",
	}
	for _, script := range scripts {
		scriptPath := filepath.Join(binDir, script)
		if pathx.Exists(scriptPath) {
			if err := os.Remove(scriptPath); err != nil {
				return fmt.Errorf("%s > cannot remove old bin script '%s': %w", li.instance.IDColor(), scriptPath, err)
			}
		}
	}
	return nil
}

func (li LocalInstance) copyLicenseFile() error {
	sdk, err := li.VendorManager().Quickstart().IsDistSDK()
	if err != nil {
		return err
	}
	if sdk {
		return nil
	}
	source := pathx.Canonical(li.VendorManager().Quickstart().LicenseFile)
	dest := pathx.Canonical(li.LicenseFile())
	log.Infof("%s > copying license file from '%s' to '%s'", li.instance.IDColor(), source, dest)
	if err := filex.Copy(source, dest, true); err != nil {
		return fmt.Errorf("%s > cannot copy license file from '%s' to '%s': %s", li.instance.IDColor(), source, dest, err)
	}
	return nil
}

func (li LocalInstance) copyCbpExecutable() error {
	dest := li.binCbpExecutable()
	log.Infof("%s > copying CBP executable to '%s'", li.instance.IDColor(), dest)
	if err := filex.Write(dest, instance.CbpExecutable); err != nil {
		return fmt.Errorf("%s > cannot copy CBP executable to '%s': %s", li.instance.IDColor(), dest, err)
	}
	return nil
}

func (li LocalInstance) correctFiles() error {
	filex.AmendString(li.binScriptUnix(LocalInstanceScriptStart), func(content string) string {
		content = strings.ReplaceAll(content, // introduce CQ_START_OPTS (not available by default)
			"set START_OPTS=start -c %CurrDirName% -i launchpad",
			"set START_OPTS=start -c %CurrDirName% -i launchpad %CQ_START_OPTS%",
		)
		return content
	})
	filex.AmendString(li.binScriptWindows(LocalInstanceScriptStart), func(content string) string {
		content = strings.ReplaceAll(content, // update 'timeout' to 'ping' as of it does not work when called from process without GUI
			"timeout /T 1 /NOBREAK >nul",
			"ping 127.0.0.1 -n 3 > nul",
		)
		content = strings.ReplaceAll(content, // force instance to be launched in background (it is windowed by default)
			"start \"CQ\" cmd.exe /C java %CQ_JVM_OPTS% -jar %CurrDirName%\\%CQ_JARFILE% %START_OPTS%",
			LocalInstanceWorkDirName+"\\bin\\"+instance.CbpExecutableFilename+" /run /hid cmd.exe /C \"java %CQ_JVM_OPTS% -jar %CurrDirName%\\%CQ_JARFILE% %START_OPTS% 1> %CurrDirName%\\logs\\stdout.log 2>&1\"",
		)
		content = strings.ReplaceAll(content, // introduce CQ_START_OPTS (not available by default)
			"set START_OPTS=start -c %CurrDirName% -i launchpad",
			"set START_OPTS=start -c %CurrDirName% -i launchpad %CQ_START_OPTS%",
		)
		return content
	})
	return nil
}

func (li LocalInstance) IsCreated() bool {
	return li.createLock().IsLocked()
}

func (li LocalInstance) initLock() osx.Lock[localInstanceInitLock] {
	return osx.NewLock(fmt.Sprintf("%s/init.yml", li.StateDir()), func() (localInstanceInitLock, error) {
		return localInstanceInitLock{Initialized: true}, nil
	})
}

type localInstanceInitLock struct {
	Initialized bool `yaml:"initialized"`
}

func (li LocalInstance) IsInitialized() bool {
	return li.initLock().IsLocked()
}

func (li LocalInstance) Start() error {
	if !li.IsCreated() {
		return fmt.Errorf("%s > cannot start as it is not created", li.instance.IDColor())
	}
	log.Infof("%s > starting", li.instance.IDColor())
	defer func() { pathx.DeleteIfExists(li.passwordFile()) }()
	if err := li.prepareStart(); err != nil {
		return err
	}
	cmd, err := li.binScriptCommand(LocalInstanceScriptStart, true)
	if err != nil {
		return err
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s > cannot execute start script: %w", li.instance.IDColor(), err)
	}
	if !li.LocalOpts().ServiceMode {
		if err := li.awaitAuth(); err != nil {
			return err
		}
		if err := li.updateLock().Lock(); err != nil {
			return err
		}
	}
	if !li.IsInitialized() {
		if err := li.initLock().Lock(); err != nil {
			return err
		}
	}
	li.instance.cache.Clear()
	log.Infof("%s > started", li.instance.IDColor())
	return nil
}

func (li LocalInstance) startUpgradeJar() error {
	defer func() { pathx.DeleteIfExists(li.passwordFile()) }()
	if err := li.prepareStart(); err != nil {
		return err
	}
	jar, err := li.VendorManager().InstanceJar()
	if err != nil {
		return err
	}
	args := li.upgradeJarArgs(jar)
	cmd, err := li.JavaManager().Command(args...)
	if err != nil {
		return err
	}
	cmd.Dir = li.Dir()
	cmd.Env = append(cmd.Env, li.EnvVars...)
	li.instance.manager.aem.CommandOutput(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s > cannot execute upgrade start command: %w", li.instance.IDColor(), err)
	}
	defer li.stopUpgradeJar(cmd)
	if err := li.awaitAuth(); err != nil {
		return err
	}
	if err := li.instance.manager.AwaitStartedOne(*li.instance); err != nil {
		return err
	}
	return nil
}

// stopUpgradeJar stops the upgrade boot with the stop script, as 'instance stop' does, and kills it if it does not exit in time.
func (li LocalInstance) stopUpgradeJar(cmd *exec.Cmd) {
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait() // a non-zero exit code is expected when stopped
		close(exited)
	}()
	if err := li.Stop(); err != nil {
		log.Warnf("%s > cannot stop upgrade boot: %s", li.instance.IDColor(), err)
	}
	timeout := li.instance.manager.CheckOpts.AwaitStopped.Timeout
	select {
	case <-exited:
	case <-time.After(timeout):
		log.Warnf("%s > upgrade boot not stopped after %s, killing it", li.instance.IDColor(), timeout)
		if err := cmd.Process.Kill(); err != nil {
			log.Warnf("%s > cannot kill upgrade boot: %s", li.instance.IDColor(), err)
		}
		<-exited
	}
}

// upgradeJarArgs builds the upgrade start command: the new JAR without the 'start' command, as Adobe documents it
// for an in-place upgrade, with the run modes, port and start options the start script passes.
// Quickstart uses 'crx-quickstart' in the working dir; unlike in the start script, '-c' of this JAR sets the HTTP context path,
// and setting the dir explicitly with '-b' makes the boot hang before the repository starts (AEM 6.5 LTS 6.6.3).
// The control port lets the stop script stop it; no browser is opened.
// See: https://experienceleague.adobe.com/en/docs/experience-manager-65-lts/content/implementing/deploying/upgrading/in-place-upgrade
func (li LocalInstance) upgradeJarArgs(jar string) []string {
	args := append([]string{}, li.JvmOpts...)
	args = append(args,
		"-jar", pathx.Canonical(jar),
		"-nofork",
		"-nointeractive",
		"-nobrowser",
		"-use-control-port",
		"-r", li.RunModesString(),
		"-p", li.instance.http.Port(),
	)
	return append(args, li.StartOpts...)
}

func (li LocalInstance) StartAndAwait() error {
	if err := li.Start(); err != nil {
		return err
	}
	if err := li.instance.manager.AwaitStartedOne(*li.instance); err != nil {
		return err
	}
	return nil
}

func (li LocalInstance) prepareStart() error {
	if !li.LocalOpts().ServiceMode {
		if err := li.update(); err != nil {
			return err
		}
	}
	if err := li.CheckPortsOpen(); err != nil {
		return err
	}
	if err := li.savePasswordFile(); err != nil {
		return err
	}
	return nil
}

func (li LocalInstance) update() error {
	if !li.IsInitialized() { // first boot
		if err := li.copyOverrideDirs(); err != nil {
			return err
		}
		if err := li.recreateSlingPropsFile(); err != nil {
			return err
		}
		if err := li.recreateSecretsDir(); err != nil {
			return err
		}
	} else { // next boot
		state, err := li.updateLock().State()
		if err != nil {
			return err
		}
		if state.Locked.Password != state.Current.Password {
			if err := li.setPassword(); err != nil {
				return err
			}
		}
		if state.Locked.Overrides != state.Current.Overrides {
			if err := li.copyOverrideDirs(); err != nil {
				return err
			}
		}
		if state.Locked.SlingProps != state.Current.SlingProps {
			if err := li.recreateSlingPropsFile(); err != nil {
				return err
			}
		}
		if state.Locked.SecretVars != state.Current.SecretVars {
			if err := li.recreateSecretsDir(); err != nil {
				return err
			}
		}
	}
	return nil
}

func (li LocalInstance) setPassword() error {
	return li.VendorManager().OakRun().SetPassword(li.Dir(), LocalInstanceUser, li.instance.Password())
}

func (li LocalInstance) copyOverrideDirs() error {
	for _, src := range lo.Filter(li.OverrideDirs(), func(s string, _ int) bool { return pathx.Exists(s) }) {
		log.Infof("%s > copying instance override files from dir '%s' to '%s'", li.instance.IDColor(), src, li.Dir())
		if err := filex.CopyDir(src, li.Dir()); err != nil {
			return err
		}
		log.Infof("%s > copied instance override files from dir '%s' to '%s'", li.instance.IDColor(), src, li.Dir())
	}
	return nil
}

func (li LocalInstance) secretsDir() string {
	return fmt.Sprintf("%s/%s", li.QuickstartDir(), LocalInstanceSecretsDir)
}

func (li LocalInstance) recreateSlingPropsFile() error {
	filePath := fmt.Sprintf("%s/conf/sling.properties", li.QuickstartDir())
	log.Infof("%s > configuring instance Sling properties in file '%s'", li.Instance().IDColor(), filePath)
	propsCombined := append(li.SlingProps, "org.apache.felix.configadmin.plugin.interpolation.secretsdir=${sling.home}/"+LocalInstanceSecretsDir)
	propsLoaded, err := properties.LoadString(strings.Join(propsCombined, osx.LineSep()))
	if err != nil {
		return fmt.Errorf("%s > cannot parse Sling properties file '%s': %w", li.instance.IDColor(), filePath, err)
	}
	file, err := os.Create(filePath)
	defer file.Close()
	_, err = propsLoaded.Write(file, properties.ISO_8859_1)
	if err != nil {
		return fmt.Errorf("%s > cannot save Sling properties file '%s': %w", li.instance.IDColor(), filePath, err)
	}
	log.Infof("%s > configured instance Sling properties in file '%s'", li.instance.IDColor(), filePath)
	return nil
}

func (li LocalInstance) recreateSecretsDir() error {
	dir := li.secretsDir()
	if err := pathx.DeleteIfExists(dir); err != nil {
		return err
	}
	if len(li.SecretVars) > 0 {
		log.Infof("%s > configuring instance secret vars in dir '%s'", li.instance.IDColor(), dir)
		for _, secretVar := range li.SecretVars {
			k := stringsx.Before(secretVar, "=")
			v := stringsx.After(secretVar, "=")
			if err := filex.WriteString(fmt.Sprintf("%s/%s", dir, k), v); err != nil {
				return err
			}
		}
		log.Infof("%s > configured instance secret vars in dir '%s'", li.instance.IDColor(), dir)
	}
	return nil
}

func (li LocalInstance) CheckPortsOpen() error {
	host := li.instance.http.Hostname()
	ports := []string{li.instance.http.Port()}
	for _, port := range ports {
		reachable, _ := netx.IsReachable(host, port, time.Second*3)
		if reachable {
			return fmt.Errorf("%s > some process is already running on address '%s:%s'", li.instance.IDColor(), host, port)
		}
	}
	return nil
}

func (li LocalInstance) updateLock() osx.Lock[localInstanceUpdateLock] {
	return osx.NewLock(fmt.Sprintf("%s/start.yml", li.StateDir()), func() (localInstanceUpdateLock, error) {
		var zero localInstanceUpdateLock
		overrides, err := li.overrideDirsChecksum()
		if err != nil {
			return zero, err
		}
		javaHomeDir, err := li.JavaManager().FindHomeDir()
		if err != nil {
			return zero, err
		}
		return localInstanceUpdateLock{
			Version:    li.Version,
			HTTPPort:   li.instance.HTTP().Port(),
			RunModes:   strings.Join(li.RunModes, ","),
			JVMOpts:    strings.Join(li.JvmOpts, " "),
			JavaHome:   javaHomeDir,
			Password:   cryptox.HashString(li.instance.Password()),
			EnvVars:    strings.Join(li.EnvVars, ","),
			SecretVars: cryptox.HashString(strings.Join(li.SecretVars, ",")),
			SlingProps: strings.Join(li.SlingProps, ","),
			Overrides:  overrides,
		}, nil
	})
}

type localInstanceUpdateLock struct {
	Version    string `yaml:"version"`
	JVMOpts    string `yaml:"jvm_opts"`
	JavaHome   string `yaml:"java_home"`
	RunModes   string `yaml:"run_modes"`
	HTTPPort   string `yaml:"http_port"`
	Password   string `yaml:"password"`
	Overrides  string `yaml:"overrides"`
	EnvVars    string `yaml:"env_vars"`
	SecretVars string `yaml:"secret_vars"`
	SlingProps string `yaml:"sling_props"`
}

func (li LocalInstance) Stop() error {
	if !li.IsCreated() {
		return fmt.Errorf("%s > cannot stop as it is not created", li.instance.IDColor())
	}
	log.Infof("%s > stopping", li.instance.IDColor())
	cmd, err := li.binScriptCommand(LocalInstanceScriptStop, true)
	if err != nil {
		return err
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s > cannot execute stop script : %w", li.instance.IDColor(), err)
	}
	li.instance.cache.Clear()
	log.Infof("%s > stopped", li.instance.IDColor())
	return nil
}

func (li LocalInstance) StopAndAwait() error {
	if err := li.Stop(); err != nil {
		return err
	}
	if err := li.instance.manager.AwaitStoppedOne(*li.instance); err != nil {
		return err
	}
	return nil
}

func (li LocalInstance) Clean() error {
	log.Infof("%s > cleaning", li.instance.IDColor())
	err := pathx.DeleteIfExists(li.pidFile())
	if err != nil {
		return err
	}
	log.Infof("%s > cleaned", li.instance.IDColor())
	return nil
}

func (li LocalInstance) Restart() error {
	downErr := li.Stop()
	if downErr != nil {
		return downErr
	}
	err := li.AwaitNotRunning()
	if err != nil {
		return err
	}
	upErr := li.Start()
	if upErr != nil {
		return upErr
	}
	return nil
}

func (li LocalInstance) IsKillable() bool {
	if !li.IsCreated() {
		return false
	}
	pid, err := li.PID()
	if err != nil {
		return false
	}
	return pid > 0
}

func (li LocalInstance) Kill() error {
	log.Infof("%s > killing", li.instance.IDColor())
	pid, err := li.PID()
	if err != nil {
		return err
	}
	var cmd *exec.Cmd
	if osx.IsWindows() {
		cmd = execx.CommandShell([]string{"taskkill", "/F", "/PID", fmt.Sprintf("%d", pid)})
	} else {
		cmd = exec.Command("kill", "-9", fmt.Sprintf("%d", pid))
	}
	cmd.Dir = li.Dir()
	li.instance.manager.aem.CommandOutput(cmd)

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s > cannot execute kill command with PID '%d': %w", li.instance.IDColor(), pid, err)
	}
	file := li.pidFile()
	if err := pathx.DeleteIfExists(file); err != nil {
		return fmt.Errorf("%s > cannot delete PID file '%s': %w", li.instance.IDColor(), file, err)
	}
	log.Infof("%s > killed", li.instance.IDColor())
	return nil
}

func (li LocalInstance) Await(stateChecker func() error, timeout time.Duration) error {
	started := time.Now()
	for {
		err := stateChecker()
		if err == nil {
			break
		}
		if time.Now().After(started.Add(timeout)) {
			return fmt.Errorf("%s > awaiting reached timeout after %s", li.Instance().IDColor(), timeout)
		}
		log.Infof("%s > %s", li.instance.IDColor(), err)
		time.Sleep(time.Second * 5)
	}
	return nil
}

func (li LocalInstance) AwaitRunning() error {
	return li.Await(func() error {
		if !li.IsRunning() {
			return fmt.Errorf("not yet running")
		}
		return nil
	}, time.Minute*30)
}

func (li LocalInstance) AwaitNotRunning() error {
	return li.Await(func() error {
		if li.IsRunning() {
			return fmt.Errorf("still running")
		}
		return nil
	}, time.Minute*10)
}

// awaitAuth waits for a custom password to be in use (initially the default one is used instead)
func (li LocalInstance) awaitAuth() error {
	if li.IsInitialized() || li.instance.Password() == instance.PasswordDefault {
		return nil
	}

	log.Infof("%s > awaiting auth", li.instance.IDColor())
	err := li.Await(func() error {
		address := fmt.Sprintf("%s:%s", li.instance.http.Hostname(), li.instance.http.Port())
		reachable, _ := netx.IsReachable(li.instance.http.Hostname(), li.instance.http.Port(), time.Second*3)
		if !reachable {
			return fmt.Errorf("not reachable (%s)", address)
		}
		_, err := li.instance.osgi.bundleManager.List()
		if err != nil {
			defaultInstance, err := li.instance.manager.NewByIDAndURL(li.instance.id, li.instance.http.BaseURL())
			if err != nil {
				return err
			}
			bundles, err := defaultInstance.osgi.bundleManager.List()
			if err != nil {
				return err
			}
			return fmt.Errorf("starting bundles (%s)", bundles.StablePercent())
		}
		return nil
	}, time.Minute*10)
	if err != nil {
		return err
	}
	log.Infof("%s > awaited auth", li.instance.IDColor())
	return nil
}

type LocalStatus int

const (
	LocalStatusUnknown     LocalStatus = -1
	LocalStatusRunning     LocalStatus = 0
	LocalStatusDead        LocalStatus = 1
	LocalStatusNotRunning  LocalStatus = 3
	LocalStatusUnreachable LocalStatus = 4
	LocalStatusError       LocalStatus = 127
)

func localStatusOf(name string) LocalStatus {
	for sk, sn := range localStatuses() {
		if sn == name {
			return sk
		}
	}
	return LocalStatusUnknown
}

func localStatuses() map[LocalStatus]string {
	return map[LocalStatus]string{
		LocalStatusRunning:     "running",
		LocalStatusDead:        "dead",
		LocalStatusNotRunning:  "not running",
		LocalStatusUnreachable: "unreachable",
		LocalStatusUnknown:     "unknown",
		LocalStatusError:       "status error",
	}
}

func (s LocalStatus) String() string {
	text, ok := localStatuses()[s]
	if !ok {
		return fmt.Sprintf("unknown (%d)", s)
	}
	return text
}

func (li LocalInstance) Status() (LocalStatus, error) {
	if !li.IsCreated() {
		return LocalStatusUnknown, fmt.Errorf("%s > cannot check status as it is not created", li.instance.IDColor())
	}
	cmd, err := li.binScriptCommand(LocalInstanceScriptStatus, false)
	if err != nil {
		return LocalStatusUnknown, err
	}
	exitCode := 0
	if err := cmd.Run(); err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			exitCode = exitError.ExitCode()
		}
	}
	return LocalStatus(exitCode), nil
}

func (li LocalInstance) IsRunning() bool {
	running, err := li.IsRunningStrict()
	if err != nil {
		return false
	}

	return running
}

func (li LocalInstance) IsRunningStrict() (bool, error) {
	if !li.IsCreated() {
		return false, nil
	}

	status, err := li.Status()
	if err != nil {
		return false, err
	}

	return status == LocalStatusRunning, nil
}

func (li LocalInstance) Delete() error {
	if li.IsRunning() {
		return fmt.Errorf("%s > cannot delete as it is running", li.instance.IDColor())
	}
	log.Infof("%s > deleting", li.instance.IDColor())
	if err := pathx.Delete(li.Dir()); err != nil {
		return fmt.Errorf("%s > cannot delete its dir properly: %w", li.instance.IDColor(), err)

	}
	log.Infof("%s > deleted", li.instance.IDColor())
	return nil
}

func (li LocalInstance) binScriptCommand(name string, verbose bool) (*exec.Cmd, error) {
	var args []string
	if osx.IsWindows() { // note 'call' usage here; without it on Windows exit code is always 0
		args = []string{"call", li.binScriptWindows(name)}
	} else {
		args = []string{li.binScriptUnix(name)}
	}
	cmd := execx.CommandShell(args)
	cmd.Dir = li.Dir()
	env, err := li.JavaManager().Env()
	if err != nil {
		return nil, err
	}
	env = append(env,
		"CQ_PORT="+li.instance.http.Port(),
		"CQ_RUNMODE="+li.instance.local.RunModesString(),
		"CQ_JVM_OPTS="+li.instance.local.JVMOptsString(),
		"CQ_START_OPTS="+li.instance.local.StartOptsString(),
	)
	env = append(env, li.EnvVars...)
	cmd.Env = env
	if verbose {
		li.instance.manager.aem.CommandOutput(cmd)
	}
	return cmd, nil
}

func (li LocalInstance) RunModesString() string {
	result := []string{string(li.instance.IDInfo().Role)}
	result = append(result, li.RunModes...)
	sort.Strings(result)
	return strings.Join(lo.Uniq[string](result), ",")
}

func (li LocalInstance) passwordFile() string {
	return fmt.Sprintf("%s/crx-quickstart/conf/admin-password.properties", li.Dir())
}

func (li LocalInstance) needsPasswordFile() bool {
	return !li.IsInitialized() && li.instance.Password() != instance.PasswordDefault
}

func (li LocalInstance) savePasswordFile() error {
	if li.needsPasswordFile() {
		return filex.WriteString(li.passwordFile(), fmt.Sprintf("admin.password=%s", li.instance.Password()))
	}
	return nil
}

func (li LocalInstance) JVMOptsString() string {
	result := append([]string{}, li.JvmOpts...)

	// at the first boot admin password could be customized via property, at the next boot only via Oak Run
	if li.needsPasswordFile() {
		if pathx.Exists(li.passwordFile()) {
			result = append(result, fmt.Sprintf("-Dadmin.password.file=%s", li.passwordFile()))
		} else {
			log.Debugf("%s > required password file '%s' does not exist but instance is being initialized", li.instance.IDColor(), li.passwordFile())
		}
	}
	sort.Strings(result)
	return strings.Join(result, " ")
}

func (li LocalInstance) StartOptsString() string {
	return strings.Join(li.StartOpts, " ")
}

func (li LocalInstance) OutOfDate() bool {
	return !li.UpToDate()
}

func (li LocalInstance) UpToDate() bool {
	check, err := li.updateLock().State()
	if err != nil {
		log.Debugf("%s > cannot check if is up-to-date: %s", li.instance.IDColor(), err)
		return false
	}
	return check.UpToDate
}

func (li LocalInstance) pidFile() string {
	return fmt.Sprintf("%s/crx-quickstart/conf/cq.pid", li.Dir())
}

func (li LocalInstance) PID() (int, error) {
	file := li.pidFile()
	str, err := filex.ReadString(file)
	if err != nil {
		return 0, fmt.Errorf("%s > cannot read PID file '%s'", li.instance.IDColor(), file)
	}
	strTrimmed := strings.TrimSpace(str)
	num, err := strconv.Atoi(strTrimmed)
	if err != nil {
		return 0, fmt.Errorf("%s > cannot convert value '%s' to integer read from PID file '%s'", li.instance.IDColor(), strTrimmed, file)
	}
	return num, nil
}

func (li LocalInstance) MakeBackup(file string) error {
	if !li.IsCreated() {
		return fmt.Errorf("%s > cannot make backup to file '%s' as instance not created", li.instance.IDColor(), file)
	}
	if li.IsRunning() {
		return fmt.Errorf("%s > cannot make a backup to file '%s' as instance cannot be running", li.instance.IDColor(), file)
	}
	log.Infof("%s > making backup to file '%s'", li.instance.IDColor(), file)
	_, err := filex.ArchiveWithChanged(li.Dir(), file)
	if err != nil {
		return fmt.Errorf("%s > cannot make a backup to file '%s': %w", li.instance.IDColor(), file, err)
	}
	log.Infof("%s > made backup to file '%s'", li.instance.IDColor(), file)
	return nil
}

func (li LocalInstance) UseBackup(file string, deleteCreated bool) error {
	if li.IsRunning() {
		return fmt.Errorf("%s > cannot use backup from file '%s' as instance cannot be running", li.instance.IDColor(), file)
	}
	if li.IsCreated() {
		if !deleteCreated {
			return fmt.Errorf("%s > cannot use backup from file '%s' as instance is already created", li.instance.IDColor(), file)
		}
		if err := li.Delete(); err != nil {
			return err
		}
	}
	log.Infof("%s > using backup from file '%s'", li.instance.IDColor(), file)
	_, err := filex.UnarchiveWithChanged(file, li.Dir())
	if err != nil {
		return fmt.Errorf("%s > cannot use a backup from file '%s': %w", li.instance.IDColor(), file, err)
	}
	log.Infof("%s > used backup from file '%s'", li.instance.IDColor(), file)
	return nil
}
