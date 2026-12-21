package pkg

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/litmuschaos/litmus-e2e/pkg/environment"
	"github.com/litmuschaos/litmus-e2e/pkg/types"
)

// stubKubectl puts a fake kubectl first in the PATH. It appends its arguments, one invocation per line, to the
// returned file and exits with the given code, so the helpers which shell out can be tested without a cluster.
func stubKubectl(t *testing.T, exitCode int) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the kubectl stub is a shell script")
	}
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls.txt")
	script := "#!/bin/sh\necho \"$@\" >> '" + calls + "'\nexit " + string(rune('0'+exitCode)) + "\n"
	if err := ioutil.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	oldPath := os.Getenv("PATH")
	if err := os.Setenv("PATH", dir+string(os.PathListSeparator)+oldPath); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Setenv("PATH", oldPath) })
	return calls
}

func recordedCalls(t *testing.T, calls string) []string {
	t.Helper()
	data, err := ioutil.ReadFile(calls)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func TestKubectl(t *testing.T) {
	calls := stubKubectl(t, 0)
	if err := Kubectl("get", "pods", "-n", "litmus"); err != nil {
		t.Fatalf("Kubectl failed: %v", err)
	}
	got := recordedCalls(t, calls)
	if len(got) != 1 || got[0] != "get pods -n litmus" {
		t.Fatalf("unexpected kubectl calls %q", got)
	}
}

func TestKubectlFailure(t *testing.T) {
	stubKubectl(t, 1)
	if err := Kubectl("get", "pods"); err == nil {
		t.Fatal("expected an error when kubectl exits with a non zero code")
	}
}

func TestNodeCordonAndUncordon(t *testing.T) {
	calls := stubKubectl(t, 0)
	details := &types.TestDetails{ApplicationNodeName: "worker-1"}

	if err := NodeCordon(details); err != nil {
		t.Fatalf("NodeCordon failed: %v", err)
	}
	if err := NodeUncordon(details); err != nil {
		t.Fatalf("NodeUncordon failed: %v", err)
	}
	got := recordedCalls(t, calls)
	if len(got) != 2 || got[0] != "cordon worker-1" || got[1] != "uncordon worker-1" {
		t.Fatalf("unexpected kubectl calls %q", got)
	}
}

func TestNodeCordonAndUncordonFailure(t *testing.T) {
	stubKubectl(t, 1)
	details := &types.TestDetails{ApplicationNodeName: "worker-1"}
	if err := NodeCordon(details); err == nil || !strings.Contains(err.Error(), "cordon the node") {
		t.Errorf("expected the cordon error, got %v", err)
	}
	if err := NodeUncordon(details); err == nil || !strings.Contains(err.Error(), "uncordon the node") {
		t.Errorf("expected the uncordon error, got %v", err)
	}
}

func TestAddAnnotation(t *testing.T) {
	calls := stubKubectl(t, 0)
	if err := AddAnnotation("nginx", "litmuschaos.io/chaos", "true", "app-ns"); err != nil {
		t.Fatalf("AddAnnotation failed: %v", err)
	}
	got := recordedCalls(t, calls)
	if len(got) != 1 || got[0] != "annotate --overwrite deploy/nginx litmuschaos.io/chaos=true -n app-ns" {
		t.Fatalf("unexpected kubectl calls %q", got)
	}

	stubKubectl(t, 1)
	if err := AddAnnotation("nginx", "k", "v", "ns"); err == nil {
		t.Fatal("expected an error when kubectl fails")
	}
}

func TestCleanup(t *testing.T) {
	calls := stubKubectl(t, 0)
	if err := Cleanup(); err != nil {
		t.Fatalf("Cleanup failed: %v", err)
	}
	got := recordedCalls(t, calls)
	if len(got) != 1 || got[0] != "delete chaosexperiment,chaosresult,chaosengine --all --all-namespaces" {
		t.Fatalf("unexpected kubectl calls %q", got)
	}

	stubKubectl(t, 1)
	if err := Cleanup(); err == nil {
		t.Fatal("expected an error when kubectl fails")
	}
}

func TestChaosAbort(t *testing.T) {
	calls := stubKubectl(t, 0)
	details := &types.TestDetails{EngineName: "pod-delete-engine", ChaosNamespace: "litmus"}
	if err := ChaosAbort(details, environment.ClientSets{}); err != nil {
		t.Fatalf("ChaosAbort failed: %v", err)
	}
	got := recordedCalls(t, calls)
	if len(got) != 1 || !strings.Contains(got[0], "patch chaosengine pod-delete-engine -n litmus") || !strings.Contains(got[0], `"engineState":"stop"`) {
		t.Fatalf("unexpected kubectl calls %q", got)
	}

	stubKubectl(t, 1)
	if err := ChaosAbort(details, environment.ClientSets{}); err == nil {
		t.Fatal("expected an error when kubectl fails")
	}
}

// inTempDir runs the test in an empty directory, the install helpers write their files to the working directory
func inTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
	return dir
}

const sampleOperator = `apiVersion: apps/v1
kind: Deployment
spec:
  template:
    spec:
      containers:
        - name: chaos-operator
          image: litmuschaos.docker.scarf.sh/litmuschaos/chaos-operator:latest
          imagePullPolicy: Always
          env:
            - name: CHAOS_RUNNER_IMAGE
              value: "litmuschaos.docker.scarf.sh/litmuschaos/chaos-runner:latest"
            - name: WATCH_NAMESPACE
`

func TestInstallLitmus(t *testing.T) {
	dir := inTempDir(t)
	calls := stubKubectl(t, 0)
	source := filepath.Join(dir, "operator.yaml")
	if err := ioutil.WriteFile(source, []byte(sampleOperator), 0644); err != nil {
		t.Fatal(err)
	}

	details := &types.TestDetails{
		InstallLitmus:   source,
		OperatorImage:   "litmuschaos/chaos-operator:ci",
		RunnerImage:     "litmuschaos/chaos-runner:ci",
		ImagePullPolicy: "IfNotPresent",
	}
	if err := InstallLitmus(details); err != nil {
		t.Fatalf("InstallLitmus failed: %v", err)
	}

	installed := readFile(t, filepath.Join(dir, "install-litmus.yaml"))
	for _, want := range []string{
		"image: litmuschaos/chaos-operator:ci",
		"imagePullPolicy: IfNotPresent",
		"value: 'litmuschaos/chaos-runner:ci'",
	} {
		if !strings.Contains(installed, want) {
			t.Errorf("the installed manifest is missing %q:\n%s", want, installed)
		}
	}
	if got := recordedCalls(t, calls); len(got) != 1 || got[0] != "apply -f install-litmus.yaml" {
		t.Fatalf("unexpected kubectl calls %q", got)
	}
}

func TestInstallLitmusErrors(t *testing.T) {
	dir := inTempDir(t)
	stubKubectl(t, 0)

	if err := InstallLitmus(&types.TestDetails{InstallLitmus: filepath.Join(dir, "missing.yaml")}); err == nil || !strings.Contains(err.Error(), "fetch litmus operator file") {
		t.Errorf("expected the fetch error, got %v", err)
	}

	// a manifest without the operator image cannot be customised
	source := filepath.Join(dir, "other.yaml")
	if err := ioutil.WriteFile(source, []byte("kind: Deployment\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := InstallLitmus(&types.TestDetails{InstallLitmus: source}); err == nil || !strings.Contains(err.Error(), "operator image") {
		t.Errorf("expected the operator image error, got %v", err)
	}

	// kubectl failing to apply the manifest is reported
	good := filepath.Join(dir, "operator.yaml")
	if err := ioutil.WriteFile(good, []byte(sampleOperator), 0644); err != nil {
		t.Fatal(err)
	}
	stubKubectl(t, 1)
	details := &types.TestDetails{InstallLitmus: good, OperatorImage: "op:ci", RunnerImage: "runner:ci", ImagePullPolicy: "Always"}
	if err := InstallLitmus(details); err == nil || !strings.Contains(err.Error(), "apply litmus installation file") {
		t.Errorf("expected the apply error, got %v", err)
	}
}

func TestInstallAdminRbac(t *testing.T) {
	dir := inTempDir(t)
	calls := stubKubectl(t, 0)
	source := filepath.Join(dir, "rbac.yaml")
	if err := ioutil.WriteFile(source, []byte("metadata:\n  namespace: litmus\n"), 0644); err != nil {
		t.Fatal(err)
	}

	name := "coverage-test-" + filepath.Base(dir)
	target := "/tmp/" + name + "-sa.yaml"
	t.Cleanup(func() { os.Remove(target) })

	details := &types.TestDetails{ExperimentName: name, AdminRbacPath: source, ChaosNamespace: "chaos"}
	if err := InstallAdminRbac(details); err != nil {
		t.Fatalf("InstallAdminRbac failed: %v", err)
	}
	if got := readFile(t, target); !strings.Contains(got, "namespace: chaos") {
		t.Errorf("the namespace of the rbac was not updated: %q", got)
	}
	if got := recordedCalls(t, calls); len(got) != 1 || got[0] != "apply -f "+target+" -n chaos" {
		t.Fatalf("unexpected kubectl calls %q", got)
	}

	if err := InstallAdminRbac(&types.TestDetails{ExperimentName: name, AdminRbacPath: filepath.Join(dir, "missing.yaml")}); err == nil {
		t.Error("expected an error for an rbac file that does not exist")
	}
	stubKubectl(t, 1)
	if err := InstallAdminRbac(details); err == nil {
		t.Error("expected an error when kubectl fails")
	}
}

func TestSetEnv(t *testing.T) {
	envDetails := &ENVDetails{ENV: map[string]string{}}
	envDetails.SetEnv("A", "1").SetEnv("EMPTY", "").SetEnv("B", "2")
	if len(envDetails.ENV) != 2 || envDetails.ENV["A"] != "1" || envDetails.ENV["B"] != "2" {
		t.Fatalf("unexpected env %v", envDetails.ENV)
	}
	if _, found := envDetails.ENV["EMPTY"]; found {
		t.Error("an empty value should not be set")
	}
}

func TestIsFinalResultPhase(t *testing.T) {
	for phase, want := range map[string]bool{
		"Completed":                 true,
		"CompletedWithProbeFailure": true,
		"Stopped":                   true,
		"Running":                   false,
		"Awaited":                   false,
		"Error":                     false,
		"":                          false,
	} {
		if got := isFinalResultPhase(phase); got != want {
			t.Errorf("isFinalResultPhase(%q) = %v, want %v", phase, got, want)
		}
	}
}
