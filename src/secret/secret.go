package secret

import (
	"context"

	"01cloud-core/utils/constants"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

type ImageRegistry struct {
	ImageRepoUsername string
	ImageRepoRegion   string
	ImageRepoPassword string
	ImageRepoProvider string
	ImageRepoService  string
}

func GetSecret(ctx context.Context, clientSet *kubernetes.Clientset, namespace string) (*ImageRegistry, error) {
	secret, err := clientSet.CoreV1().Secrets(namespace).Get(ctx, "aws", metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	region := secret.Data["region"]
	service := secret.Data["registry_server"]
	return &ImageRegistry{
		ImageRepoProvider: constants.EKS,
		ImageRepoService:  string(service),
		ImageRepoRegion:   string(region),
	}, nil
}

func GetExternalSecret(ctx context.Context, clientSet *kubernetes.Clientset, namespace string, secretName string) (map[string][]byte, error) {
	secret, err := clientSet.CoreV1().Secrets(namespace).Get(ctx, secretName, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	return secret.Data, nil

}
