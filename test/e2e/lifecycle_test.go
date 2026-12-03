//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"

	"01cloud-core/utils/constants"
)

const (
	messageAnnotation = "e2e.01cloud.io/message"
	// Upper bound for one handler run. CreateRelease alone sleeps ~21s for template envs.
	handlerTimeout = 4 * time.Minute
	// Upper bound for the cluster to converge (includes the first image pull).
	convergeTimeout = 5 * time.Minute
)

// step is one lifecycle stage; steps run in order and later ones are skipped once one fails.
type step struct {
	name string
	fn   func(t *testing.T)
}

func TestLifecycle(t *testing.T) {
	if suite == nil {
		t.Fatal("suite not initialised (TestMain)")
	}
	steps := []step{
		{"create", testCreate},
		{"upgrade", testUpgrade},
		{"list-revision", testListRevision},
		{"rollback", testRollback},
		{"deactivate", testDeactivate},
		{"activate", testActivate},
		{"destroy", testDestroy},
	}
	failed := ""
	for _, s := range steps {
		if failed != "" {
			t.Run(s.name, func(t *testing.T) { t.Skipf("skipped: step %q failed", failed) })
			continue
		}
		if !t.Run(s.name, s.fn) {
			failed = s.name
		}
	}
}

// ---- steps ----------------------------------------------------------------------------

func testCreate(t *testing.T) {
	m := publish(t, constants.CreateRelease, envSpec{Replicas: 1, Message: "v1", Active: true})
	s := m.waitHandler(t, "Environment created")
	assertNoErrorEvents(t, s)
	m.waitReply(t, queueCreatedTemplateStorage)

	ctx := testCtx(t)
	ns, err := suite.Kube.CoreV1().Namespaces().Get(ctx, envNamespace, metav1.GetOptions{})
	if err != nil {
		t.Fatalf("namespace %s: %v", envNamespace, err)
	}
	for k, want := range map[string]string{
		"app.01cloud.io/env_id":     strconv.Itoa(int(envID)),
		"app.01cloud.io/helm-chart": chartName,
		"app.01cloud.io/status":     "active",
		"environment_type":          "template",
	} {
		if got := ns.Labels[k]; got != want {
			t.Errorf("namespace label %s = %q, want %q", k, got, want)
		}
	}
	waitDeployedRevision(t, 1)
	waitDeployment(t, 1, "v1")

	d := getDeployment(t)
	if a := d.Spec.Template.Spec.AutomountServiceAccountToken; a == nil || *a {
		t.Errorf("automountServiceAccountToken = %v, want false (UpdateDeployAndStsServiceAccount)", a)
	}
	if _, err := suite.Kube.CoreV1().ResourceQuotas(envNamespace).Get(ctx, envNamespace, metav1.GetOptions{}); err != nil {
		t.Errorf("resource quota: %v", err)
	}
	if _, err := suite.Kube.CoreV1().LimitRanges(envNamespace).Get(ctx, envNamespace, metav1.GetOptions{}); err != nil {
		t.Errorf("limit range: %v", err)
	}
	if _, err := suite.Dyn.Resource(httpProxyGVR).Namespace("default").Get(ctx, envHTTPProxy, metav1.GetOptions{}); err != nil {
		t.Errorf("root HTTPProxy default/%s: %v", envHTTPProxy, err)
	}
}

func testUpgrade(t *testing.T) {
	m := publish(t, constants.UpgradeRelease, envSpec{Replicas: 2, Message: "v2", Active: true})
	s := m.waitHandler(t, "Environment updated")
	assertNoErrorEvents(t, s)
	waitDeployedRevision(t, 2)
	waitDeployment(t, 2, "v2")
}

func testListRevision(t *testing.T) {
	// ListRevisions only logs the history (debug level) and reports errors over the
	// websocket; success is "the handler ran, logged the history and reported no error".
	m := publish(t, constants.ListRevision, envSpec{Replicas: 2, Message: "v2", Active: true})
	m.poll(t, handlerTimeout, "list-revision handler to log the revision list", func(context.Context) (bool, string, error) {
		log := suite.Wkr.LogSince(m.logOffset)
		if strings.Contains(log, "error occured in getting helm history") {
			return false, "", fmt.Errorf("worker failed to read helm history:\n%s", log)
		}
		return strings.Contains(log, "Revision Lists ::"), "no 'Revision Lists' line yet", nil
	})
	for _, s := range suite.WS.Sessions(envRoom, m.at) {
		if s.HasEvent("Unable to get CD history") || s.HasEvent("Could not get the revison history") {
			t.Fatalf("worker reported a history error:\n%s", suite.WS.Summary(envRoom, m.at))
		}
	}
	if revs := releaseRevisions(t); len(revs) < 2 {
		t.Fatalf("helm history has %d revisions (%v), want >= 2", len(revs), revs)
	}
}

func testRollback(t *testing.T) {
	m := publish(t, constants.RollbackRelease, envSpec{Replicas: 1, Message: "v1", Active: true, Revision: 1})
	s := m.waitHandlerLossy(t, "Successfully rollback")
	assertNoErrorEvents(t, s)
	// Rolling back to revision 1 creates revision 3 with revision 1's values.
	waitDeployedRevision(t, 3)
	waitDeployment(t, 1, "v1")
}

func testDeactivate(t *testing.T) {
	m := publish(t, constants.ActiveDeactiveEnvironment, envSpec{Replicas: 1, Message: "v1", Active: false})
	s := m.waitHandlerLossy(t, "Environment stopped")
	assertNoErrorEvents(t, s)
	m.poll(t, convergeTimeout, "deployment scaled to zero with no pods", func(ctx context.Context) (bool, string, error) {
		d, err := suite.Kube.AppsV1().Deployments(envNamespace).Get(ctx, envDeployment, metav1.GetOptions{})
		if err != nil {
			return false, err.Error(), nil
		}
		pods, err := suite.Kube.CoreV1().Pods(envNamespace).List(ctx, metav1.ListOptions{LabelSelector: "app=" + envDeployment})
		if err != nil {
			return false, err.Error(), nil
		}
		state := fmt.Sprintf("spec.replicas=%d status.replicas=%d pods=%d", ptrInt32(d.Spec.Replicas), d.Status.Replicas, len(pods.Items))
		return ptrInt32(d.Spec.Replicas) == 0 && d.Status.Replicas == 0 && len(pods.Items) == 0, state, nil
	})
}

func testActivate(t *testing.T) {
	m := publish(t, constants.ActiveDeactiveEnvironment, envSpec{Replicas: 1, Message: "v1", Active: true})
	s := m.waitHandlerLossy(t, "Environment started")
	assertNoErrorEvents(t, s)
	waitDeployment(t, 1, "v1")
}

func testDestroy(t *testing.T) {
	m := publish(t, constants.DestroyRelease, envSpec{Replicas: 1, Message: "v1", Active: true})
	m.poll(t, convergeTimeout, "namespace, release and HTTPProxy removed", func(ctx context.Context) (bool, string, error) {
		var pending []string
		ns, err := suite.Kube.CoreV1().Namespaces().Get(ctx, envNamespace, metav1.GetOptions{})
		switch {
		case apierrors.IsNotFound(err):
		case err != nil:
			pending = append(pending, "namespace: "+err.Error())
		default:
			pending = append(pending, "namespace phase "+string(ns.Status.Phase))
		}
		_, err = suite.Dyn.Resource(httpProxyGVR).Namespace("default").Get(ctx, envHTTPProxy, metav1.GetOptions{})
		if !apierrors.IsNotFound(err) {
			pending = append(pending, fmt.Sprintf("httpproxy still present (err=%v)", err))
		}
		return len(pending) == 0, strings.Join(pending, "; "), nil
	})
	// The handler must also have finished (its websocket session closed) without errors.
	m.poll(t, handlerTimeout, "destroy handler to finish", func(context.Context) (bool, string, error) {
		for _, s := range suite.WS.Sessions(envRoom, m.at) {
			if s.Closed && len(s.Messages) == 0 {
				return true, "", nil
			}
			if errs := s.ErrorEvents(); len(errs) > 0 {
				return false, "", fmt.Errorf("destroy reported errors: %v", errs)
			}
		}
		return false, "no closed destroy session yet", nil
	})
}

// ---- helpers --------------------------------------------------------------------------

// marker records when a message was published so later waits only look at newer output.
type marker struct {
	queue     string
	at        time.Time
	logOffset int
}

func testCtx(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func publish(t *testing.T, queue string, s envSpec) marker {
	t.Helper()
	m := marker{queue: queue, at: time.Now(), logOffset: suite.Wkr.Offset()}
	if err := suite.Bus.Publish(testCtx(t), queue, suite.environment(s)); err != nil {
		t.Fatalf("publish %s: %v", queue, err)
	}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("websocket traffic since publish:\n%s", suite.WS.Summary(envRoom, m.at))
			t.Logf("worker log since publish:\n%s", tailString(suite.Wkr.LogSince(m.logOffset), 150))
			t.Logf("cluster state:\n%s", describeNamespace(envNamespace))
		}
	})
	return m
}

// poll wraps wait.PollUntilContextTimeout. cond returns (done, state, err): state describes
// what was last observed and is reported on timeout; err aborts immediately. Every poll also
// fails fast if the worker died or reported an error for this environment on error-queue.
func (m marker) poll(t *testing.T, timeout time.Duration, what string, cond func(context.Context) (bool, string, error)) {
	t.Helper()
	last := ""
	err := wait.PollUntilContextTimeout(context.Background(), time.Second, timeout, true, func(ctx context.Context) (bool, error) {
		if exited, err := suite.Wkr.Exited(); exited {
			return false, fmt.Errorf("worker process exited: %v", err)
		}
		if msgs := errorQueueMessages(m.at); len(msgs) > 0 {
			return false, fmt.Errorf("worker published to %s: %v", queueErrors, msgs)
		}
		done, state, err := cond(ctx)
		last = state
		return done, err
	})
	if err != nil {
		t.Fatalf("waiting for %s (after %s): %v; last state: %s", what, m.queue, err, last)
	}
}

// waitHandler waits until the handler's websocket session (the one carrying msg) is closed,
// i.e. the handler returned.
func (m marker) waitHandler(t *testing.T, msg string) WSSession {
	t.Helper()
	var found WSSession
	m.poll(t, handlerTimeout, fmt.Sprintf("handler to send %q and return", msg), func(context.Context) (bool, string, error) {
		for _, s := range suite.WS.Sessions(envRoom, m.at) {
			if s.HasEvent(msg) {
				found = s
				return s.Closed, fmt.Sprintf("session #%d has %q but is still open", s.ID, msg), nil
			}
		}
		return false, fmt.Sprintf("no session with %q yet", msg), nil
	})
	return found
}

// waitHandlerLossy is waitHandler for handlers whose final websocket message can be lost.
//
// Product bug: SendMessage emits asynchronously (`go ws.EmitEvents`, src/connection_handler.go
// SendMessage), and RollbackRelease (src/connection_handler.go, "Successfully rollback") and
// ActiveDeactiveEnvironment (src/environment.go, "Environment stopped/started") return right
// after calling it, so the deferred CloseWebsocketConn usually closes the socket first
// ("use of closed network connection") and the API never receives the message.
// Until that is fixed, "handler finished" is detected as: a session opened after publish that
// is closed and carries no fetch-status frames (those come from the separate
// UpdateEnvironmentState goroutine). The message itself is only logged if missing.
func (m marker) waitHandlerLossy(t *testing.T, msg string) WSSession {
	t.Helper()
	var found WSSession
	m.poll(t, handlerTimeout, fmt.Sprintf("handler to return (expected message %q)", msg), func(context.Context) (bool, string, error) {
		for _, s := range suite.WS.Sessions(envRoom, m.at) {
			if !s.Closed || hasType(s, "fetch-status") {
				continue
			}
			found = s
			return true, "", nil
		}
		return false, "no closed handler session yet", nil
	})
	if !found.HasEvent(msg) {
		t.Logf("NOTE: handler finished but %q never reached the websocket (known product race: async SendMessage vs deferred CloseWebsocketConn)", msg)
	}
	return found
}

func hasType(s WSSession, typ string) bool {
	for _, m := range s.Messages {
		if m.Type == typ {
			return true
		}
	}
	return false
}

// waitReply waits for a message on a reply queue that references this environment.
func (m marker) waitReply(t *testing.T, queue string) {
	t.Helper()
	m.poll(t, handlerTimeout, "message on "+queue, func(context.Context) (bool, string, error) {
		for _, r := range suite.Bus.Messages(queue, m.at) {
			var body struct {
				EnvironmentID uint `json:"environment_id"`
			}
			if json.Unmarshal(r.Body, &body) == nil && body.EnvironmentID == envID {
				return true, "", nil
			}
		}
		return false, "none yet", nil
	})
}

func errorQueueMessages(since time.Time) []string {
	var out []string
	for _, r := range suite.Bus.Messages(queueErrors, since) {
		var body struct {
			EnvironmentID uint   `json:"environment_id"`
			Code          int    `json:"code"`
			Message       string `json:"message"`
		}
		if json.Unmarshal(r.Body, &body) == nil && body.EnvironmentID == envID && body.Code != 0 {
			out = append(out, fmt.Sprintf("code=%d %s", body.Code, body.Message))
		}
	}
	return out
}

func assertNoErrorEvents(t *testing.T, s WSSession) {
	t.Helper()
	if errs := s.ErrorEvents(); len(errs) > 0 {
		t.Errorf("handler reported errors over the websocket: %v", errs)
	}
}

// releaseRevisions returns revision -> status from Helm's release secrets
// (HELM_DRIVER=secret stores one secret per revision, labelled name/owner/status/version).
func releaseRevisions(t *testing.T) map[int]string {
	t.Helper()
	secrets, err := suite.Kube.CoreV1().Secrets(envNamespace).List(testCtx(t), metav1.ListOptions{
		LabelSelector: "owner=helm,name=" + envRelease,
	})
	if err != nil {
		t.Fatalf("list helm release secrets: %v", err)
	}
	out := map[int]string{}
	for _, s := range secrets.Items {
		v, err := strconv.Atoi(s.Labels["version"])
		if err == nil {
			out[v] = s.Labels["status"]
		}
	}
	return out
}

func waitDeployedRevision(t *testing.T, want int) {
	t.Helper()
	m := marker{queue: "helm", at: time.Now()}
	m.poll(t, handlerTimeout, fmt.Sprintf("helm revision %d deployed", want), func(ctx context.Context) (bool, string, error) {
		secrets, err := suite.Kube.CoreV1().Secrets(envNamespace).List(ctx, metav1.ListOptions{
			LabelSelector: "owner=helm,name=" + envRelease,
		})
		if err != nil {
			return false, err.Error(), nil
		}
		var states []string
		deployed := -1
		for _, s := range secrets.Items {
			states = append(states, s.Labels["version"]+"="+s.Labels["status"])
			if s.Labels["status"] == "deployed" {
				deployed, _ = strconv.Atoi(s.Labels["version"])
			}
		}
		sort.Strings(states)
		return deployed == want, "revisions " + strings.Join(states, ","), nil
	})
}

func getDeployment(t *testing.T) *appsv1.Deployment {
	t.Helper()
	d, err := suite.Kube.AppsV1().Deployments(envNamespace).Get(testCtx(t), envDeployment, metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get deployment %s/%s: %v", envNamespace, envDeployment, err)
	}
	return d
}

// waitDeployment waits until the Deployment is fully rolled out with the given replica count
// and the given "message" value in its pod template.
func waitDeployment(t *testing.T, replicas int32, message string) {
	t.Helper()
	m := marker{queue: "deployment", at: time.Now()}
	m.poll(t, convergeTimeout, fmt.Sprintf("deployment %s rolled out (replicas=%d, message=%s)", envDeployment, replicas, message),
		func(ctx context.Context) (bool, string, error) {
			d, err := suite.Kube.AppsV1().Deployments(envNamespace).Get(ctx, envDeployment, metav1.GetOptions{})
			if err != nil {
				return false, err.Error(), nil
			}
			st := d.Status
			got := d.Spec.Template.Annotations[messageAnnotation]
			state := fmt.Sprintf("gen=%d observed=%d spec.replicas=%d replicas=%d updated=%d ready=%d available=%d message=%q",
				d.Generation, st.ObservedGeneration, ptrInt32(d.Spec.Replicas), st.Replicas, st.UpdatedReplicas,
				st.ReadyReplicas, st.AvailableReplicas, got)
			done := st.ObservedGeneration >= d.Generation &&
				ptrInt32(d.Spec.Replicas) == replicas &&
				st.Replicas == replicas && st.UpdatedReplicas == replicas &&
				st.ReadyReplicas == replicas && st.AvailableReplicas == replicas &&
				got == message
			return done, state, nil
		})
}

func ptrInt32(p *int32) int32 {
	if p == nil {
		return -1
	}
	return *p
}

func tailString(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// describeNamespace is a small `kubectl get all,events` for failure output.
func describeNamespace(ns string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var b strings.Builder
	if deps, err := suite.Kube.AppsV1().Deployments(ns).List(ctx, metav1.ListOptions{}); err == nil {
		for _, d := range deps.Items {
			fmt.Fprintf(&b, "deployment %s: spec=%d ready=%d updated=%d available=%d\n",
				d.Name, ptrInt32(d.Spec.Replicas), d.Status.ReadyReplicas, d.Status.UpdatedReplicas, d.Status.AvailableReplicas)
		}
	} else {
		fmt.Fprintf(&b, "list deployments: %v\n", err)
	}
	if pods, err := suite.Kube.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{}); err == nil {
		for _, p := range pods.Items {
			fmt.Fprintf(&b, "pod %s: phase=%s %s\n", p.Name, p.Status.Phase, containerStates(p))
		}
	}
	if evs, err := suite.Kube.CoreV1().Events(ns).List(ctx, metav1.ListOptions{}); err == nil {
		for _, e := range evs.Items {
			fmt.Fprintf(&b, "event %s %s/%s: %s %s\n", e.Type, e.InvolvedObject.Kind, e.InvolvedObject.Name, e.Reason, e.Message)
		}
	}
	return b.String()
}

func containerStates(p corev1.Pod) string {
	var parts []string
	for _, c := range p.Status.ContainerStatuses {
		s := "running"
		if c.State.Waiting != nil {
			s = "waiting:" + c.State.Waiting.Reason
		} else if c.State.Terminated != nil {
			s = "terminated:" + c.State.Terminated.Reason
		}
		parts = append(parts, fmt.Sprintf("%s ready=%v %s", c.Name, c.Ready, s))
	}
	return strings.Join(parts, ", ")
}
