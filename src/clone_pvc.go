package src

import (
	"01cloud-core/model"
	"01cloud-core/src/storage"
	"01cloud-core/utils"
	"01cloud-core/utils/constants"
	"context"
	"errors"
	"time"

	vs1 "github.com/kubernetes-csi/external-snapshotter/client/v6/apis/volumesnapshot/v1"
	snapshot "github.com/kubernetes-csi/external-snapshotter/client/v6/clientset/versioned"
	"github.com/sirupsen/logrus"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

type ExternalSnapshot struct {
	clientset      *kubernetes.Clientset
	snapshotClient *snapshot.Clientset
}

func newExternalSnapshot(kubeConfigPath string) (*ExternalSnapshot, error) {
	config, err := clientcmd.BuildConfigFromFlags("", kubeConfigPath)
	if err != nil {
		return nil, err
	}
	kubeClient, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, err
	}
	snapshotClient, err := snapshot.NewForConfig(config)
	if err != nil {
		return nil, err
	}
	return &ExternalSnapshot{kubeClient, snapshotClient}, nil
}

func ClonePVC(ctx context.Context, env *model.Environment) error {
	es, err := newExternalSnapshot(env.Application.Cluster.ConfigPath)
	if err != nil {
		return err
	}
	input := model.CloneInput{
		SourceNamespace:      getNamespace(env),
		DestinationNamespace: utils.GetNamespace(env),
	}
	sourcePVC, _ := es.listNamespacePVC(ctx, input.SourceNamespace)
	if len(sourcePVC) == 0 {
		return nil
	}
	logrus.Info("source pvc :: ", sourcePVC)
	if env.ServiceType != 0 {
		createStorage(es.clientset, env)
		time.Sleep(5 * time.Second)
	}
	sourceVolumeSnapShot := []string{}
	destPVC, _ := es.listNamespacePVC(ctx, input.DestinationNamespace)
	for _, pvc := range sourcePVC {
		svs, err := es.createSourceVolumeSnapshot(ctx, pvc)
		if err != nil {
			return err
		}
		sourceVolumeSnapShot = append(sourceVolumeSnapShot, svs.Name)
		logrus.Info("Source VolumeSnapshot :: ", svs, input)
	}
	err = es.waitUntil(ctx, "snapshot", input.SourceNamespace, "")
	if err != nil {
		return err
	}
	destVolumeSnapShot := []string{}
	for index, pvc := range sourcePVC {
		input.Name = pvc.Name
		input.DestName = destPVC[index].Name
		dvs, err := es.getDestinationVolumeSnapshot(ctx, input)
		if err != nil {
			return err
		}
		for _, dest := range dvs {
			destVolumeSnapShot = append(destVolumeSnapShot, dest.Name)
		}
		logrus.Info("Destination VolumeSnapshot :: ", dvs)
	}
	err = es.waitUntil(ctx, "snapshot", input.DestinationNamespace, "")
	if err != nil {
		return err
	}

	//Down Environment
	err = es.downDestinationEnv(ctx, input.DestinationNamespace)
	if err != nil {
		return err
	}
	//Destianation Restore Procedure
	for _, dpvc := range destPVC {
		input.DestName = dpvc.Name
		input.DestinationNamespace = dpvc.Namespace

		err = es.deleteDestPVC(ctx, dpvc.Namespace, dpvc.Name)
		if err != nil {
			logrus.Error("Delete destination pvc error :: ", err)
			continue
		}
	}
	err = es.waitUntil(ctx, "pvc-del", input.DestinationNamespace, "")
	if err != nil {
		return err
	}
	for _, dpvc := range destPVC {
		input.DestName = dpvc.Name
		input.DestinationNamespace = dpvc.Namespace

		//Restore destination pvc from volumesnapshot
		err = es.restoreVolumeSnapshot(ctx, input)
		if err != nil {
			logrus.Error("Restore destination pvc error :: ", err)
			continue
		}

	}

	err = es.waitUntil(ctx, "pvc", input.DestinationNamespace, "")
	if err != nil {
		return err
	}

	//Up Environment
	err = es.upDestinationEnv(ctx, input.DestinationNamespace)
	if err != nil {
		return err
	}

	err = es.deleteVolumeSnapshots(ctx, input.DestinationNamespace, destVolumeSnapShot)
	if err != nil {
		logrus.Error("error deleting destination volumesnapshot :: ", err)
	}

	err = es.deleteVolumeSnapshots(ctx, input.SourceNamespace, sourceVolumeSnapShot)
	if err != nil {
		logrus.Error("error deleting source volumesnapshot :: ", err)
	}
	return nil
}

func (es *ExternalSnapshot) createSourceVolumeSnapshot(ctx context.Context, pvc corev1.PersistentVolumeClaim) (*vs1.VolumeSnapshot, error) {
	vs, err := getSourceVolumeSnapshot(pvc)
	if err != nil {
		return nil, err
	}
	data, err := es.snapshotClient.SnapshotV1().VolumeSnapshots(pvc.Namespace).Get(ctx, vs.Name, metav1.GetOptions{})
	if err != nil {
		createdData, err := es.snapshotClient.SnapshotV1().VolumeSnapshots(pvc.Namespace).Create(ctx, vs, metav1.CreateOptions{})
		if err != nil {
			logrus.Error("Error while creating volumesnapshot :: ", err)
			return nil, err
		}
		time.Sleep(5 * time.Second)
		return createdData, nil
	}
	return data, nil
}

func (es *ExternalSnapshot) getDestinationVolumeSnapshotContetnt(ctx context.Context, input model.CloneInput) ([]*vs1.VolumeSnapshotContent, error) {
	var dataList []*vs1.VolumeSnapshotContent
	vscList, err := es.snapshotClient.SnapshotV1().VolumeSnapshotContents().List(ctx, metav1.ListOptions{})
	if err != nil {
		logrus.Error("error listing volume snapshot content :: ", err)
		return nil, err
	}
	for _, vsc := range vscList.Items {
		if vsc.Spec.VolumeSnapshotRef.Name == input.Name {
			logrus.Infof("snaphost content Status :: %v", vsc)
			if vsc.Status != nil && vsc.Status.SnapshotHandle != nil {
				logrus.Infof("snaphost handle :: %v", *vsc.Status.SnapshotHandle)
				input.SnapshotHandle = vsc.Status.SnapshotHandle
			}
			vsc, err := getVolumeSnapshotContent(input)
			if err != nil {
				logrus.Error(err)
				continue
			}
			//Create another volumesnapshotcontent
			data, err := es.snapshotClient.SnapshotV1().VolumeSnapshotContents().Create(ctx, vsc, metav1.CreateOptions{})
			if err != nil {
				logrus.Error("Error while creating volumesnapshot :: ", err)
				continue
			}
			err = es.waitUntil(ctx, "snapshotcontent", vsc.Namespace, vsc.Name)
			if err != nil {
				return nil, err
			}
			dataList = append(dataList, data)
		}
	}
	return dataList, nil
}

func (es *ExternalSnapshot) getDestinationVolumeSnapshot(ctx context.Context, input model.CloneInput) ([]*vs1.VolumeSnapshot, error) {
	var vsList []*vs1.VolumeSnapshot
	vscList, err := es.getDestinationVolumeSnapshotContetnt(ctx, input)
	if err != nil {
		logrus.Error("error listing vsc :: ", err)
		return nil, err
	}
	for _, vsc := range vscList {
		vs, err := getDestinationVolumeSnapshot(input, vsc.Name)
		if err != nil {
			logrus.Error("error getting dest volume snapshot :: ", err)
			continue
		}
		data, err := es.snapshotClient.SnapshotV1().VolumeSnapshots(input.DestinationNamespace).Create(ctx, vs, metav1.CreateOptions{})
		if err != nil {
			logrus.Error("Error while creating volumesnapshot :: ", err)
			continue
		}
		logrus.Info("vlist", data)
		vsList = append(vsList, data)
	}
	return vsList, nil
}

func (es *ExternalSnapshot) restoreVolumeSnapshot(ctx context.Context, input model.CloneInput) error {
	pvc, err := getRestorePVC(input)
	if err != nil {
		return err
	}
	data, err := es.clientset.CoreV1().PersistentVolumeClaims(input.DestinationNamespace).Create(ctx, pvc, metav1.CreateOptions{})
	if err != nil {
		return err
	}
	logrus.Debugf("volume snapshot data :: %v", data)
	return nil
}

// func (es *ExternalSnapshot) getDestinationVolumeSnapshotList(ctx context.Context, input model.CloneInput) (*vs1.VolumeSnapshotList, error) {
// 	data, err := es.snapshotClient.SnapshotV1().VolumeSnapshots(input.DestinationNamespace).List(ctx, metav1.ListOptions{})
// 	if err != nil {
// 		return nil, err
// 	}
// 	return data, nil
// }

func (es *ExternalSnapshot) deleteDestPVC(ctx context.Context, namespace, name string) error {
	//Get peristentvolumeclaim and delete if it exists
	pvc, err := es.clientset.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, name, metav1.GetOptions{})
	if err == nil {
		err = es.clientset.CoreV1().PersistentVolumeClaims(namespace).Delete(ctx, pvc.Name, metav1.DeleteOptions{})
		if err != nil {
			logrus.Error("error while deleting pvc :: ", err)
		}
	}
	return nil
}

func (es *ExternalSnapshot) deleteVolumeSnapshots(ctx context.Context, namespace string, names []string) error {
	for _, name := range names {
		vs, err := es.snapshotClient.SnapshotV1().VolumeSnapshots(namespace).Get(ctx, name, metav1.GetOptions{})
		if err == nil {
			err = es.snapshotClient.SnapshotV1().VolumeSnapshots(namespace).Delete(ctx, vs.Name, metav1.DeleteOptions{})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (es *ExternalSnapshot) downDestinationEnv(ctx context.Context, namespace string) error {
	//get deployment list and update replicas
	deploys, err := es.clientset.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}
	for _, deploy := range deploys.Items {
		deploy.Spec.Replicas = ptrInt(0)
		_, err = es.clientset.AppsV1().Deployments(namespace).Update(ctx, &deploy, metav1.UpdateOptions{})
		if err != nil {
			logrus.Error("Error to down deployment :: ", err)
		}
	}
	err = es.waitUntil(ctx, "deployment", namespace, "")
	if err != nil {
		return err
	}

	//get statefulset list and update replicas
	stsList, err := es.clientset.AppsV1().StatefulSets(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}
	for _, sts := range stsList.Items {
		sts.Spec.Replicas = ptrInt(0)
		_, err = es.clientset.AppsV1().StatefulSets(namespace).Update(ctx, &sts, metav1.UpdateOptions{})
		if err != nil {
			logrus.Error("Error to down statefulset :: ", err)
		}
	}
	err = es.waitUntil(ctx, "sts", namespace, "")
	if err != nil {
		return err
	}
	return nil
}

func (es *ExternalSnapshot) upDestinationEnv(ctx context.Context, namespace string) error {
	//get deployment list and update replicas
	deploys, err := es.clientset.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}
	for _, deploy := range deploys.Items {
		deploy.Spec.Replicas = ptrInt(1)
		_, err = es.clientset.AppsV1().Deployments(namespace).Update(ctx, &deploy, metav1.UpdateOptions{})
		if err != nil {
			logrus.Error("Error to up deployment :: ", err)
		}
	}

	//get statefulset list and update replicas
	stsList, err := es.clientset.AppsV1().StatefulSets(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return err
	}
	for _, sts := range stsList.Items {
		sts.Spec.Replicas = ptrInt(1)
		_, err = es.clientset.AppsV1().StatefulSets(namespace).Update(ctx, &sts, metav1.UpdateOptions{})
		if err != nil {
			logrus.Error("Error to up statefulset :: ", err)
		}
	}
	return nil
}

func (es *ExternalSnapshot) listNamespacePVC(ctx context.Context, namespace string) ([]corev1.PersistentVolumeClaim, error) {
	data, err := es.clientset.CoreV1().PersistentVolumeClaims(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	return data.Items, nil
}

// func (es *ExternalSnapshot) getDestVolumeSnapshot(ctx context.Context, namespace, name string) (*vs1.VolumeSnapshot, error) {
// 	data, err := es.snapshotClient.SnapshotV1().VolumeSnapshots(namespace).Get(ctx, name, metav1.GetOptions{})
// 	if err != nil {
// 		return nil, err
// 	}
// 	return data, nil
// }

func createStorage(kubeClient kubernetes.Interface, env *model.Environment) {
	for _, EnvStorage := range env.Storage {
		logrus.Debugf("storage :: %v", EnvStorage)
		storageModel := &model.StorageEnvironment{
			Env:     *env,
			Storage: EnvStorage,
		}
		client := storage.New(storageModel)
		err := client.CreateStorage(kubeClient)
		if err != nil {
			logrus.Error("created storage error :: ", err)
		}
	}
}

func getSourceVolumeSnapshot(pvc corev1.PersistentVolumeClaim) (*vs1.VolumeSnapshot, error) {
	vs := &vs1.VolumeSnapshot{
		ObjectMeta: metav1.ObjectMeta{
			Name:      pvc.Name,
			Namespace: pvc.Namespace,
		},
		Spec: vs1.VolumeSnapshotSpec{
			VolumeSnapshotClassName: stringPointer(constants.VolumeSnapshotClassName),
			Source: vs1.VolumeSnapshotSource{
				PersistentVolumeClaimName: &pvc.Name,
			},
		},
	}
	return vs, nil
}

func getVolumeSnapshotContent(input model.CloneInput) (*vs1.VolumeSnapshotContent, error) {
	var sourceVolumeMode corev1.PersistentVolumeMode = corev1.PersistentVolumeFilesystem
	vscon := &vs1.VolumeSnapshotContent{
		ObjectMeta: metav1.ObjectMeta{
			Name: input.Name,
		},
		Spec: vs1.VolumeSnapshotContentSpec{
			DeletionPolicy: "Delete",
			Driver:         constants.VolumeSnapshotDriver,
			Source: vs1.VolumeSnapshotContentSource{
				SnapshotHandle: input.SnapshotHandle,
			},
			SourceVolumeMode: &sourceVolumeMode,
			VolumeSnapshotRef: corev1.ObjectReference{
				Name:      input.DestName,
				Namespace: input.DestinationNamespace,
			},
		},
	}
	return vscon, nil
}

func getDestinationVolumeSnapshot(input model.CloneInput, vscName string) (*vs1.VolumeSnapshot, error) {
	vs := &vs1.VolumeSnapshot{
		ObjectMeta: metav1.ObjectMeta{
			Name:      input.DestName,
			Namespace: input.DestinationNamespace,
		},
		Spec: vs1.VolumeSnapshotSpec{
			Source: vs1.VolumeSnapshotSource{
				VolumeSnapshotContentName: stringPointer(vscName),
			},
		},
	}
	return vs, nil
}

func getRestorePVC(input model.CloneInput) (*corev1.PersistentVolumeClaim, error) {
	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{
			Name:      input.DestName,
			Namespace: input.DestinationNamespace,
		},
		Spec: corev1.PersistentVolumeClaimSpec{
			DataSource: &corev1.TypedLocalObjectReference{
				Kind:     "VolumeSnapshot",
				APIGroup: stringPointer("snapshot.storage.k8s.io"),
				Name:     input.DestName,
			},
			AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
			Resources: corev1.VolumeResourceRequirements{
				Requests: corev1.ResourceList{
					corev1.ResourceStorage: resource.MustParse("1Gi"),
				},
			},
		},
	}
	return pvc, nil
}

func getNamespace(env *model.Environment) string {
	oldEnv := &model.Environment{
		ID:            uint(env.CloneEnvironment.OldEnvId),
		ApplicationID: env.ApplicationID,
		ParentID:      env.ParentID,
		Parent:        env.Parent,
		Operators:     env.Operators,
	}
	return utils.GetNamespace(oldEnv)
}

func ptrInt(r int32) *int32 {
	return &r
}

func (es *ExternalSnapshot) waitUntil(ctx context.Context, types, namespace, name string) error {
	loopCount := 0
	for {
		time.Sleep(5 * time.Second)
		logrus.Infof("loop-count:: %d types %s", loopCount, types)
		if loopCount >= 12 {
			return errors.New("maximum retries reached")
		}
		switch types {
		case "snapshot":
			if name != "" {
				data, err := es.snapshotClient.SnapshotV1().VolumeSnapshots(namespace).Get(ctx, name, metav1.GetOptions{})
				if err != nil {
					return err
				}
				if !*data.Status.ReadyToUse {
					loopCount++
					continue
				}
				return nil
			}
			data, err := es.snapshotClient.SnapshotV1().VolumeSnapshots(namespace).List(ctx, metav1.ListOptions{})
			if err != nil {
				return err
			}
			for i, j := range data.Items {
				if !*j.Status.ReadyToUse {
					loopCount++
					break
				}
				if len(data.Items) == i+1 {
					return nil
				}
			}
		case "pvc":
			data, err := es.clientset.CoreV1().PersistentVolumeClaims(namespace).List(ctx, metav1.ListOptions{})
			if err != nil {
				return err
			}
			for i, j := range data.Items {
				if j.Status.Phase == "Pending" {
					loopCount++
					break
				}
				if len(data.Items) == i+1 {
					return nil
				}
			}
		case "pvc-del":
			if name != "" {
				_, err := es.clientset.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, name, metav1.GetOptions{})
				if err != nil {
					return nil
				}
				loopCount++
				continue
			}
			data, err := es.clientset.CoreV1().PersistentVolumeClaims(namespace).List(ctx, metav1.ListOptions{})
			if err != nil {
				return err
			}
			if len(data.Items) == 0 {
				return nil
			}
			loopCount++
			continue
		case "deployment":
			data, err := es.clientset.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{})
			if err != nil {
				return err
			}
			for i, j := range data.Items {
				if j.Status.Conditions[0].Status == "false" {
					loopCount++
					break
				}
				if len(data.Items) == i+1 {
					return nil
				}
			}
		case "sts":
			data, err := es.clientset.AppsV1().StatefulSets(namespace).List(ctx, metav1.ListOptions{})
			if err != nil {
				return err
			}
			for i, j := range data.Items {
				if j.Status.ReadyReplicas != j.Status.Replicas {
					loopCount++
					break
				}
				if len(data.Items) == i+1 {
					return nil
				}
			}
		case "snapshotcontent":
			if name != "" {
				data, err := es.snapshotClient.SnapshotV1().VolumeSnapshotContents().Get(ctx, name, metav1.GetOptions{})
				if err != nil {
					return err
				}
				if !*data.Status.ReadyToUse {
					loopCount++
					continue
				}
				return nil
			}
		}
	}
}
