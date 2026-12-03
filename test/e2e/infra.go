//go:build e2e

// Package e2e drives the 01cloud-core worker end to end: a disposable kind cluster, real
// RabbitMQ and MongoDB containers, a fake API websocket server and the worker binary built
// from this repository. Run it with `make e2e`.
package e2e

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/chartutil"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/yaml"
)

const (
	namePrefix   = "01cc-e2e"
	runLabel     = "io.01cloud.e2e.run"
	chartName    = "e2e-app"
	chartVersion = "0.1.0"
)

var (
	httpProxyGVR = schema.GroupVersionResource{Group: "projectcontour.io", Version: "v1", Resource: "httpproxies"}
	crdGVR       = schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}
)

// current is the environment being set up or used, published as soon as it exists so signal
// and timeout handlers can tear down a partially created run.
var current atomic.Pointer[TestEnv]

// TestEnv is everything one suite run creates. Fields are set by Up and released by Down.
type TestEnv struct {
	RunID          string
	ClusterName    string
	RabbitName     string
	MongoName      string
	TmpDir         string
	KubeconfigPath string
	PluginDir      string // holds e2e-app-<ver>.tgz and values.yaml (PluginVersion.Url)
	RepoRoot       string

	RabbitURL string
	MongoURL  string

	Kube *kubernetes.Clientset
	Dyn  dynamic.Interface
	WS   *WSRecorder
	Bus  *Bus
	Wkr  *Worker

	Keep bool

	mu           sync.Mutex
	createdKind  bool
	createdConts []string
	downOnce     sync.Once
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func randomID(n int) (string, error) {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	for i := range b {
		idx, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		b[i] = alphabet[idx.Int64()]
	}
	return string(b), nil
}

// run executes a command and returns combined output; errors include the output.
func run(ctx context.Context, dir string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if err != nil {
		return out.String(), fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, out.String())
	}
	return out.String(), nil
}

func logf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "[e2e %s] %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
}

// Up provisions all infrastructure and starts the worker. On error, whatever was created is
// still recorded on the returned TestEnv so the caller can Down it.
func Up(ctx context.Context) (*TestEnv, error) {
	for _, tool := range []string{"docker", "kind", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			return nil, fmt.Errorf("required tool %q not found on PATH", tool)
		}
	}
	id, err := randomID(6)
	if err != nil {
		return nil, err
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return nil, fmt.Errorf("cannot locate repository root from %s: %w", root, err)
	}
	tmp, err := os.MkdirTemp("", fmt.Sprintf("%s-%s-", namePrefix, id))
	if err != nil {
		return nil, err
	}
	e := &TestEnv{
		RunID:       id,
		ClusterName: fmt.Sprintf("%s-%s", namePrefix, id),
		RabbitName:  fmt.Sprintf("%s-rmq-%s", namePrefix, id),
		MongoName:   fmt.Sprintf("%s-mongo-%s", namePrefix, id),
		TmpDir:      tmp,
		RepoRoot:    root,
		Keep:        os.Getenv("E2E_KEEP") == "1",
	}
	current.Store(e)
	e.KubeconfigPath = filepath.Join(tmp, "kubeconfig")
	e.PluginDir = filepath.Join(tmp, "plugins")
	logf("run %s, temp dir %s", id, tmp)

	if err := e.preflight(ctx); err != nil {
		return e, err
	}

	// Slow, independent steps run concurrently.
	steps := map[string]func(context.Context) error{
		"kind cluster": e.createCluster,
		"rabbitmq":     e.startRabbit,
		"mongodb":      e.startMongo,
		"worker build": func(ctx context.Context) error {
			w, err := BuildWorker(ctx, e.RepoRoot, e.TmpDir)
			e.mu.Lock()
			e.Wkr = w
			e.mu.Unlock()
			return err
		},
		"chart package": e.packageChart,
	}
	var wg sync.WaitGroup
	errs := make(chan error, len(steps))
	for name, fn := range steps {
		wg.Add(1)
		go func(name string, fn func(context.Context) error) {
			defer wg.Done()
			start := time.Now()
			if err := fn(ctx); err != nil {
				errs <- fmt.Errorf("%s: %w", name, err)
				return
			}
			logf("%s ready in %s", name, time.Since(start).Round(time.Second))
		}(name, fn)
	}
	wg.Wait()
	close(errs)
	var all []error
	for err := range errs {
		all = append(all, err)
	}
	if len(all) > 0 {
		return e, errors.Join(all...)
	}

	if err := e.initKubeClients(); err != nil {
		return e, err
	}
	if err := e.installCRDs(ctx); err != nil {
		return e, err
	}

	e.WS, err = NewWSRecorder(workerEnvValue("API_SECRET"))
	if err != nil {
		return e, err
	}
	e.Bus, err = NewBus(e.RabbitURL)
	if err != nil {
		return e, err
	}
	for _, q := range []string{queueErrors, queueCreatedTemplateStorage} {
		if err := e.Bus.Collect(q); err != nil {
			return e, err
		}
	}

	extra := map[string]string{
		"RABBITMQ_URL":  e.RabbitURL,
		"MONGO_URL":     e.MongoURL,
		"API_SERVER":    e.WS.WSURL(),
		"API_LOCAL_URL": e.WS.HTTPURL(),
	}
	if err := e.Wkr.Start(ctx, extra); err != nil {
		return e, err
	}
	if err := e.Wkr.WaitReady(ctx, e.Bus, 2*time.Minute, lifecycleQueues); err != nil {
		return e, err
	}
	return e, nil
}

func (e *TestEnv) preflight(ctx context.Context) error {
	out, err := run(ctx, "", "kind", "get", "clusters")
	if err != nil {
		return err
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == e.ClusterName {
			return fmt.Errorf("kind cluster %q already exists; refusing to touch it", e.ClusterName)
		}
	}
	for _, name := range []string{e.RabbitName, e.MongoName} {
		if _, err := run(ctx, "", "docker", "container", "inspect", name); err == nil {
			return fmt.Errorf("docker container %q already exists; refusing to touch it", name)
		}
	}
	return nil
}

func (e *TestEnv) createCluster(ctx context.Context) error {
	args := []string{"create", "cluster", "--name", e.ClusterName, "--kubeconfig", e.KubeconfigPath, "--wait", "180s"}
	if img := os.Getenv("E2E_KIND_IMAGE"); img != "" {
		args = append(args, "--image", img)
	}
	e.mu.Lock()
	e.createdKind = true // kind may leave a half-created cluster on failure; always try to delete
	e.mu.Unlock()
	_, err := run(ctx, "", "kind", args...)
	return err
}

func (e *TestEnv) startContainer(ctx context.Context, name, image string, port int, extra ...string) (string, error) {
	args := []string{"run", "-d", "--name", name, "--label", runLabel + "=" + e.RunID,
		"-p", fmt.Sprintf("127.0.0.1::%d", port)}
	args = append(args, extra...)
	args = append(args, image)
	e.mu.Lock()
	e.createdConts = append(e.createdConts, name)
	e.mu.Unlock()
	if _, err := run(ctx, "", "docker", args...); err != nil {
		return "", err
	}
	out, err := run(ctx, "", "docker", "port", name, fmt.Sprintf("%d/tcp", port))
	if err != nil {
		return "", err
	}
	// Output may list several bindings (IPv4/IPv6); take the first 127.0.0.1 one.
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		host, p, err := net.SplitHostPort(strings.TrimSpace(line))
		if err == nil && host == "127.0.0.1" {
			return p, nil
		}
	}
	return "", fmt.Errorf("cannot parse docker port output %q", out)
}

func (e *TestEnv) startRabbit(ctx context.Context) error {
	conf, err := filepath.Abs(filepath.Join("testdata", "rabbitmq", "90-e2e.conf"))
	if err != nil {
		return err
	}
	port, err := e.startContainer(ctx, e.RabbitName, envOr("E2E_RABBITMQ_IMAGE", "rabbitmq:4-alpine"), 5672,
		"-v", conf+":/etc/rabbitmq/conf.d/90-e2e.conf:ro")
	if err != nil {
		return err
	}
	e.RabbitURL = fmt.Sprintf("amqp://guest:guest@127.0.0.1:%s/", port)
	return wait.PollUntilContextTimeout(ctx, time.Second, 3*time.Minute, true, func(context.Context) (bool, error) {
		conn, err := amqp.Dial(e.RabbitURL)
		if err != nil {
			return false, nil
		}
		_ = conn.Close()
		return true, nil
	})
}

func (e *TestEnv) startMongo(ctx context.Context) error {
	port, err := e.startContainer(ctx, e.MongoName, envOr("E2E_MONGO_IMAGE", "mongo:7"), 27017)
	if err != nil {
		return err
	}
	e.MongoURL = fmt.Sprintf("mongodb://127.0.0.1:%s", port)
	return wait.PollUntilContextTimeout(ctx, time.Second, 3*time.Minute, true, func(ctx context.Context) (bool, error) {
		out, err := run(ctx, "", "docker", "exec", e.MongoName, "mongosh", "--quiet", "--eval", "db.adminCommand('ping').ok")
		return err == nil && strings.TrimSpace(out) == "1", nil
	})
}

// packageChart builds <PluginDir>/e2e-app-<ver>.tgz plus <PluginDir>/values.yaml, which is the
// on-disk layout CreateRelease/UpgradeRelease/GetManifest read from PluginVersion.Url.
func (e *TestEnv) packageChart(context.Context) error {
	src := filepath.Join("testdata", "charts", chartName)
	ch, err := loader.LoadDir(src)
	if err != nil {
		return err
	}
	if ch.Metadata.Version != chartVersion {
		return fmt.Errorf("chart version %s, want %s", ch.Metadata.Version, chartVersion)
	}
	if err := os.MkdirAll(e.PluginDir, 0o755); err != nil {
		return err
	}
	if _, err := chartutil.Save(ch, e.PluginDir); err != nil {
		return err
	}
	values, err := os.ReadFile(filepath.Join(src, "values.yaml"))
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(e.PluginDir, "values.yaml"), values, 0o644)
}

func (e *TestEnv) initKubeClients() error {
	cfg, err := clientcmd.BuildConfigFromFlags("", e.KubeconfigPath)
	if err != nil {
		return err
	}
	if e.Kube, err = kubernetes.NewForConfig(cfg); err != nil {
		return err
	}
	e.Dyn, err = dynamic.NewForConfig(cfg)
	return err
}

func (e *TestEnv) installCRDs(ctx context.Context) error {
	raw, err := os.ReadFile(filepath.Join("testdata", "crds", "httpproxy.yaml"))
	if err != nil {
		return err
	}
	obj := map[string]any{}
	if err := yaml.Unmarshal(raw, &obj); err != nil {
		return err
	}
	u := &unstructured.Unstructured{Object: obj}
	if _, err := e.Dyn.Resource(crdGVR).Create(ctx, u, metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}
	// Wait until the API serves the new resource.
	return wait.PollUntilContextTimeout(ctx, time.Second, time.Minute, true, func(ctx context.Context) (bool, error) {
		_, err := e.Dyn.Resource(httpProxyGVR).Namespace("default").List(ctx, metav1.ListOptions{})
		return err == nil, nil
	})
}

// Down releases everything Up created. It is idempotent and safe to call concurrently from a
// signal handler. With E2E_KEEP=1 it leaves infrastructure running and prints how to reach it.
func (e *TestEnv) Down() {
	if e == nil {
		return
	}
	e.downOnce.Do(func() {
		if e.Wkr != nil {
			e.Wkr.Stop()
			e.Wkr.CopyLogToArtifacts()
		}
		if e.Bus != nil {
			e.Bus.Close()
		}
		if e.WS != nil {
			e.WS.Close()
		}
		if e.Keep {
			logf("E2E_KEEP=1: leaving infrastructure up")
			logf("  kubeconfig: %s   (kind cluster %s)", e.KubeconfigPath, e.ClusterName)
			logf("  rabbitmq:   %s   (container %s)", e.RabbitURL, e.RabbitName)
			logf("  mongodb:    %s   (container %s)", e.MongoURL, e.MongoName)
			if e.Wkr != nil {
				logf("  worker log: %s", e.Wkr.LogPath)
			}
			logf("  clean up:   kind delete cluster --name %s; docker rm -f %s %s; rm -rf %s",
				e.ClusterName, e.RabbitName, e.MongoName, e.TmpDir)
			return
		}
		// Teardown must not be cut short by a cancelled test context.
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		e.mu.Lock()
		createdKind, conts := e.createdKind, append([]string(nil), e.createdConts...)
		e.mu.Unlock()
		if createdKind {
			if _, err := run(ctx, "", "kind", "delete", "cluster", "--name", e.ClusterName, "--kubeconfig", e.KubeconfigPath); err != nil {
				logf("WARNING: deleting kind cluster %s: %v", e.ClusterName, err)
			} else {
				logf("deleted kind cluster %s", e.ClusterName)
			}
		}
		if len(conts) > 0 {
			args := append([]string{"rm", "-f", "-v"}, conts...)
			if _, err := run(ctx, "", "docker", args...); err != nil {
				logf("WARNING: removing containers %v: %v", conts, err)
			} else {
				logf("removed containers %v", conts)
			}
		}
		if e.TmpDir != "" {
			_ = os.RemoveAll(e.TmpDir)
		}
	})
}
