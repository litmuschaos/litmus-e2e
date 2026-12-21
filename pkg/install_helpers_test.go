package pkg

import (
	"encoding/json"
	"io/ioutil"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/litmuschaos/chaos-operator/pkg/apis/litmuschaos/v1alpha1"
	"github.com/litmuschaos/litmus-e2e/pkg/types"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func sampleExperiment() *v1alpha1.ChaosExperiment {
	experiment := &v1alpha1.ChaosExperiment{
		TypeMeta:   metav1.TypeMeta{Kind: "ChaosExperiment", APIVersion: "litmuschaos.io/v1alpha1"},
		ObjectMeta: metav1.ObjectMeta{Name: "pod-delete", Namespace: "litmus"},
	}
	experiment.Spec.Definition.Image = "litmuschaos/go-runner:old"
	experiment.Spec.Definition.ENVList = []corev1.EnvVar{
		{Name: "LIB_IMAGE", Value: "litmuschaos/go-runner:old"},
		{Name: "SEQUENCE", Value: "parallel"},
		{Name: "TARGET_PODS", Value: ""},
		{Name: "UNTOUCHED", Value: "keep"},
	}
	return experiment
}

func envOf(experiment *v1alpha1.ChaosExperiment, name string) string {
	for _, e := range experiment.Spec.Definition.ENVList {
		if e.Name == name {
			return e.Value
		}
	}
	return "<missing>"
}

func TestSetExperimentVar(t *testing.T) {
	experiment := sampleExperiment()
	details := &types.TestDetails{
		ExperimentImage:           "litmuschaos/go-runner:ci",
		ExperimentImagePullPolicy: "IfNotPresent",
		Args:                      "-c,run",
		Command:                   "/bin/sh,-x",
		Sequence:                  "serial",
		TargetPod:                 "web-1",
	}
	setExperimentVar(experiment, details)

	definition := experiment.Spec.Definition
	if definition.Image != "litmuschaos/go-runner:ci" || definition.ImagePullPolicy != corev1.PullIfNotPresent {
		t.Errorf("image = %q, pull policy = %q", definition.Image, definition.ImagePullPolicy)
	}
	if strings.Join(definition.Args, "|") != "-c|run" || strings.Join(definition.Command, "|") != "/bin/sh|-x" {
		t.Errorf("args = %v, command = %v", definition.Args, definition.Command)
	}
	// a go-runner lib image follows the experiment image
	if details.LibImage != "litmuschaos/go-runner:ci" || envOf(experiment, "LIB_IMAGE") != "litmuschaos/go-runner:ci" {
		t.Errorf("lib image = %q, env = %q", details.LibImage, envOf(experiment, "LIB_IMAGE"))
	}
	if envOf(experiment, "SEQUENCE") != "serial" || envOf(experiment, "TARGET_PODS") != "web-1" || envOf(experiment, "UNTOUCHED") != "keep" {
		t.Errorf("unexpected env list %v", definition.ENVList)
	}
}

func TestSetExperimentVarKeepsUnsetValues(t *testing.T) {
	experiment := sampleExperiment()
	setExperimentVar(experiment, &types.TestDetails{ExperimentImage: "litmuschaos/go-runner:ci"})

	if len(experiment.Spec.Definition.Args) != 0 || len(experiment.Spec.Definition.Command) != 0 {
		t.Errorf("args and command should stay unset, got %v and %v", experiment.Spec.Definition.Args, experiment.Spec.Definition.Command)
	}
	if envOf(experiment, "SEQUENCE") != "parallel" {
		t.Errorf("SEQUENCE should keep its value when no input is set, got %q", envOf(experiment, "SEQUENCE"))
	}
}

func TestInstallGoRbac(t *testing.T) {
	dir := inTempDir(t)
	calls := stubKubectl(t, 0)
	source := filepath.Join(dir, "rbac.yaml")
	if err := ioutil.WriteFile(source, []byte("metadata:\n  name: litmus-admin\n  namespace: litmus\n"), 0644); err != nil {
		t.Fatal(err)
	}

	name := "coverage-test-" + filepath.Base(dir)
	target := "/tmp/" + name + "-sa.yaml"
	t.Cleanup(func() { os.Remove(target) })

	details := &types.TestDetails{ExperimentName: name, RbacPath: source}
	if err := InstallGoRbac(details, "chaos"); err != nil {
		t.Fatalf("InstallGoRbac failed: %v", err)
	}
	rbac := readFile(t, target)
	if !strings.Contains(rbac, "namespace: chaos") || !strings.Contains(rbac, "name: "+name+"-sa") {
		t.Errorf("the rbac was not customised:\n%s", rbac)
	}
	if got := recordedCalls(t, calls); len(got) != 1 || got[0] != "apply -f "+target+" -n chaos" {
		t.Fatalf("unexpected kubectl calls %q", got)
	}

	if err := InstallGoRbac(&types.TestDetails{ExperimentName: name, RbacPath: filepath.Join(dir, "missing.yaml")}, "chaos"); err == nil {
		t.Error("expected an error for an rbac file that does not exist")
	}
	stubKubectl(t, 1)
	if err := InstallGoRbac(details, "chaos"); err == nil {
		t.Error("expected an error when kubectl fails")
	}
}

func TestUpdateExperiment(t *testing.T) {
	t.Parallel()
	path := "/apis/litmuschaos.io/v1alpha1/namespaces/litmus/chaosexperiments/pod-delete"
	clients, api := newFakeClients(t, map[string]interface{}{"GET " + path: sampleExperiment(), "PUT " + path: sampleExperiment()})

	details := testDetails()
	details.ExperimentImage = "litmuschaos/go-runner:ci"
	if err := UpdateExperiment(details, clients); err != nil {
		t.Fatalf("UpdateExperiment failed: %v", err)
	}
	updated := v1alpha1.ChaosExperiment{}
	if err := json.Unmarshal(api.body("PUT", path), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Spec.Definition.Image != "litmuschaos/go-runner:ci" {
		t.Errorf("the updated experiment has the image %q", updated.Spec.Definition.Image)
	}

	missing, _ := newFakeClients(t, map[string]interface{}{})
	if err := UpdateExperiment(details, missing); err == nil {
		t.Error("expected an error for an experiment that does not exist")
	}
	rejected, _ := newFakeClients(t, map[string]interface{}{"GET " + path: sampleExperiment(), "PUT " + path: http.StatusConflict})
	if err := UpdateExperiment(details, rejected); err == nil {
		t.Error("expected an error when the update is rejected")
	}
}

func TestUpdateEngine(t *testing.T) {
	t.Parallel()
	path := "/apis/litmuschaos.io/v1alpha1/namespaces/litmus/chaosengines/engine"
	engine := engineFrom(t, sampleEngine)
	engine.TypeMeta = metav1.TypeMeta{Kind: "ChaosEngine", APIVersion: "litmuschaos.io/v1alpha1"}
	clients, api := newFakeClients(t, map[string]interface{}{"GET " + path: engine, "PUT " + path: engine})

	details := testDetails()
	details.NewExperimentName = "ec2-stop-by-id"
	details.AppLabel = "app=web"
	details.JobCleanUpPolicy = "delete"
	if err := UpdateEngine(details, clients); err != nil {
		t.Fatalf("UpdateEngine failed: %v", err)
	}
	updated := v1alpha1.ChaosEngine{}
	if err := json.Unmarshal(api.body("PUT", path), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Spec.EngineState != v1alpha1.EngineStateActive || updated.Spec.Appinfo.Applabel != "app=web" || updated.Spec.JobCleanUpPolicy != "delete" {
		t.Errorf("unexpected updated engine spec %+v", updated.Spec)
	}

	missing, _ := newFakeClients(t, map[string]interface{}{})
	if err := UpdateEngine(details, missing); err == nil {
		t.Error("expected an error for an engine that does not exist")
	}
}

func TestChaosPodStatus(t *testing.T) {
	t.Parallel()
	enginePath := "/apis/litmuschaos.io/v1alpha1/namespaces/litmus/chaosengines/engine"

	running := chaosEngine("engine", "uid", "", "")
	running.Status.Experiments = []v1alpha1.ExperimentStatuses{{Name: "pod-delete", ExpPod: "pod-delete-abc", Status: "Running"}}
	clients, _ := newFakeClients(t, map[string]interface{}{"GET " + enginePath: running})
	if err := ChaosPodStatus(testDetails(), clients); err != nil {
		t.Errorf("ChaosPodStatus failed: %v", err)
	}

	missing, _ := newFakeClients(t, map[string]interface{}{})
	if err := ChaosPodStatus(testDetails(), missing); err == nil {
		t.Error("expected an error for an engine that does not exist")
	}

	// no experiment status is ever reported: with one attempt allowed, the check gives up
	pending, _ := newFakeClients(t, map[string]interface{}{"GET " + enginePath: chaosEngine("engine", "uid", "", "")})
	if err := ChaosPodStatus(testDetails(), pending); err == nil || !strings.Contains(err.Error(), "initialise") {
		t.Errorf("expected the initialise error, got %v", err)
	}
}
