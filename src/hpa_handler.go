package src

import (
	"01cloud-core/model"
	"01cloud-core/utils"
	"context"
	"fmt"
	"os"
	"reflect"

	"github.com/sirupsen/logrus"
	vpa1 "k8s.io/api/autoscaling/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	av1 "k8s.io/autoscaler/vertical-pod-autoscaler/pkg/apis/autoscaling.k8s.io/v1"
	vpaclient "k8s.io/autoscaler/vertical-pod-autoscaler/pkg/client/clientset/versioned"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

func ScaleVpa(clientset kubernetes.Interface, input *model.Environment) string {
	vpaclient, err := vpaClient(&input.Application.Cluster)
	if err != nil {
		logrus.Error("vpa-error", err)
	}
	ctx := context.Background()
	var updateMode av1.UpdateMode
	var values av1.ContainerControlledValues
	var mode av1.ContainerScalingMode
	if input.AutoScaler.VerticalPodAutoScaler.UpdateMode == "Auto" {
		// "Auto" is deprecated upstream and documented as equivalent to "Recreate".
		updateMode = av1.UpdateModeRecreate
	} else if input.AutoScaler.VerticalPodAutoScaler.UpdateMode == "Initial" {
		updateMode = av1.UpdateModeInitial
	} else {
		updateMode = av1.UpdateModeOff
	}
	if input.AutoScaler.VerticalPodAutoScaler.ControlledValues == "RequestsOnly" {
		values = av1.ContainerControlledValuesRequestsOnly
	} else {
		values = av1.ContainerControlledValuesRequestsAndLimits
	}
	if input.AutoScaler.VerticalPodAutoScaler.Mode == "Off" {
		mode = av1.ContainerScalingModeOff
	} else {
		mode = av1.ContainerScalingModeAuto
	}

	vpa := av1.VerticalPodAutoscaler{
		ObjectMeta: metav1.ObjectMeta{
			Name: utils.GetDeploymentName(input),
		},
		Spec: av1.VerticalPodAutoscalerSpec{
			TargetRef: &vpa1.CrossVersionObjectReference{
				Kind:       "Deployment",
				Name:       utils.GetDeploymentName(input),
				APIVersion: "apps/v1",
			},
			UpdatePolicy: &av1.PodUpdatePolicy{
				UpdateMode: &updateMode,
			},
			ResourcePolicy: &av1.PodResourcePolicy{
				ContainerPolicies: []av1.ContainerResourcePolicy{
					{
						ContainerName: "*",
						Mode:          &mode,
						MinAllowed: v1.ResourceList{
							"cpu":    resource.MustParse(fmt.Sprint(input.AutoScaler.VerticalPodAutoScaler.MinAllowedCpu) + "m"),
							"memory": resource.MustParse(fmt.Sprint(input.AutoScaler.VerticalPodAutoScaler.MinAllowedMemory) + "Mi"),
						},
						MaxAllowed: v1.ResourceList{
							"cpu":    resource.MustParse(fmt.Sprint(input.AutoScaler.VerticalPodAutoScaler.MaxAllowedCpu) + "m"),
							"memory": resource.MustParse(fmt.Sprint(input.AutoScaler.VerticalPodAutoScaler.MaxAllowedMemory) + "Mi"),
						},
						ControlledValues: &values,
					},
				},
			},
		},
	}
	if len(input.AutoScaler.VerticalPodAutoScaler.ControlledResources) != 0 {
		var resource []v1.ResourceName
		for _, value := range input.AutoScaler.VerticalPodAutoScaler.ControlledResources {
			res := v1.ResourceName(value)
			resource = append(resource, res)
		}
		vpa.Spec.ResourcePolicy.ContainerPolicies[0].ControlledResources = &resource
	}
	logrus.Info("dada", vpa.Spec.ResourcePolicy.ContainerPolicies[0].ControlledResources)
	logrus.Info("vpa-data", vpa)
	logrus.Info("min-max", vpa.Spec.ResourcePolicy.ContainerPolicies[0].MaxAllowed, vpa.Spec.ResourcePolicy.ContainerPolicies[0].MaxAllowed.Cpu())
	getVpa, err := vpaclient.AutoscalingV1().VerticalPodAutoscalers(utils.GetNamespace(input)).Get(ctx, utils.GetDeploymentName(input), metav1.GetOptions{})
	if err == nil {
		if !input.AutoScaler.Enabled {
			message := DeleteEnvironmentVpa(vpaclient, input)
			err := UpdateDeployment(clientset, input)
			if err != nil {
				logrus.Error("error occured while updating deployment :: ", err)
			}
			return message
		}
		vpa.ResourceVersion = getVpa.ResourceVersion
		_, err = vpaclient.AutoscalingV1().VerticalPodAutoscalers(utils.GetNamespace(input)).
			Update(ctx, &vpa, metav1.UpdateOptions{})
		if err != nil {
			logrus.Error(err)
			return "Error unable to install vpa"
		}
		return "Vpa updated"

	}
	if !input.AutoScaler.Enabled {
		return "Already Disabled vpa"
	}
	_, err = vpaclient.AutoscalingV1().VerticalPodAutoscalers(utils.GetNamespace(input)).
		Create(ctx, &vpa, metav1.CreateOptions{})
	if err != nil {
		logrus.Error("vpa install error", err)
		return "Error unable to install vpa"
	}
	logrus.Info("Installed vpa")
	return "Vpa installed"
}

func vpaClient(clusterConfig *model.Cluster) (*vpaclient.Clientset, error) {
	path := clusterConfig.ConfigPath
	if path != "" {
		if _, err := os.Stat(path); err != nil {
			return nil, fmt.Errorf("cluster config not exits. %s", path)
		}
	}
	config, err := clientcmd.BuildConfigFromFlags("", path)
	if err != nil {
		return nil, err
	}
	client, err := vpaclient.NewForConfig(config)
	return client, err
}

func ScaleEnvironment(clientset kubernetes.Interface, input *model.Environment) string {
	if input.AutoScaler == nil {
		return "Autoscaler not available"
	}
	if !IsEmptyStruct(input.AutoScaler.HorizontalPodAutoScaler) {
		scheduleDeployment(clientset, input)
		return ScaleHpa(clientset, input)
	}
	if !IsEmptyStruct(input.AutoScaler.VerticalPodAutoScaler) {
		return ScaleVpa(clientset, input)
	}
	return "environment scaled"
}
func ScaleHpa(clientset kubernetes.Interface, input *model.Environment) string {
	ctx := context.Background()
	hpa := &autoscalingv2.HorizontalPodAutoscaler{
		ObjectMeta: metav1.ObjectMeta{
			Name: utils.GetDeploymentName(input),
		},
		Spec: autoscalingv2.HorizontalPodAutoscalerSpec{
			MinReplicas: &input.AutoScaler.HorizontalPodAutoScaler.MinReplicas,
			MaxReplicas: input.AutoScaler.HorizontalPodAutoScaler.MaxReplicas,
			Metrics:     GetScaleMetrics(input.AutoScaler.HorizontalPodAutoScaler.Metrics),
			ScaleTargetRef: autoscalingv2.CrossVersionObjectReference{
				Kind:       "Deployment",
				Name:       utils.GetDeploymentName(input),
				APIVersion: "apps/v1",
			},
			Behavior: GetScaleBehaviour(&input.AutoScaler.HorizontalPodAutoScaler),
		},
	}
	_, err := clientset.AutoscalingV2().HorizontalPodAutoscalers(utils.GetNamespace(input)).Get(ctx, utils.GetDeploymentName(input), metav1.GetOptions{})
	if err == nil {
		if !input.AutoScaler.Enabled {
			message := DeleteEnvironmentHpa(clientset, input)
			err := UpdateDeployment(clientset, input)
			if err != nil {
				logrus.Error("error occured while updating deployment :: ", err)
			}
			return message
		}
		_, err = clientset.AutoscalingV2().HorizontalPodAutoscalers(utils.GetNamespace(input)).
			Update(ctx, hpa, metav1.UpdateOptions{})
		if err != nil {
			logrus.Error(err)
			return "Error unable to install hpa"
		}
		return "Hpa updated"
	}
	if !input.AutoScaler.Enabled {
		return "Already Disabled hpa"
	}
	_, err = clientset.AutoscalingV2().HorizontalPodAutoscalers(utils.GetNamespace(input)).
		Create(ctx, hpa, metav1.CreateOptions{})
	if err != nil {
		logrus.Error("hpa install error", err)
		return "Error unable to install hpa"
	}
	logrus.Info("Installed hpa")
	return "Hpa installed"
}

func scheduleDeployment(clientset kubernetes.Interface, input *model.Environment) {
	ctx := context.Background()
	deployName := fmt.Sprintf("%s-%s", utils.GetReleaseId(input), input.Application.Plugin.Name)
	deploy, err := clientset.AppsV1().Deployments(utils.GetNamespace(input)).Get(ctx, deployName, metav1.GetOptions{})
	if err != nil {
		logrus.Error(err)
	}
	scheduling := input.AutoScaler.AdvancedScheduling
	var whenUnsatisfiable v1.UnsatisfiableConstraintAction = v1.UnsatisfiableConstraintAction(scheduling.WhenUnsatisfiable)
	if len(deploy.Spec.Template.Spec.TopologySpreadConstraints) == 0 {
		topology := v1.TopologySpreadConstraint{
			MaxSkew:           scheduling.MaxSkew,
			TopologyKey:       scheduling.TopologyKey,
			WhenUnsatisfiable: whenUnsatisfiable,
			LabelSelector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					scheduling.LabelSelector.Key: scheduling.LabelSelector.Value},
			},
		}
		if scheduling.MinDomains != 0 {
			topology.MinDomains = &scheduling.MinDomains
		}
		if len(scheduling.MatchLabelKeys) != 0 {
			topology.MatchLabelKeys = scheduling.MatchLabelKeys
		}
		if scheduling.NodeAffinityPolicy != "" {
			var affinityPolicy v1.NodeInclusionPolicy = v1.NodeInclusionPolicy(scheduling.NodeAffinityPolicy)
			topology.NodeAffinityPolicy = &affinityPolicy
		}
		if scheduling.NodeTaintPolicy != "" {
			var taintsPolicy v1.NodeInclusionPolicy = v1.NodeInclusionPolicy(scheduling.NodeTaintPolicy)
			topology.NodeTaintsPolicy = &taintsPolicy
		}
		deploy.Spec.Template.Spec.TopologySpreadConstraints = append(deploy.Spec.Template.Spec.TopologySpreadConstraints, topology)
		deploy.Spec.Template.Spec.Affinity = nil
		_, err = clientset.AppsV1().Deployments(utils.GetNamespace(input)).Update(context.Background(), deploy, metav1.UpdateOptions{})
		if err != nil {
			logrus.Error("deployment-hpa issue", err)
		}
	}
}

func DeleteEnvironmentHpa(clientset kubernetes.Interface, input *model.Environment) string {
	ctx := context.Background()
	err := clientset.AutoscalingV2().HorizontalPodAutoscalers(utils.GetNamespace(input)).
		Delete(ctx, utils.GetDeploymentName(input), metav1.DeleteOptions{})
	if err != nil {
		logrus.Error("Error unable to delete hpa :: ", err)
	}
	return "Hpa deleted"
}

func DeleteEnvironmentVpa(vpaclient *vpaclient.Clientset, input *model.Environment) string {
	ctx := context.Background()
	err := vpaclient.AutoscalingV1().VerticalPodAutoscalers(utils.GetNamespace(input)).
		Delete(ctx, utils.GetDeploymentName(input), metav1.DeleteOptions{})
	if err != nil {
		logrus.Error("Error unable to delete vpa :: ", err)
	}
	return "Vpa deleted"
}

func GetHpa(clientset kubernetes.Interface, input *model.Environment) (*autoscalingv2.HorizontalPodAutoscaler, error) {
	ctx := context.Background()
	return clientset.AutoscalingV2().HorizontalPodAutoscalers(utils.GetNamespace(input)).
		Get(ctx, utils.GetDeploymentName(input), metav1.GetOptions{})
}

func GetScaleBehaviour(podScaler *model.HorizontalPodAutoScaler) *autoscalingv2.HorizontalPodAutoscalerBehavior {
	logrus.Info("podscaler data", podScaler)
	if podScaler == nil || (podScaler.ScaleUpRule == model.ScalingRules{} || podScaler.ScaleDownRule == model.ScalingRules{}) {
		logrus.Info("podscaler nil")
		return nil
	}
	hpaUpPolicyType := autoscalingv2.PercentScalingPolicy
	if podScaler.ScaleUpRule.Type == "Pods" {
		hpaUpPolicyType = autoscalingv2.PodsScalingPolicy
	}

	hpaDownPolicyType := autoscalingv2.PercentScalingPolicy
	if podScaler.ScaleDownRule.Type == "Percent" {
		hpaUpPolicyType = autoscalingv2.PodsScalingPolicy
	}

	return &autoscalingv2.HorizontalPodAutoscalerBehavior{
		ScaleUp: &autoscalingv2.HPAScalingRules{
			StabilizationWindowSeconds: &podScaler.ScaleUpRule.AverageTraffic,
			Policies: []autoscalingv2.HPAScalingPolicy{{
				Type:          hpaUpPolicyType,
				Value:         podScaler.ScaleUpRule.Value,
				PeriodSeconds: podScaler.ScaleUpRule.TimeInterval,
			}},
		},
		ScaleDown: &autoscalingv2.HPAScalingRules{
			StabilizationWindowSeconds: &podScaler.ScaleDownRule.AverageTraffic,
			Policies: []autoscalingv2.HPAScalingPolicy{{
				Type:          hpaDownPolicyType,
				Value:         podScaler.ScaleDownRule.Value,
				PeriodSeconds: podScaler.ScaleDownRule.TimeInterval,
			}},
		},
	}
}

func GetScaleMetrics(metrics []model.ScaleMetric) []autoscalingv2.MetricSpec {
	var resourceMetrics []autoscalingv2.MetricSpec
	for i := range metrics {
		m := metrics[i]
		averageUtilization := m.AverageUtilization * 10
		metric := autoscalingv2.MetricSpec{
			Type: "Resource",
			Resource: &autoscalingv2.ResourceMetricSource{
				Name: v1.ResourceName(m.Name),
				Target: autoscalingv2.MetricTarget{
					Type:               "Utilization",
					AverageUtilization: &averageUtilization,
				},
			},
		}
		resourceMetrics = append(resourceMetrics, metric)
	}
	return resourceMetrics
}

func UpdateDeployment(clientset kubernetes.Interface, input *model.Environment) error {
	result, err := clientset.AppsV1().Deployments(utils.GetNamespace(input)).Get(context.Background(), utils.GetDeploymentName(input), metav1.GetOptions{})
	if err != nil {
		return err
	}
	*result.Spec.Replicas = 1
	_, err = clientset.AppsV1().Deployments(utils.GetNamespace(input)).Update(context.Background(), result, metav1.UpdateOptions{})
	if err != nil {
		return err
	}
	return nil
}

func IsEmptyStruct(s interface{}) bool {
	return reflect.DeepEqual(s, reflect.Zero(reflect.TypeOf(s)).Interface())
}
