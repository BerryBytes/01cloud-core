package src

import (
	"fmt"

	"01cloud-core/model"
)

func setResources(defaultYaml map[string]interface{}, input *model.Environment) {
	if _, ok := defaultYaml["replicaCount"]; ok {
		println(input.Replicas)
		defaultYaml["replicaCount"] = input.Replicas
	}
	if _, ok := defaultYaml["resources"]; ok {
		memory := input.Resource.Memory / 10
		cpu := input.Resource.Cores / 10
		if memory > 20 {
			memory = 20
		}
		if cpu > 20 {
			cpu = 20
		}
		defaultYaml["resources"].(map[string]interface{})["requests"].(map[string]interface{})["memory"] = fmt.Sprintf("%dMi", memory)
		defaultYaml["resources"].(map[string]interface{})["requests"].(map[string]interface{})["cpu"] = fmt.Sprintf("%dm", cpu)
		if _, ok := defaultYaml["resources"].(map[string]interface{})["limits"]; ok {
			defaultYaml["resources"].(map[string]interface{})["limits"].(map[string]interface{})["memory"] = fmt.Sprintf("%dMi", input.Resource.Memory)
			defaultYaml["resources"].(map[string]interface{})["limits"].(map[string]interface{})["cpu"] = fmt.Sprintf("%dm", input.Resource.Cores)
		}
	}
}
