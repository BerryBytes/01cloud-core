package helper

import (
	"encoding/json"

	store_model "github.com/berrybytes/01cloud-store/model"
	"helm.sh/helm/v3/pkg/release"
)

func ConvertHelmRelease(data *release.Release) store_model.HelmRelease {
	helmRelease := store_model.HelmRelease{}
	dataByte, _ := json.Marshal(data)
	_ = json.Unmarshal(dataByte, &helmRelease)
	return helmRelease
}
