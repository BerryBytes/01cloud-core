package main

import (
	"01cloud-core/src/apprepository"
	"01cloud-core/src/filemanager"
	"01cloud-core/src/operator"
	"01cloud-core/src/storage"
	"01cloud-core/utils"
	"net/http"
	_ "net/http/pprof"
	"os"

	log "github.com/sirupsen/logrus"

	connection "01cloud-core/src"
	"01cloud-core/src/cronjob"
	"01cloud-core/src/initcontainer"
	"01cloud-core/src/loadbalancer"

	"01cloud-core/utils/constants"

	"github.com/joho/godotenv"

	helperV2 "01cloud-core/utils/helper"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatalf("Error getting env, not coming through %v", err)
	} else {
		log.Info("We are getting the env values")
	}
	logLevel := log.InfoLevel
	if os.Getenv("DEBUG") == "true" {
		logLevel = log.DebugLevel
	}
	log.SetLevel(logLevel)
	//bugsnag.Configure(bugsnag.Configuration{
	//	APIKey: os.Getenv("BUGSNAG_KEY"),
	//	// The import paths for the Go packages containing your source files
	//	ProjectPackages: []string{"main", "01cloud-core", "github.com/berrybytes/01cloud-core"},
	//})
	queue, err := helperV2.NewQueue().GetQueue()
	if err != nil {
		log.Fatalf("Error getting queue: %v", err)
	}

	ch := make(chan bool)
	functionEnvList := map[string]func(interface{}) error{
		constants.CreateRelease:             connection.CreateRelease,
		constants.RollbackRelease:           connection.RollbackRelease,
		constants.UpgradeRelease:            connection.UpgradeRelease,
		constants.DestroyRelease:            connection.DestroyRelease,
		constants.UpdateEnvironmentState:    connection.UpdateEnvironmentState,
		constants.ActiveDeactiveEnvironment: connection.ActiveDeactiveEnvironment,
		constants.CheckPackageStatus:        connection.UpdatePackageStatusByEnvironment,
		constants.ScheduleEnvironment:       connection.SchedulEnvironment,
		constants.ListRevision:              connection.ListRevisions,
		constants.FileManager:               filemanager.EnableDisableFileManager,
		constants.UnInstallAddOn:            connection.UninstallAddOn,
		constants.InstallAddOn:              connection.InstallAddOn,
		constants.AddonExternalURL:          connection.AddonExternalURL,
		constants.EnvironmentExternalURL:    connection.EnvironmentExternalURL,
		constants.WhitelistedIPS:            connection.UpdateEnvironmentIpWhitelist,
		constants.FetchPackageStatus:        connection.UpdatePackageStatus,
		//Loadbalancer
		constants.FetchLoadBalancerStatus: func(i interface{}) error {
			client := loadbalancer.New(utils.GetLB(i))
			return client.UpdateLoadBalancerStatus(client.GetConfig())
		},
		constants.CreateLoadBalancer: func(i interface{}) error {
			return loadbalancer.New(utils.GetLB(i)).CreateLoadBalancer()
		},
		constants.DestroyLoadBalancer: func(i interface{}) error {
			return loadbalancer.New(utils.GetLB(i)).DeleteLoadBalancer()
		},
		//InitContainer
		constants.CreateInitContainer: func(i interface{}) error {
			client := initcontainer.New(utils.InitContainerRequest(i))
			return client.CreateInitContainer(client.GetConfig())
		},
		constants.DeleteInitContainer: func(i interface{}) error {
			client := initcontainer.New(utils.InitContainerRequest(i))
			return client.DeleteInitContainer(client.GetConfig())
		},
		constants.UpdateInitContainer: func(i interface{}) error {
			client := initcontainer.New(utils.InitContainerRequest(i))
			return client.UpdateInitContainer(client.GetConfig())
		},

		//OperatorMessage
		constants.InstallOperator: func(i interface{}) error {
			client, _ := operator.New(utils.GetOpreatorRequest(i))
			return client.InstallOperator()
		},
		constants.ReInstallOperator: func(i interface{}) error {
			client, _ := operator.New(utils.GetOpreatorRequest(i))
			return client.ReInstallOperator()
		},
		constants.UnInstallOperator: func(i interface{}) error {
			client, _ := operator.New(utils.GetOpreatorRequest(i))
			return client.DestroyOperator()
		},
		constants.StatusOperator: func(i interface{}) error {
			client, _ := operator.New(utils.GetOpreatorRequest(i))
			return client.StatusOperator()
		},

		//OperatorAppMessage
		constants.InstallOperatorApp: func(i interface{}) error {
			client, _ := operator.NewOperatorAppService(utils.GetEnv(i))
			return client.CreateRelease()
		},
		constants.UnInstallOperatorApp: func(i interface{}) error {
			client, _ := operator.NewOperatorAppService(utils.GetEnv(i))
			return client.DestroyRelease()
		},
		constants.FetchOperatorService: func(i interface{}) error {
			client, _ := operator.NewOperatorAppService(utils.GetEnv(i))
			return client.FetchOperatorServiceDetail()
		},
		constants.UpdateOperatorApp: func(i interface{}) error {
			client, _ := operator.NewOperatorAppService(utils.GetEnv(i))
			return client.UpdateRelease()
		},

		//HelmEnvironment
		constants.CreateHelmRelease: func(i interface{}) error {
			client, _ := apprepository.New(utils.GetHelmEnvironment(i))
			return client.CreateRelease()
		},
		constants.UpgradeHelmRelease: func(i interface{}) error {
			client, _ := apprepository.New(utils.GetHelmEnvironment(i))
			return client.UpgradeRelease()
		},
		constants.FetchHelmLogs: func(i interface{}) error {
			client, _ := apprepository.New(utils.GetHelmEnvironment(i))
			return client.FetchHelmLogs()
		},

		constants.UpdateHelmEnvironmentState: func(i interface{}) error {
			client, _ := apprepository.New(utils.GetHelmEnvironment(i))
			err = client.FetchLbDetail()
			if err != nil {
				log.Error(err)
			}
			return client.UpdateEnvironmentState()
		},
		constants.ScheduleHelmEnvironment: func(i interface{}) error {
			client, _ := apprepository.New(utils.GetHelmEnvironment(i))
			return client.SchedulHelmEnvironment()
		},
		constants.ActiveDeactiveHelmEnvironment: func(i interface{}) error {
			client, _ := apprepository.New(utils.GetHelmEnvironment(i))
			return client.ActiveDeactiveHelmEnvironment()
		},

		//CronJob
		constants.CreateCronJob: func(i interface{}) error {
			kubeClient, _ := cronjob.New(utils.GetCronEnvironment(i)).GetConfig()
			return cronjob.New(utils.GetCronEnvironment(i)).CreateCronJob(kubeClient)
		},
		constants.DeleteCronJob: func(i interface{}) error {
			kubeClient, _ := cronjob.New(utils.GetCronEnvironment(i)).GetConfig()
			return cronjob.New(utils.GetCronEnvironment(i)).DeleteCronJob(kubeClient)
		},

		//Storage
		constants.FetchStorage: func(i interface{}) error {
			kubeClient, _ := storage.New(utils.GetStorageEnvironment(i)).GetConfig()
			return storage.New(utils.GetStorageEnvironment(i)).FetchStorage(kubeClient)
		},
		constants.CreateStorage: func(i interface{}) error {
			kubeClient, _ := storage.New(utils.GetStorageEnvironment(i)).GetConfig()
			return storage.New(utils.GetStorageEnvironment(i)).CreateStorage(kubeClient)
		},
		constants.UpdateStorage: func(i interface{}) error {
			kubeClient, _ := storage.New(utils.GetStorageEnvironment(i)).GetConfig()
			return storage.New(utils.GetStorageEnvironment(i)).UpdateStorage(kubeClient)
		},
		constants.DeleteStorage: func(i interface{}) error {
			kubeClient, _ := storage.New(utils.GetStorageEnvironment(i)).GetConfig()
			return storage.New(utils.GetStorageEnvironment(i)).DeleteStorage(kubeClient)
		},
	}
	for name, function := range functionEnvList {
		go func(name string, function func(interface{}) error) {
			err := queue.Subscribe(name, function)
			if err != nil {
				log.Error(err)
			}
		}(name, function)
	}
	go func() {
		log.Println(http.ListenAndServe("localhost:6060", nil))
	}()
	log.Info("Client service listening for pubsub message")
	<-ch

}
