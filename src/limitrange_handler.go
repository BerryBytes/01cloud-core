package src

import (
	"01cloud-core/model"
	"01cloud-core/utils"
	"context"
	"fmt"

	log "github.com/sirupsen/logrus"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func CreateUpdateLimitRange(clientset kubernetes.Interface, input *model.Environment) string {
	ctx := context.Background()
	maxMemory := uint64(input.Application.Project.Subscription.Memory)
	maxCpu := uint64(input.Application.Project.Subscription.Cores)
	max := getResourceList(maxCpu, maxMemory, 0)
	min := getResourceList(1, 1, 0)
	maxLimitRequestRatio := v1.ResourceList{}
	resourceQuota := newResourceQuota(input)
	_, err := clientset.CoreV1().ResourceQuotas(utils.GetNamespace(input)).Get(ctx, utils.GetNamespace(input), metav1.GetOptions{})
	if err != nil {
		_, err := clientset.CoreV1().ResourceQuotas(utils.GetNamespace(input)).Create(ctx, resourceQuota, metav1.CreateOptions{})
		if err != nil {
			return err.Error()
		}
	} else {
		_, err := clientset.CoreV1().ResourceQuotas(utils.GetNamespace(input)).Update(ctx, resourceQuota, metav1.UpdateOptions{})
		if err != nil {
			return err.Error()
		}
	}
	//Namespace Limit Ranges
	limitRange := newLimitRange(utils.GetNamespace(input), v1.LimitTypePod,
		min, max,
		maxLimitRequestRatio)
	_, err = clientset.CoreV1().LimitRanges(utils.GetNamespace(input)).Get(ctx, utils.GetNamespace(input), metav1.GetOptions{})
	if err != nil {
		_, err := clientset.CoreV1().LimitRanges(utils.GetNamespace(input)).Create(ctx, limitRange, metav1.CreateOptions{})
		if err == nil {
			return "Limit range created"
		}
	} else {
		_, err := clientset.CoreV1().LimitRanges(utils.GetNamespace(input)).Update(ctx, limitRange, metav1.UpdateOptions{})
		if err == nil {
			return "Limit range created"
		}
	}
	return "Unable to create limit range"
}

func DeleteLimitRange(clientset kubernetes.Interface, input *model.Environment) string {
	ctx := context.Background()
	err := clientset.CoreV1().LimitRanges(utils.GetNamespace(input)).Delete(ctx, utils.GetNamespace(input), metav1.DeleteOptions{})
	if err != nil {
		log.Error("Error unable to delete limit range", err)
	}
	return "Limit range deleted"
}

func getResourceList(cpu, memory uint64, resourceStorage uint64) v1.ResourceList {
	res := v1.ResourceList{}
	if cpu != 0 {
		res[v1.ResourceCPU] = resource.MustParse(fmt.Sprintf("%d%s", cpu, "m"))
	}
	if memory != 0 {
		res[v1.ResourceMemory] = resource.MustParse(fmt.Sprintf("%d%s", memory, "Mi"))
	}
	if resourceStorage != 0 {
		res[v1.ResourceStorage] = resource.MustParse(fmt.Sprintf("%d%s", resourceStorage, "Mi"))
	}
	return res
}

func newLimitRange(name string, limitType v1.LimitType,
	min, max,
	maxLimitRequestRatio v1.ResourceList) *v1.LimitRange {
	return &v1.LimitRange{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
		},
		Spec: v1.LimitRangeSpec{
			Limits: []v1.LimitRangeItem{
				{
					Type:                 limitType,
					Min:                  min,
					Max:                  max,
					MaxLimitRequestRatio: maxLimitRequestRatio,
				},
			},
		},
	}
}

func newResourceQuota(input *model.Environment) *v1.ResourceQuota {
	subscription := input.Application.Project.Subscription
	return &v1.ResourceQuota{
		ObjectMeta: metav1.ObjectMeta{
			Name:      utils.GetNamespace(input),
			Namespace: utils.GetNamespace(input),
		},
		Spec: v1.ResourceQuotaSpec{
			Hard: resourceQuotaGenerator(subscription),
		},
	}
}

func resourceQuotaGenerator(subscription *model.Subscription) v1.ResourceList {
	res := v1.ResourceList{}
	if subscription.Cores != 0 {
		res[v1.ResourceCPU] = resource.MustParse(fmt.Sprintf("%d%s", subscription.Cores, "m"))
	}
	if subscription.Memory != 0 {
		res[v1.ResourceMemory] = resource.MustParse(fmt.Sprintf("%d%s", subscription.Memory, "Mi"))
	}
	//if subscription.DiskSpace != 0 {
	//	res[v1.ResourceStorage] = resource.MustParse(fmt.Sprintf("%d%s", subscription.DiskSpace, "Mi"))
	//}
	for key, value := range subscription.ResourceList {
		if key == "" || value == "" || key == "cpu" || key == "memory" || key == "storage" {
			continue
		}
		res[v1.ResourceName(key)] = resource.MustParse(value)

	}
	return res
}
