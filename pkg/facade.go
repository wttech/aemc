// Package pkg provides configuration and AEM facade
package pkg

import (
	"github.com/wttech/aemc/pkg/cfg"
	"github.com/wttech/aemc/pkg/common/cix"
	"io"
	"os"
	"os/exec"
)

// AEM is a facade to access AEM-related API
type AEM struct {
	output   io.Writer
	ci       cix.Platform
	config   *cfg.Config
	project  *Project
	baseOpts *BaseOpts

	vendorManager   *VendorManager
	instanceManager *InstanceManager
	imsManager      *IMSManager
	cloudManager    *CloudManager
	contentManager  *ContentManager
}

func DefaultAEM() *AEM {
	return NewAEM(cfg.NewConfig())
}

func NewAEM(config *cfg.Config) *AEM {
	result := new(AEM)
	result.output = os.Stdout
	result.ci = cix.None
	result.config = config
	result.project = NewProject(result)
	result.baseOpts = NewBaseOpts(result)
	result.vendorManager = NewVendorManager(result)
	result.imsManager = NewIMSManager(result)
	result.cloudManager = NewCloudManager(result)
	result.instanceManager = NewInstanceManager(result)
	result.contentManager = NewContentManager(result)
	return result
}

func (a *AEM) Output() io.Writer {
	return a.output
}

func (a *AEM) SetOutput(output io.Writer) {
	a.output = output
}

// CI is the CI service whose log markers the output carries; cix.None outside CI.
func (a *AEM) CI() cix.Platform {
	return a.ci
}

func (a *AEM) SetCI(platform cix.Platform) {
	a.ci = platform
}

func (a *AEM) CommandOutput(cmd *exec.Cmd) {
	cmd.Stdout = a.output
	cmd.Stderr = a.output
}

func (a *AEM) Config() *cfg.Config {
	return a.config
}

func (a *AEM) BaseOpts() *BaseOpts {
	return a.baseOpts
}

func (a *AEM) VendorManager() *VendorManager {
	return a.vendorManager
}

func (a *AEM) InstanceManager() *InstanceManager {
	return a.instanceManager
}

func (a *AEM) IMSManager() *IMSManager {
	return a.imsManager
}

func (a *AEM) CloudManager() *CloudManager {
	return a.cloudManager
}

func (a *AEM) ContentManager() *ContentManager {
	return a.contentManager
}

func (a *AEM) Project() *Project {
	return a.project
}

func (a *AEM) Detached() bool {
	return !a.config.TemplateFileExists()
}
