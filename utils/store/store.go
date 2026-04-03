package store

import (
	"01cloud-core/model"
	"01cloud-core/utils"

	store "github.com/berrybytes/01cloud-store"
	"github.com/sirupsen/logrus"
)

func DeleteStoreData(sClient store.StoreInterface, input *model.Environment) error {
	namespace := utils.GetNamespace(input)
	ciNamespace := utils.GetCiNamespace(input)
	err := sClient.ReleaseInfo().DeleteReleaseMeta(utils.GetReleaseId(input))
	if err != nil {
		logrus.Debug(err)
	}
	err = sClient.PodState().DeletePodData(namespace)
	if err != nil {
		logrus.Debug(err)
	}
	sClient.PodState().DeletePodState(namespace)
	err = sClient.Event().DeleteEventData(namespace)
	if err != nil {
		logrus.Debug(err)
	}
	if input.Application.ServiceType == 1 {
		err = sClient.CIWOrkflow().DeleteCIWorkflow(ciNamespace)
		if err != nil {
			logrus.Debug(err)
		}
		err = sClient.CIWOrkflow().DeleteCIPodData(ciNamespace)
		if err != nil {
			logrus.Debug(err)
		}
		err = sClient.CIMetric().DeleteMetrics(ciNamespace)
		if err != nil {
			logrus.Debug(err)
		}
	}
	err = sClient.EnvironmentLog().DeleteEnvironmentLogs(namespace)
	if err != nil {
		logrus.Debug(err)
	}
	err = sClient.ReleaseInfo().DeleteRevison(namespace)
	if err != nil {
		logrus.Debug(err)
	}
	err = sClient.CronJob().DeleteCronJobByNamespace(namespace)
	if err != nil {
		logrus.Debug(err)
	}
	err = sClient.CronJob().DeleteCronJobLogsByNamespace(namespace)
	if err != nil {
		logrus.Debug(err)
	}
	err = sClient.Service().DeleteServiceData(namespace)
	if err != nil {
		logrus.Debug(err)
	}
	err = sClient.Certificate().DeleteCertificateDetail(namespace)
	if err != nil {
		logrus.Debug(err)
	}
	return nil
}
