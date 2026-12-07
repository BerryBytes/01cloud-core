//go:build e2e

package e2e

import (
	"fmt"
	"time"

	"01cloud-core/model"
)

// Identity of the single environment the lifecycle drives. With GCLOUD_NAMESPACE=e2e (see
// testdata/worker.env) the worker derives (utils.GetNamespace / GetReleaseId):
//
//	namespace  e2e-<appID>-<envID>
//	release    e2e-metadata-<envID>
//	deployment <release>-<plugin name>   (the chart names its Deployment the same way)
const (
	gcloudNamespace = "e2e"
	envID           = uint(4242)
	appID           = uint64(101)
	clusterID       = uint(1)
)

var (
	envNamespace  = fmt.Sprintf("%s-%d-%d", gcloudNamespace, appID, envID)
	envRelease    = fmt.Sprintf("%s-metadata-%d", gcloudNamespace, envID)
	envDeployment = fmt.Sprintf("%s-%s", envRelease, chartName)
	envRoom       = fmt.Sprintf("env-%d", envID)
	// createRootHttpProxy names it <namespace>-root-httpproxy in "default".
	envHTTPProxy = fmt.Sprintf("%s-root-httpproxy", envNamespace)
)

// envSpec is the part of the payload that changes between lifecycle steps.
type envSpec struct {
	Replicas uint16
	Message  string // -> values "message" via Environment.Variables
	Active   bool
	// Revision is only read by RollbackRelease, which uses PluginVersionID as the target
	// Helm revision (src/connection_handler.go RollbackRelease).
	Revision uint64
}

// environment builds the model.Environment JSON body the API would publish. Fields are
// the ones the create/upgrade/rollback/list/activate/destroy handlers read; see
// specs/001-go-upgrade-e2e/contracts/queue-messages.md.
func (e *TestEnv) environment(s envSpec) *model.Environment {
	return &model.Environment{
		ID:            envID,
		Name:          "e2e-env",
		ApplicationID: appID,
		ServiceType:   0, // template environment: image comes from Version, values from PluginVersion.Url
		Replicas:      s.Replicas,
		Active:        s.Active,
		// GetManifest reads Resource to fill resources.requests/limits.
		Resource: model.Resource{ID: 1, Name: "e2e", Cores: 100, Memory: 128},
		Version: map[string]interface{}{
			"repo": "nginxinc/nginx-unprivileged",
			"tag":  "1.27-alpine",
		},
		Variables:       map[string]interface{}{"message": s.Message},
		PluginVersionID: s.Revision,
		PluginVersion: model.PluginVersion{
			ID:       1,
			Version:  chartVersion,
			Url:      e.PluginDir, // <Url>/<plugin>-<version>.tgz and <Url>/values.yaml
			Plugin:   model.Plugin{ID: 1, Name: chartName},
			PluginID: 1,
			Active:   true,
		},
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
		Application: model.Application{
			ID:        uint(appID),
			Name:      "e2e-app",
			ProjectID: 7,
			Plugin:    model.Plugin{ID: 1, Name: chartName},
			PluginID:  1,
			Project: model.Project{
				ID:   7,
				Name: "e2e-project",
				User: model.User{ID: 1, FirstName: "E2E", LastName: "Runner"},
				// CreateUpdateLimitRange dereferences Subscription; Cores is in millicores and
				// Memory in MiB for the generated ResourceQuota/LimitRange.
				Subscription: &model.Subscription{Name: "e2e", Cores: 2000, Memory: 2048},
			},
			Cluster: model.Cluster{
				ID:         clusterID,
				Name:       e.ClusterName,
				ConfigPath: e.KubeconfigPath,
				// GetManifest requires DNS.ID != 0 and strips the trailing "." of BaseDomain.
				DNS: model.DNS{ID: 1, Name: "e2e", Provider: "none", BaseDomain: "e2e.local.", TLS: "e2e-tls"},
			},
		},
	}
}
