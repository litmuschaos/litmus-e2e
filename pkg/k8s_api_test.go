package pkg

import (
	"encoding/json"
	"io/ioutil"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/litmuschaos/chaos-operator/pkg/apis/litmuschaos/v1alpha1"
	chaosClient "github.com/litmuschaos/chaos-operator/pkg/client/clientset/versioned/typed/litmuschaos/v1alpha1"
	"github.com/litmuschaos/litmus-e2e/pkg/environment"
	"github.com/litmuschaos/litmus-e2e/pkg/types"
	appv1 "k8s.io/api/apps/v1"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8stypes "k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

// fakeAPI is a minimal Kubernetes API server. A route maps "<METHOD> <path>" to the object that is answered,
// or to an int, which is answered as the HTTP status of an error. Unknown paths are answered with 404.
type fakeAPI struct {
	mu     sync.Mutex
	routes map[string]interface{}
	bodies map[string][]byte
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key := r.Method + " " + r.URL.Path
	body, _ := ioutil.ReadAll(r.Body)

	f.mu.Lock()
	f.bodies[key] = body
	reply, found := f.routes[key]
	f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	if code, isCode := reply.(int); found && isCode {
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(metav1.Status{TypeMeta: metav1.TypeMeta{Kind: "Status", APIVersion: "v1"}, Status: metav1.StatusFailure, Code: int32(code), Message: "error " + key})
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(metav1.Status{TypeMeta: metav1.TypeMeta{Kind: "Status", APIVersion: "v1"}, Status: metav1.StatusFailure, Code: http.StatusNotFound, Reason: metav1.StatusReasonNotFound, Message: "not found " + key})
		return
	}
	if r.Method == http.MethodPost {
		w.WriteHeader(http.StatusCreated)
	}
	json.NewEncoder(w).Encode(reply)
}

func (f *fakeAPI) body(method, path string) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bodies[method+" "+path]
}

// newFakeClients starts the fake API server and returns clients which talk to it
func newFakeClients(t *testing.T, routes map[string]interface{}) (environment.ClientSets, *fakeAPI) {
	t.Helper()
	api := &fakeAPI{routes: routes, bodies: map[string][]byte{}}
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)

	config := &rest.Config{Host: srv.URL}
	kube, err := kubernetes.NewForConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	litmus, err := chaosClient.NewForConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	return environment.ClientSets{KubeClient: kube, LitmusClient: litmus, KubeConfig: config}, api
}

func podList(pods ...v1.Pod) *v1.PodList {
	return &v1.PodList{TypeMeta: metav1.TypeMeta{Kind: "PodList", APIVersion: "v1"}, Items: pods}
}

func nodeList(nodes ...v1.Node) *v1.NodeList {
	return &v1.NodeList{TypeMeta: metav1.TypeMeta{Kind: "NodeList", APIVersion: "v1"}, Items: nodes}
}

func pod(name, nodeName, ip string, phase v1.PodPhase) v1.Pod {
	return v1.Pod{
		TypeMeta:   metav1.TypeMeta{Kind: "Pod", APIVersion: "v1"},
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec:       v1.PodSpec{NodeName: nodeName},
		Status:     v1.PodStatus{PodIP: ip, Phase: phase},
	}
}

func node(name string) v1.Node {
	return v1.Node{TypeMeta: metav1.TypeMeta{Kind: "Node", APIVersion: "v1"}, ObjectMeta: metav1.ObjectMeta{Name: name}}
}

func cordonedNode(name string) v1.Node {
	n := node(name)
	n.Spec.Unschedulable = true
	return n
}

func deployment(name string, replicas, ready int32) *appv1.Deployment {
	return &appv1.Deployment{
		TypeMeta:   metav1.TypeMeta{Kind: "Deployment", APIVersion: "apps/v1"},
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec:       appv1.DeploymentSpec{Replicas: &replicas},
		Status:     appv1.DeploymentStatus{ReadyReplicas: ready, AvailableReplicas: ready},
	}
}

func chaosEngine(name, uid string, status v1alpha1.EngineStatus, verdict string) *v1alpha1.ChaosEngine {
	engine := &v1alpha1.ChaosEngine{
		TypeMeta:   metav1.TypeMeta{Kind: "ChaosEngine", APIVersion: "litmuschaos.io/v1alpha1"},
		ObjectMeta: metav1.ObjectMeta{Name: name, UID: k8stypes.UID(uid)},
	}
	engine.Status.EngineStatus = status
	if verdict != "" {
		engine.Status.Experiments = []v1alpha1.ExperimentStatuses{{Name: "pod-delete", Verdict: verdict}}
	}
	return engine
}

func chaosResult(name, phase string, verdict v1alpha1.ResultVerdict, history v1alpha1.HistoryDetails) *v1alpha1.ChaosResult {
	result := &v1alpha1.ChaosResult{
		TypeMeta:   metav1.TypeMeta{Kind: "ChaosResult", APIVersion: "litmuschaos.io/v1alpha1"},
		ObjectMeta: metav1.ObjectMeta{Name: name},
	}
	result.Status.ExperimentStatus.Phase = v1alpha1.ResultPhase(phase)
	result.Status.ExperimentStatus.Verdict = verdict
	result.Status.History = history
	return result
}

const (
	podsPath    = "/api/v1/namespaces/app-ns/pods"
	nodesPath   = "/api/v1/nodes"
	enginePath  = "/apis/litmuschaos.io/v1alpha1/namespaces/litmus/chaosengines/engine"
	resultPath  = "/apis/litmuschaos.io/v1alpha1/namespaces/litmus/chaosresults/engine-pod-delete"
	runnerPath  = "/api/v1/namespaces/litmus/pods/engine-runner"
	deployPath  = "/apis/apps/v1/namespaces/app-ns/deployments"
	operatorURL = "/apis/apps/v1/namespaces/litmus/deployments/chaos-operator-ce"
)

func testDetails() *types.TestDetails {
	return &types.TestDetails{
		AppNS:          "app-ns",
		AppLabel:       "run=nginx",
		ChaosNamespace: "litmus",
		EngineName:     "engine",
		ExperimentName: "pod-delete",
		OperatorName:   "chaos-operator-ce",
		// keep the waits of the retry helpers short
		Duration: 1,
		Delay:    1,
	}
}

func TestCreateDeployment(t *testing.T) {
	t.Parallel()
	clients, api := newFakeClients(t, map[string]interface{}{"POST " + deployPath: deployment("web", 1, 0)})

	if err := CreateDeployment(clients, "web", "nginx:1.21", "app-ns"); err != nil {
		t.Fatalf("CreateDeployment failed: %v", err)
	}
	created := appv1.Deployment{}
	if err := json.Unmarshal(api.body("POST", deployPath), &created); err != nil {
		t.Fatal(err)
	}
	if created.Name != "web" || *created.Spec.Replicas != 1 || created.Spec.Template.Spec.Containers[0].Image != "nginx:1.21" {
		t.Errorf("unexpected deployment %+v", created)
	}
	if created.Spec.Selector.MatchLabels["run"] != "web" {
		t.Errorf("unexpected selector %v", created.Spec.Selector.MatchLabels)
	}

	conflict, _ := newFakeClients(t, map[string]interface{}{"POST " + deployPath: http.StatusConflict})
	if err := CreateDeployment(conflict, "web", "nginx", "app-ns"); err == nil || !strings.Contains(err.Error(), "web") {
		t.Errorf("expected an error naming the deployment, got %v", err)
	}
}

func TestCreateNamespace(t *testing.T) {
	t.Parallel()
	clients, api := newFakeClients(t, map[string]interface{}{"POST /api/v1/namespaces": &v1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "new-ns"}}})
	if err := CreateNamespace(clients, "new-ns"); err != nil {
		t.Fatalf("CreateNamespace failed: %v", err)
	}
	if !strings.Contains(string(api.body("POST", "/api/v1/namespaces")), `"new-ns"`) {
		t.Error("the namespace was not sent to the API server")
	}

	conflict, _ := newFakeClients(t, map[string]interface{}{"POST /api/v1/namespaces": http.StatusConflict})
	if err := CreateNamespace(conflict, "new-ns"); err == nil || !strings.Contains(err.Error(), "new-ns") {
		t.Errorf("expected an error naming the namespace, got %v", err)
	}
}

func TestGetApplicationNode(t *testing.T) {
	t.Parallel()
	clients, _ := newFakeClients(t, map[string]interface{}{"GET " + podsPath: podList(pod("web-1", "worker-2", "10.0.0.1", v1.PodRunning))})
	details := testDetails()
	if err := GetApplicationNode(details, clients); err != nil {
		t.Fatalf("GetApplicationNode failed: %v", err)
	}
	if details.ApplicationNodeName != "worker-2" {
		t.Errorf("ApplicationNodeName = %q, want worker-2", details.ApplicationNodeName)
	}

	empty, _ := newFakeClients(t, map[string]interface{}{"GET " + podsPath: podList()})
	if err := GetApplicationNode(testDetails(), empty); err == nil || !strings.Contains(err.Error(), "No application pod") {
		t.Errorf("expected the no pod error, got %v", err)
	}
	broken, _ := newFakeClients(t, map[string]interface{}{"GET " + podsPath: http.StatusInternalServerError})
	if err := GetApplicationNode(testDetails(), broken); err == nil {
		t.Error("expected an error when the pods cannot be listed")
	}
}

func TestGetSelectorNode(t *testing.T) {
	t.Parallel()
	clients, _ := newFakeClients(t, map[string]interface{}{"GET " + nodesPath: nodeList(node("worker-1"), cordonedNode("worker-2"), node("worker-3"))})
	details := testDetails()
	details.ApplicationNodeName = "worker-1"
	got, err := GetSelectorNode(details, clients)
	if err != nil || got != "worker-3" {
		t.Fatalf("GetSelectorNode = %q, %v, want worker-3 (not the application node and not the cordoned one)", got, err)
	}

	single, _ := newFakeClients(t, map[string]interface{}{"GET " + nodesPath: nodeList(node("worker-1"))})
	if got, err := GetSelectorNode(details, single); err != nil || got != "" {
		t.Errorf("a cluster with only the application node should give no selector node, got %q, %v", got, err)
	}
	none, _ := newFakeClients(t, map[string]interface{}{"GET " + nodesPath: nodeList()})
	if _, err := GetSelectorNode(details, none); err == nil {
		t.Error("expected an error for a cluster without nodes")
	}
}

func TestGetRandomNode(t *testing.T) {
	t.Parallel()
	clients, _ := newFakeClients(t, map[string]interface{}{"GET " + nodesPath: nodeList(cordonedNode("cordoned"), node("worker-1"))})
	for i := 0; i < 5; i++ {
		got, err := GetRandomNode(clients)
		if err != nil || got.Name != "worker-1" {
			t.Fatalf("GetRandomNode = %v, %v, want the only schedulable node", got, err)
		}
	}

	cordoned, _ := newFakeClients(t, map[string]interface{}{"GET " + nodesPath: nodeList(cordonedNode("cordoned"))})
	if _, err := GetRandomNode(cordoned); err == nil || !strings.Contains(err.Error(), "schedulable") {
		t.Errorf("expected the schedulable node error, got %v", err)
	}
	none, _ := newFakeClients(t, map[string]interface{}{"GET " + nodesPath: nodeList()})
	if _, err := GetRandomNode(none); err == nil {
		t.Error("expected an error for a cluster without nodes")
	}
}

func TestGetAppNameAndIP(t *testing.T) {
	t.Parallel()
	clients, _ := newFakeClients(t, map[string]interface{}{"GET " + podsPath: podList(pod("web-1", "n", "10.0.0.1", v1.PodRunning), pod("web-2", "n", "10.0.0.2", v1.PodRunning))})
	target, ip, helper, err := GetAppNameAndIP("run=nginx", "app-ns", clients)
	if err != nil || target != "web-1" || ip != "10.0.0.1" || helper != "web-2" {
		t.Fatalf("GetAppNameAndIP = %q, %q, %q, %v", target, ip, helper, err)
	}

	single, _ := newFakeClients(t, map[string]interface{}{"GET " + podsPath: podList(pod("web-1", "n", "10.0.0.1", v1.PodRunning))})
	if _, _, _, err := GetAppNameAndIP("run=nginx", "app-ns", single); err == nil {
		t.Error("expected an error when there is no helper pod")
	}
}

func TestGetJobPod(t *testing.T) {
	t.Parallel()
	clients, _ := newFakeClients(t, map[string]interface{}{"GET " + podsPath: podList(pod("job", "n", "", v1.PodRunning))})
	if err := GetJobPod(testDetails(), "app-ns", clients); err != nil {
		t.Errorf("GetJobPod failed: %v", err)
	}
	empty, _ := newFakeClients(t, map[string]interface{}{"GET " + podsPath: podList()})
	if err := GetJobPod(testDetails(), "app-ns", empty); err == nil {
		t.Error("expected an error when no job pod exists")
	}
}

func TestGetUIDAndRunHistory(t *testing.T) {
	t.Parallel()
	history := v1alpha1.HistoryDetails{PassedRuns: 3, FailedRuns: 1, StoppedRuns: 2}
	clients, _ := newFakeClients(t, map[string]interface{}{
		"GET " + enginePath: chaosEngine("engine", "uid-1234", "", ""),
		"GET " + resultPath: chaosResult("engine-pod-delete", "Completed", "Pass", history),
	})
	if uid, err := GetUID("engine", "litmus", clients); err != nil || uid != "uid-1234" {
		t.Errorf("GetUID = %q, %v, want uid-1234", uid, err)
	}
	if got := GetRunHistoryStatus(testDetails(), clients); got.PassedRuns != 3 || got.FailedRuns != 1 || got.StoppedRuns != 2 {
		t.Errorf("GetRunHistoryStatus = %+v, want %+v", got, history)
	}

	missing, _ := newFakeClients(t, map[string]interface{}{})
	if _, err := GetUID("engine", "litmus", missing); err == nil {
		t.Error("expected an error for a chaosengine that does not exist")
	}
	if got := GetRunHistoryStatus(testDetails(), missing); got.PassedRuns != 0 || got.FailedRuns != 0 || got.StoppedRuns != 0 {
		t.Errorf("a missing chaosresult should give an empty history, got %+v", got)
	}
}

func TestValidateTargetPodChaos(t *testing.T) {
	t.Parallel()
	details := testDetails()
	details.TargetPod = "web-1"

	// the target pod is gone, chaos was induced
	gone, _ := newFakeClients(t, map[string]interface{}{"GET " + podsPath: podList(pod("web-2", "n", "", v1.PodRunning))})
	if err := ValidateTargetPodChaos(details, gone); err != nil {
		t.Errorf("ValidateTargetPodChaos failed: %v", err)
	}
	// the target pod is still there, chaos was not induced
	still, _ := newFakeClients(t, map[string]interface{}{"GET " + podsPath: podList(pod("web-1", "n", "", v1.PodRunning))})
	if err := ValidateTargetPodChaos(details, still); err == nil {
		t.Error("expected an error when the target pod still exists")
	}
	broken, _ := newFakeClients(t, map[string]interface{}{"GET " + podsPath: http.StatusInternalServerError})
	if err := ValidateTargetPodChaos(details, broken); err == nil {
		t.Error("expected an error when the pods cannot be listed")
	}
}

func TestValidateNodeName(t *testing.T) {
	t.Parallel()
	result := chaosResult("engine-pod-delete", "Completed", "Pass", v1alpha1.HistoryDetails{
		Targets: []v1alpha1.TargetDetails{{Name: "worker-1", Kind: "node", ChaosStatus: "injected"}},
	})
	clients, _ := newFakeClients(t, map[string]interface{}{"GET " + resultPath: result})
	if err := ValidateNodeName("worker-1", clients, testDetails()); err != nil {
		t.Errorf("ValidateNodeName failed: %v", err)
	}

	missing, _ := newFakeClients(t, map[string]interface{}{})
	if err := ValidateNodeName("worker-1", missing, testDetails()); err == nil {
		t.Error("expected an error for a chaosresult that does not exist")
	}
}

func TestPodAndDeploymentStatusChecks(t *testing.T) {
	t.Parallel()
	clients, _ := newFakeClients(t, map[string]interface{}{
		"GET " + podsPath:             podList(pod("web-1", "n", "", v1.PodRunning)),
		"GET " + deployPath + "/web":  deployment("web", 2, 2),
		"GET " + operatorURL:          deployment("chaos-operator-ce", 1, 1),
		"GET " + deployPath + "/gone": deployment("gone", 1, 0),
		"GET /apis/apps/v1/namespaces/app-ns/deployments/terminated": deployment("terminated", 0, 0),
	})
	details := testDetails()

	if err := PodStatusCheck(details, clients); err != nil {
		t.Errorf("PodStatusCheck failed: %v", err)
	}
	if err := DeploymentStatusCheck(details, "web", "app-ns", clients); err != nil {
		t.Errorf("DeploymentStatusCheck failed: %v", err)
	}
	if err := OperatorStatusCheck(details, clients); err != nil {
		t.Errorf("OperatorStatusCheck failed: %v", err)
	}
	if err := DeploymentCleanupCheck(details, "terminated", clients); err != nil {
		t.Errorf("DeploymentCleanupCheck failed: %v", err)
	}
}

func TestRunnerPodStatus(t *testing.T) {
	// not parallel: the functions under test assign the package level err of install.go
	runner := pod("engine-runner", "n", "", v1.PodRunning)
	clients, _ := newFakeClients(t, map[string]interface{}{"GET " + runnerPath: &runner})
	if err := CheckRunnerPodCreation("engine", "litmus", clients); err != nil {
		t.Errorf("CheckRunnerPodCreation failed: %v", err)
	}
	if err := RunnerPodStatus(testDetails(), "litmus", clients); err != nil {
		t.Errorf("RunnerPodStatus failed: %v", err)
	}
	if err := WaitForRunnerCompletion(testDetails(), clients); err == nil {
		t.Error("a running runner pod has not completed")
	}

	done := pod("engine-runner", "n", "", v1.PodSucceeded)
	completed, _ := newFakeClients(t, map[string]interface{}{"GET " + runnerPath: &done})
	if err := WaitForRunnerCompletion(testDetails(), completed); err != nil {
		t.Errorf("WaitForRunnerCompletion failed: %v", err)
	}
}

func TestEngineVerdicts(t *testing.T) {
	// not parallel: the functions under test assign the package level err of install.go
	details := testDetails()
	passed, _ := newFakeClients(t, map[string]interface{}{"GET " + enginePath: chaosEngine("engine", "uid", v1alpha1.EngineStatusCompleted, "Pass")})
	if err := WaitForEngineStatus(details, passed, "completed"); err != nil {
		t.Errorf("WaitForEngineStatus failed: %v", err)
	}
	if err := WaitForEngineStatus(details, passed, "initialized"); err == nil {
		t.Error("expected an error when the engine is not in the awaited status")
	}
	if err := ChaosEngineVerdict(details, passed); err != nil {
		t.Errorf("ChaosEngineVerdict failed: %v", err)
	}
	if verdict, err := GetChaosEngineVerdict(testDetails(), passed); err != nil || verdict != "Pass" {
		t.Errorf("GetChaosEngineVerdict = %q, %v, want Pass", verdict, err)
	}

	failed, _ := newFakeClients(t, map[string]interface{}{"GET " + enginePath: chaosEngine("engine", "uid", v1alpha1.EngineStatusCompleted, "Fail")})
	if err := ChaosEngineVerdict(details, failed); err == nil || !strings.Contains(err.Error(), "Pass") {
		t.Errorf("expected the verdict error, got %v", err)
	}
	noStatus, _ := newFakeClients(t, map[string]interface{}{"GET " + enginePath: chaosEngine("engine", "uid", v1alpha1.EngineStatusCompleted, "")})
	if err := ChaosEngineVerdict(details, noStatus); err == nil || !strings.Contains(err.Error(), "no experiment status") {
		t.Errorf("expected the no status error, got %v", err)
	}
}

func TestResultVerdicts(t *testing.T) {
	// not parallel: the functions under test assign the package level err of install.go
	details := testDetails()
	passed, _ := newFakeClients(t, map[string]interface{}{"GET " + resultPath: chaosResult("engine-pod-delete", "Completed", "Pass", v1alpha1.HistoryDetails{})})
	if err := WaitForChaosResultCompletion(details, passed); err != nil {
		t.Errorf("WaitForChaosResultCompletion failed: %v", err)
	}
	if err := ChaosResultVerdict(details, passed); err != nil {
		t.Errorf("ChaosResultVerdict failed: %v", err)
	}
	if verdict, err := GetChaosResultVerdict(testDetails(), passed); err != nil || verdict != "Pass" {
		t.Errorf("GetChaosResultVerdict = %q, %v, want Pass", verdict, err)
	}

	failed, _ := newFakeClients(t, map[string]interface{}{"GET " + resultPath: chaosResult("engine-pod-delete", "Completed", "Fail", v1alpha1.HistoryDetails{})})
	if err := ChaosResultVerdict(details, failed); err == nil || !strings.Contains(err.Error(), "Pass") {
		t.Errorf("expected the verdict error, got %v", err)
	}

	errored, _ := newFakeClients(t, map[string]interface{}{"GET " + resultPath: chaosResult("engine-pod-delete", "Error", "Awaited", v1alpha1.HistoryDetails{})})
	if err := WaitForChaosResultCompletion(details, errored); err == nil || !strings.Contains(err.Error(), "Error") {
		t.Errorf("expected the errored experiment to fail the wait, got %v", err)
	}
	running, _ := newFakeClients(t, map[string]interface{}{"GET " + resultPath: chaosResult("engine-pod-delete", "Running", "Awaited", v1alpha1.HistoryDetails{})})
	if err := WaitForChaosResultCompletion(details, running); err == nil {
		t.Error("a running experiment has not completed")
	}
}

func TestCheckRunHistoryUpdate(t *testing.T) {
	// not parallel: the functions under test assign the package level err of install.go
	details := testDetails()
	previous := v1alpha1.HistoryDetails{PassedRuns: 2, FailedRuns: 1, StoppedRuns: 0}

	for name, tc := range map[string]struct {
		verdict v1alpha1.ResultVerdict
		history v1alpha1.HistoryDetails
		wantErr bool
	}{
		"pass counted":        {"Pass", v1alpha1.HistoryDetails{PassedRuns: 3, FailedRuns: 1}, false},
		"pass not counted":    {"Pass", v1alpha1.HistoryDetails{PassedRuns: 2, FailedRuns: 1}, true},
		"fail counted":        {"Fail", v1alpha1.HistoryDetails{PassedRuns: 2, FailedRuns: 2}, false},
		"fail not counted":    {"Fail", v1alpha1.HistoryDetails{PassedRuns: 2, FailedRuns: 1}, true},
		"stopped counted":     {"Stopped", v1alpha1.HistoryDetails{PassedRuns: 2, FailedRuns: 1, StoppedRuns: 1}, false},
		"stopped not counted": {"Stopped", v1alpha1.HistoryDetails{PassedRuns: 2, FailedRuns: 1}, true},
	} {
		tc := tc
		t.Run(name, func(t *testing.T) {
			clients, _ := newFakeClients(t, map[string]interface{}{"GET " + resultPath: chaosResult("engine-pod-delete", "Completed", tc.verdict, tc.history)})
			err := CheckRunHistoryUpdate(details, clients, previous)
			if (err != nil) != tc.wantErr {
				t.Errorf("CheckRunHistoryUpdate error = %v, want error: %v", err, tc.wantErr)
			}
		})
	}
}
