package src

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"

	"01cloud-core/model"
	"01cloud-core/utils"
	externalsecret "01cloud-core/utils/helper/externalSecret"

	log "github.com/sirupsen/logrus"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"
)

func GetAddOnParams(request *model.Environment, defaultYaml map[string]interface{}) map[string]interface{} {
	schema := fmt.Sprintf("%s/addons.json", request.PluginVersion.Url)
	if _, err := os.Stat(schema); err != nil {
		log.Error(err)
		return defaultYaml
	}
	data, err := os.ReadFile(schema)
	if err != nil {
		log.Error(err)
		return defaultYaml
	}
	inputmap := model.FromJson(data)
	if inputmap == nil {
		return defaultYaml
	}
	if _, ok := inputmap["properties"]; ok {
		properties := inputmap["properties"].(map[string]interface{})
		for s, i := range properties {
			model.GetValuesJson(i.(map[string]interface{}), defaultYaml, s, utils.GetReleaseId(request), request.PluginVersion.Plugin.Name)
		}
	}
	return defaultYaml
}

func GetManifest(input *model.Environment) (string, string, error) {
	yamlInput := fmt.Sprintf("%s/values.yaml", input.PluginVersion.Url)
	yamlFile, err := os.ReadFile(yamlInput)
	var defaultYaml map[string]interface{}
	if err != nil {
		return "", "", errors.New("invalid values file")
	}
	err = yaml.Unmarshal(yamlFile, &defaultYaml)
	if err != nil {
		log.Error(err)
		return "", "", err
	}
	defaultYaml["namespace"] = utils.GetNamespace(input)
	defaultYaml["env"] = os.Getenv("GCLOUD_NAMESPACE")
	//defaultYaml["zone_name"] = os.Getenv("ZONE_NAME")

	defaultYaml["LoadBalancer"] = map[string]interface{}{
		"disabled": input.LoadBalancer == nil,
	}
	if input.DeploymentStrategy != nil {
		depType := "rollingUpdate"
		for k := range input.DeploymentStrategy {
			depType = k
			break
		}

		defaultYaml["deployment"] = map[string]interface{}{
			"type": depType,
		}
		defaultYaml["strategy"] = input.DeploymentStrategy
	}

	if input.LoadBalancer != nil {
		// defaultYaml["contour"].(map[string]interface{})["ingress"].(map[string]interface{})["class"] = utils.GetContourNamespace(input.LoadBalancer)
		SetValues(defaultYaml, utils.GetContourNamespace(input.LoadBalancer), "contour", "ingress", "class")

	}
	dnszone := ""
	fqdn := ""
	if input.ParentID > 0 {
		if input.Parent.Application.Cluster.DNS.ID == 0 {
			return "", "", errors.New("dns detail not found")
		}
		//dnszone = fmt.Sprintf("%s.%s", GetClusterNamespace(input.Parent.Application.Cluster),input.Parent.Application.Cluster.DNS.BaseDomain)
		dnszone = input.Parent.Application.Cluster.DNS.BaseDomain
		baseDomain := dnszone[:len(dnszone)-1]
		fqdn = fmt.Sprintf("%s.%s", utils.GetNamespace(input), baseDomain)
		if input.Parent.Application.Cluster.OrganizationID == 0 {
			defaultYaml["cluster"] = "zerone"
			defaultYaml["org"] = "zerone"
		}
	} else {
		if input.Application.Cluster.DNS.ID == 0 {
			return "", "", errors.New("dns detail not found")
		}
		//dnszone = fmt.Sprintf("%s.%s", GetClusterNamespace(input.Application.Cluster),input.Application.Cluster.DNS.BaseDomain)
		dnszone = input.Application.Cluster.DNS.BaseDomain
		baseDomain := dnszone[:len(dnszone)-1]
		fqdn = fmt.Sprintf("%s.%s", utils.GetNamespace(input), baseDomain)
		if input.Application.Cluster.OrganizationID == 0 {
			defaultYaml["cluster"] = "zerone"
			defaultYaml["org"] = "zerone"
		}
		defaultYaml["tls"] = input.Application.Cluster.DNS.TLS
	}

	defaultYaml["fqdn"] = fqdn
	var variables map[string]interface{}

	if externalsecret.IsExternalSecretEnable(input) {
		if input.ServiceType == 0 {
			variables, err = externalsecret.GetFromExternalSecret(input)
			if err != nil {
				log.Error("error in fetchcing secret:: ", err)
			}
			replaceMap(defaultYaml, variables)
		} else {
			if input.Variables != nil {
				variables = input.Variables
				replaceMap(defaultYaml, variables)
			}
			if input.Application.Project.Variables != nil {
				setDynamicVariables(defaultYaml, input.Application.Project.Variables)
			}
			userVariables, err := externalsecret.GetNonTemplateVarFromExternalSecret(input)
			if err != nil {
				log.Error("error in fetchcing secret:: ", err)
			}
			setDynamicVariables(defaultYaml, userVariables)
		}
	} else {
		if input.Variables != nil {
			variables = input.Variables
			replaceMap(defaultYaml, variables)
		}
		if input.Application.Project.Variables != nil {
			setDynamicVariables(defaultYaml, input.Application.Project.Variables)
		}
		if input.UserVariables != nil {
			var userVariables = input.UserVariables
			setDynamicVariables(defaultYaml, userVariables)
		}
	}
	if len(input.Setting) > 0 {
		replaceMap(defaultYaml, map[string]interface{}{"setting": input.Setting})
	}
	setImageRepository(defaultYaml, input)
	setRWXVolume(defaultYaml, input)
	setResources(defaultYaml, input)
	setStorageValues(defaultYaml, input)
	if input.ParentID > 0 {
		defaultYaml = GetAddOnParams(input, defaultYaml)
	}
	if input.ServiceType == 2 {
		if _, ok := defaultYaml["imagePullSecrets"]; !ok {
			defaultYaml["imagePullSecrets"] = map[string]interface{}{}
		}
		// defaultYaml["imagePullSecrets"].(map[string]interface{})["provider"] = input.Secrets["provider"]
		// defaultYaml["imagePullSecrets"].(map[string]interface{})["access_key_id"] = input.Secrets["access_key_id"]
		// defaultYaml["imagePullSecrets"].(map[string]interface{})["secret_access_key"] = input.Secrets["secret_access_key"]
		// defaultYaml["imagePullSecrets"].(map[string]interface{})["aws_region"] = input.Secrets["aws_region"]
		// defaultYaml["imagePullSecrets"].(map[string]interface{})["docker_username"] = input.Secrets["docker_username"]
		// defaultYaml["imagePullSecrets"].(map[string]interface{})["docker_token"] = input.Secrets["docker_token"]
		// defaultYaml["imagePullSecrets"].(map[string]interface{})["gcr_service_account"] = input.Secrets["gcr_service_account"]
		SetValues(defaultYaml, input.Secrets["provider"], "imagePullSecrets", "provider")
		SetValues(defaultYaml, input.Secrets["access_key_id"], "imagePullSecrets", "access_key_id")
		SetValues(defaultYaml, input.Secrets["secret_access_key"], "imagePullSecrets", "secret_access_key")
		SetValues(defaultYaml, input.Secrets["aws_region"], "imagePullSecrets", "aws_region")
		SetValues(defaultYaml, input.Secrets["docker_username"], "imagePullSecrets", "docker_username")
		SetValues(defaultYaml, input.Secrets["docker_token"], "imagePullSecrets", "docker_token")
		SetValues(defaultYaml, input.Secrets["gcr_service_account"], "imagePullSecrets", "gcr_service_account")

	}
	res, _ := yaml.Marshal(defaultYaml)
	return string(res), fqdn, err
}
func setRWXVolume(defaultYaml map[string]interface{}, input *model.Environment) {
	if isRwxEnable, ok := defaultYaml["rwxEnable"].(bool); ok && isRwxEnable {
		if input.Application.Cluster.StorageClass != "" {
			if _, ok := defaultYaml["persistence"]; !ok {
				defaultYaml["persistence"] = map[string]interface{}{}
			}
			// defaultYaml["persistence"].(map[string]interface{})["storageClass"] = input.Application.Cluster.StorageClass
			SetValues(defaultYaml, input.Application.Cluster.StorageClass, "persistence", "storageClass")
			modes, ok := defaultYaml["persistence"].((map[string]interface{}))["accessModes"]
			if !ok {
				modes = []interface{}{}
			}
			// defaultYaml["persistence"].((map[string]interface{}))["accessModes"] = append(modes.([]interface{}), "ReadWriteMany")
			SetValues(defaultYaml, append(modes.([]interface{}), "ReadWriteMany"), "persistence", "accessModes")

		}
	}
}

func GetClusterNamespace(cluster model.Cluster) string {
	return fmt.Sprintf("%s-%d", os.Getenv("GCLOUD_NAMESPACE"), cluster.ID)
}
func setImageRepository(defaultYaml map[string]interface{}, input *model.Environment) {
	if input.ServiceType == 1 {
		if input.CiRequest != nil {
			SetValues(defaultYaml, input.RepositoryImage.Name, "image", "repository")
			SetValues(defaultYaml, strings.ToLower(input.RepositoryImage.Tag), "image", "tag")
			// defaultYaml["image"].(map[string]interface{})["repository"] = input.RepositoryImage.Name
			// defaultYaml["image"].(map[string]interface{})["tag"] = strings.ToLower(input.RepositoryImage.Tag)
		}
	} else if input.ServiceType == 2 {
		SetValues(defaultYaml, input.Application.ImageUrl, "image", "repository")
		SetValues(defaultYaml, input.ImageTag, "image", "tag")
		// defaultYaml["image"].(map[string]interface{})["repository"] = input.Application.ImageUrl
		// defaultYaml["image"].(map[string]interface{})["tag"] = input.ImageTag
	} else {
		SetValues(defaultYaml, input.Version["repo"], "image", "repository")
		SetValues(defaultYaml, input.Version["tag"], "image", "tag")
		// var versionMap = input.Version
		// defaultYaml["image"].(map[string]interface{})["repository"] = versionMap["repo"]
		// defaultYaml["image"].(map[string]interface{})["tag"] = versionMap["tag"]
	}
	if input.OtherVersion != nil {
		for _, value := range input.OtherVersion {
			if name, ok := value["deployment_name"]; ok {
				SetValues(defaultYaml, value["repo"], name.(string), "image", "repository")
				SetValues(defaultYaml, value["tag"], name.(string), "image", "tag")
				// defaultYaml[name.(string)].(map[string]interface{})["image"].(map[string]interface{})["repository"] = value["repo"]
				// defaultYaml[name.(string)].(map[string]interface{})["image"].(map[string]interface{})["tag"] = value["tag"]
			}
		}
	}
}
func setStorageValues(defaultYaml map[string]interface{}, input *model.Environment) {
	if input.ServiceType == 0 {
		for _, storage := range input.Storage {
			if strings.Contains(storage.Name, input.PluginVersion.Plugin.Name) {
				SetValues(defaultYaml, fmt.Sprintf("%vMi", storage.Capacity), "persistence", "size")
			}
			if input.OtherVersion != nil {
				for _, value := range input.OtherVersion {
					if name, ok := value["deployment_name"]; ok {
						if strings.Contains(storage.Name, name.(string)) {
							SetValues(defaultYaml, fmt.Sprintf("%vMi", storage.Capacity), name.(string), "primary", "persistence", "size")
						}
					}
				}
			}
		}
	}
}
func GetValues(obj map[string]interface{}, fields ...string) (interface{}, error) {
	var val interface{} = obj
	for i, field := range fields {
		if val == nil {
			return nil, nil
		}
		if m, ok := val.(map[string]interface{}); ok {
			val, ok = m[field]
			if !ok {
				return nil, nil
			}
		} else {
			return nil, fmt.Errorf("%v error :: %v is of the type %T", "."+strings.Join(fields[:i+1], "."), val, val)
		}
	}
	return val, nil
}

func SetValues(data map[string]interface{}, value interface{}, keys ...string) {
	mp := setNestedValues(value, keys...)
	replaceMap(data, mp)
}

func setNestedValues(value interface{}, fields ...string) map[string]interface{} {
	data := map[string]interface{}{
		fields[len(fields)-1]: value,
	}
	for i := len(fields) - 2; i >= 0; i-- {
		data = map[string]interface{}{
			fields[i]: data,
		}
	}
	return data
}
func replaceMap(original, replacement map[string]interface{}) {
	for key, value := range replacement {
		if originalVal, ok := original[key]; ok {
			if childMap, ok := value.(map[string]interface{}); ok {
				replaceMap(originalVal.(map[string]interface{}), childMap)
			} else {
				original[key] = value
			}
		} else {
			original[key] = value
		}
	}
}

func setDynamicVariables(defaultYaml map[string]interface{}, userVariables []map[string]string) {
	normalEnv := map[string]interface{}{}
	secretEnv := map[string]interface{}{}
	if _, ok := defaultYaml["dynamicEnv"]; ok {
		if normalValue, ok := defaultYaml["dynamicEnv"].(map[string]interface{})["normal"]; ok && normalValue != nil {
			normalEnv = normalValue.(map[string]interface{})
		}
		if secretValue, ok := defaultYaml["dynamicEnv"].(map[string]interface{})["secret"]; ok && secretValue != nil {
			secretEnv = secretValue.(map[string]interface{})
		}
	}
	for _, v := range userVariables {
		if reflect.TypeOf(v).Kind() == reflect.Map {
			if key, ok := v["key"]; ok {
				if v["type"] == "secret" {
					secretEnv[key] = v["value"]
				} else {
					normalEnv[key] = v["value"]
				}
			}
		}
	}

	dynamicEnv := map[string]interface{}{
		"normal": normalEnv,
		"secret": secretEnv,
	}
	defaultYaml["dynamicEnv"] = dynamicEnv
}

func GetScheduleManifest(schedule model.Schedulenvironment) *batchv1.CronJob {
	isSuspend := !schedule.Enabled
	container := []corev1.Container{
		{
			Name:  schedule.Name,
			Image: "alpine/curl",
			Command: []string{
				"bin/sh",
				"-c",
				schedule.Command,
			},
			Resources: corev1.ResourceRequirements{
				Limits: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse("20m"),
					corev1.ResourceMemory: resource.MustParse("20Mi"),
				},
			},
		},
	}
	cronSpec := &batchv1.CronJob{
		ObjectMeta: metav1.ObjectMeta{
			Name:      schedule.Name,
			Namespace: schedule.Namespace,
			Annotations: map[string]string{
				"io.kubernetes.job/type": "01cloud-schedule",
			},
		},
		Spec: batchv1.CronJobSpec{
			Schedule: schedule.Schedule,
			Suspend:  &isSuspend,
			JobTemplate: batchv1.JobTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Name:      schedule.Name,
					Namespace: schedule.Namespace,
					Annotations: map[string]string{
						"io.kubernetes.job/type": "01cloud-schedule",
					},
				},
				Spec: batchv1.JobSpec{
					Template: corev1.PodTemplateSpec{
						ObjectMeta: metav1.ObjectMeta{
							Name:      schedule.Name,
							Namespace: schedule.Namespace,
							Annotations: map[string]string{
								"io.kubernetes.job/type": "01cloud-schedule",
							},
						},
						Spec: corev1.PodSpec{
							Containers:    container,
							RestartPolicy: corev1.RestartPolicyNever,
						},
					},
				},
			},
		},
	}
	return cronSpec
}
