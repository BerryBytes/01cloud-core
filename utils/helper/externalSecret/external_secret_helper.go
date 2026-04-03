package externalsecret

import (
	"01cloud-core/model"
	"01cloud-core/src/secret"
	"01cloud-core/utils"
	"01cloud-core/utils/constants"
	"context"
	"encoding/json"
	"errors"
)

type ExternalSecretRequest struct {
	EnvironmentId     uint                   `json:"environment_id"`
	SecretName        string                 `json:"secret_name"`
	Namespace         string                 `json:"namespace"`
	Enabled           bool                   `json:"enabled"`
	KubeconfigPath    string                 `json:"kubeconfig_path"`
	Provider          string                 `json:"provider"`
	AwsCredential     AwsCredential          `json:"aws_credential"`
	GcpCredential     GcpCredential          `json:"gcp_credential"`
	EnvironmentType   int                    `json:"environment_type"`
	AdditionalSetting map[string]interface{} `json:"additional_setting"`
}

type AwsCredential struct {
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key"`
	Region    string `json:"region"`
}

type GcpCredential struct {
	ProjectId      string `json:"project_id"`
	ServiceAccount string `json:"service_account"`
	Region         string `json:"region"`
}

type ExternalSecretResponse struct {
	EnvironmentId  uint   `json:"environment_id"`
	SecretName     string `json:"secret_name"`
	Namespace      string `json:"namespace"`
	Status_Message string `json:"message"`
	Success        bool   `json:"success"`
}

func IsExternalSecretEnable(input *model.Environment) bool {
	return len(input.ExternalSecret) != 0
}

func PrepareExternalSecretRequest(input *model.Environment) (*ExternalSecretRequest, error) {
	esr := &ExternalSecretRequest{}
	d, _ := json.Marshal(input.ExternalSecret)
	err := json.Unmarshal(d, esr)
	if err != nil {
		return nil, err
	}
	esr.EnvironmentId = input.ID
	esr.EnvironmentType = input.ServiceType
	esr.Namespace = utils.GetNamespace(input)
	esr.KubeconfigPath = input.Application.Cluster.ConfigPath
	return esr, nil
}

func (e *ExternalSecretRequest) ValidateExternalSecretRequest() error {
	if e == nil {
		return nil
	}
	if e.EnvironmentId == 0 {
		return errors.New("required environment id")
	}
	if e.SecretName == "" {
		return errors.New("required secret name")
	}
	if e.Namespace == "" {
		return errors.New("required namespace")
	}
	if e.Provider == constants.EKS {
		if e.AwsCredential.AccessKey == "" {
			return errors.New("required access key")
		}
		if e.AwsCredential.SecretKey == "" {
			return errors.New("required secret key")
		}
		if e.AwsCredential.Region == "" {
			return errors.New("required region")
		}
	}
	if e.Provider == constants.GCP {
		if e.GcpCredential.ServiceAccount == "" {
			return errors.New("required  service credential file")
		}
		if e.GcpCredential.ProjectId == "" {
			return errors.New("required project id")
		}
		if e.GcpCredential.Region == "" {
			return errors.New("required region")
		}
	}
	return nil
}
func GetNonTemplateVarFromExternalSecret(input *model.Environment) ([]map[string]string, error) {
	ctx := context.Background()
	clientSet, _, err := utils.GetActionConfig(input)
	if err != nil {
		return nil, err
	}
	externalSecretRequest, err := PrepareExternalSecretRequest(input)
	if err != nil {
		return nil, err
	}
	exterSecretData, err := secret.GetExternalSecret(ctx, clientSet, externalSecretRequest.Namespace, "secret-"+externalSecretRequest.Namespace)
	if err != nil {
		return nil, err
	}
	var finalRes []map[string]string
	for key, value := range exterSecretData {
		finalRes = append(finalRes, map[string]string{
			"key":   key,
			"type":  "secret",
			"value": string(value),
		})
	}
	return finalRes, nil

}

func GetFromExternalSecret(input *model.Environment) (map[string]interface{}, error) {
	ctx := context.Background()
	clientSet, _, err := utils.GetActionConfig(input)
	if err != nil {
		return nil, err
	}
	externalSecretRequest, err := PrepareExternalSecretRequest(input)
	if err != nil {
		return nil, err
	}
	exterSecretData, err := secret.GetExternalSecret(ctx, clientSet, externalSecretRequest.Namespace, "secret-"+externalSecretRequest.Namespace)
	if err != nil {
		return nil, err
	}
	return utils.SplitToMap(exterSecretData), nil

}
