package instance

import (
	"regexp"
)

// CloudService is the tier of an AEM as a Cloud Service environment that a host serves.
type CloudService string

const (
	CloudServiceAuthor  CloudService = "author"
	CloudServicePublish CloudService = "publish"
	CloudServicePreview CloudService = "preview"
)

// cloudHostRegex matches Adobe-managed hosts such as 'author-p123-e456.adobeaemcloud.com'; the optional suffix covers stage Experience Cloud ('-cmstg').
var cloudHostRegex = regexp.MustCompile(`^(author|publish|preview)-p(\d+)-e(\d+)(-[a-z0-9]+)?\.adobeaemcloud\.com$`)

// CloudHost identifies an AEM as a Cloud Service environment tier by its Adobe-managed host name.
type CloudHost struct {
	Service       CloudService
	ProgramID     string
	EnvironmentID string
}

// ParseCloudHost recognizes Adobe-managed AEM as a Cloud Service host names; custom domains are not recognized.
func ParseCloudHost(hostname string) (CloudHost, bool) {
	match := cloudHostRegex.FindStringSubmatch(hostname)
	if match == nil {
		return CloudHost{}, false
	}
	return CloudHost{Service: CloudService(match[1]), ProgramID: match[2], EnvironmentID: match[3]}, true
}

// Role maps the tier to the instance role: preview serves published content, so it is publish-kind.
func (h CloudHost) Role() Role {
	if h.Service == CloudServiceAuthor {
		return RoleAuthor
	}
	return RolePublish
}
