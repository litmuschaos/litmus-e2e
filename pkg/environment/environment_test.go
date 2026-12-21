package environment

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/litmuschaos/litmus-e2e/pkg/types"
)

func TestGetenv(t *testing.T) {
	setenv(t, "E2E_TEST_SET", "value")
	setenv(t, "E2E_TEST_EMPTY", "")

	if got := Getenv("E2E_TEST_SET", "default"); got != "value" {
		t.Errorf("Getenv with a set variable = %q, want %q", got, "value")
	}
	if got := Getenv("E2E_TEST_EMPTY", "default"); got != "default" {
		t.Errorf("Getenv with an empty variable = %q, want the default", got)
	}
	if got := Getenv("E2E_TEST_UNSET_VARIABLE", "default"); got != "default" {
		t.Errorf("Getenv with an unset variable = %q, want the default", got)
	}
}

func TestGetENVDefaults(t *testing.T) {
	for _, key := range []string{"OPERATOR_NAME", "CHAOS_NAMESPACE", "APP_NS", "APP_LABEL", "DELAY", "DURATION", "FILL_PERCENTAGE",
		"EXPERIMENT_PATH", "ENGINE_PATH", "NEW_EXPERIMENT_NAME", "REGION", "TOTAL_CHAOS_DURATION", "EXPERIMENT_IMAGE"} {
		setenv(t, key, "")
	}

	details := types.TestDetails{}
	GetENV(&details, "pod-delete", "pod-delete-engine")

	checks := map[string][2]string{
		"ExperimentName":       {details.ExperimentName, "pod-delete"},
		"EngineName":           {details.EngineName, "pod-delete-engine"},
		"OperatorName":         {details.OperatorName, "chaos-operator-ce"},
		"ChaosNamespace":       {details.ChaosNamespace, "litmus"},
		"AppNS":                {details.AppNS, "litmus"},
		"AppLabel":             {details.AppLabel, "run=nginx"},
		"NewExperimentName":    {details.NewExperimentName, "pod-delete"},
		"Region":               {details.Region, "us-west-1"},
		"ExperimentImage":      {details.ExperimentImage, "litmuschaos/go-runner:ci"},
		"ExperimentPath":       {details.ExperimentPath, "https://hub.litmuschaos.io/api/chaos/master?file=faults/kubernetes/pod-delete/fault.yaml"},
		"EnginePath":           {details.EnginePath, "https://raw.githubusercontent.com/litmuschaos/chaos-charts/master/faults/kubernetes/pod-delete/engine.yaml"},
		"JobCleanUpPolicy":     {details.JobCleanUpPolicy, "retain"},
		"ImagePullPolicy":      {details.ImagePullPolicy, "Always"},
		"UpdateWebsite":        {details.UpdateWebsite, "false"},
		"AnnotationCheck":      {details.AnnotationCheck, "false"},
		"Appkind":              {details.Appkind, "deployment"},
		"RunVersion (Version)": {details.Version, "ci"},
	}
	for name, c := range checks {
		if c[0] != c[1] {
			t.Errorf("%s = %q, want %q", name, c[0], c[1])
		}
	}
	if details.Delay != 5 || details.Duration != 180 || details.FillPercentage != 20 {
		t.Errorf("numeric defaults = delay %d, duration %d, fill %d, want 5, 180, 20", details.Delay, details.Duration, details.FillPercentage)
	}
	if details.ChaosDuration != 0 {
		t.Errorf("ChaosDuration = %d, want 0 when TOTAL_CHAOS_DURATION is not set", details.ChaosDuration)
	}
}

func TestGetENVOverrides(t *testing.T) {
	setenv(t, "CHAOS_NAMESPACE", "chaos")
	setenv(t, "APP_LABEL", "app=web")
	setenv(t, "DELAY", "9")
	setenv(t, "TOTAL_CHAOS_DURATION", "45")
	setenv(t, "EXPERIMENT_PATH", "/tmp/fault.yaml")
	setenv(t, "NEW_EXPERIMENT_NAME", "renamed")

	details := types.TestDetails{}
	GetENV(&details, "container-kill", "engine")

	if details.ChaosNamespace != "chaos" || details.AppLabel != "app=web" || details.ExperimentPath != "/tmp/fault.yaml" || details.NewExperimentName != "renamed" {
		t.Errorf("string overrides were not applied: %+v", details)
	}
	if details.Delay != 9 || details.ChaosDuration != 45 {
		t.Errorf("numeric overrides = delay %d, chaos duration %d, want 9 and 45", details.Delay, details.ChaosDuration)
	}
}

func TestSetFaultPaths(t *testing.T) {
	setenv(t, "EXPERIMENT_PATH", "")
	setenv(t, "ENGINE_PATH", "")

	details := types.TestDetails{}
	SetFaultPaths(&details, "aws", "ec2-stop-by-id")
	if want := "https://hub.litmuschaos.io/api/chaos/master?file=faults/aws/ec2-stop-by-id/fault.yaml"; details.ExperimentPath != want {
		t.Errorf("ExperimentPath = %q, want %q", details.ExperimentPath, want)
	}
	if want := "https://raw.githubusercontent.com/litmuschaos/chaos-charts/master/faults/aws/ec2-stop-by-id/engine.yaml"; details.EnginePath != want {
		t.Errorf("EnginePath = %q, want %q", details.EnginePath, want)
	}

	setenv(t, "EXPERIMENT_PATH", "/local/fault.yaml")
	setenv(t, "ENGINE_PATH", "/local/engine.yaml")
	SetFaultPaths(&details, "aws", "ec2-stop-by-id")
	if details.ExperimentPath != "/local/fault.yaml" || details.EnginePath != "/local/engine.yaml" {
		t.Errorf("the EXPERIMENT_PATH and ENGINE_PATH envs should win, got %q and %q", details.ExperimentPath, details.EnginePath)
	}
}

const testKubeconfig = `apiVersion: v1
kind: Config
clusters:
- name: test
  cluster:
    server: https://127.0.0.1:6443
contexts:
- name: test
  context:
    cluster: test
    user: test
current-context: test
users:
- name: test
  user:
    token: not-a-real-token
`

func writeKubeconfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kubeconfig")
	if err := ioutil.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestGenerateClientSetFromKubeConfig(t *testing.T) {
	setenv(t, "KUBECONFIG", writeKubeconfig(t, testKubeconfig))

	clients := ClientSets{}
	if err := clients.GenerateClientSetFromKubeConfig(); err != nil {
		t.Fatalf("GenerateClientSetFromKubeConfig failed: %v", err)
	}
	if clients.KubeClient == nil || clients.LitmusClient == nil || clients.DynamicClient == nil || clients.KubeConfig == nil {
		t.Fatalf("every client should be set, got %+v", clients)
	}
	if clients.KubeConfig.Host != "https://127.0.0.1:6443" {
		t.Errorf("KubeConfig.Host = %q", clients.KubeConfig.Host)
	}
}

func TestGenerateClientSetFromKubeConfigErrors(t *testing.T) {
	setenv(t, "KUBECONFIG", filepath.Join(t.TempDir(), "missing"))
	clients := ClientSets{}
	if err := clients.GenerateClientSetFromKubeConfig(); err == nil {
		t.Fatal("expected an error for a kubeconfig that does not exist")
	}
	if clients.KubeClient != nil {
		t.Error("no client should be set when the kubeconfig cannot be loaded")
	}

	setenv(t, "KUBECONFIG", writeKubeconfig(t, "this is: [not a kubeconfig"))
	if err := clients.GenerateClientSetFromKubeConfig(); err == nil {
		t.Fatal("expected an error for an invalid kubeconfig")
	}
}

func TestGetKubeConfigInCluster(t *testing.T) {
	// without KUBECONFIG the in-cluster config is used, which fails outside a pod
	setenv(t, "KUBECONFIG", "")
	setenv(t, "KUBERNETES_SERVICE_HOST", "")
	setenv(t, "KUBERNETES_SERVICE_PORT", "")
	if _, err := getKubeConfig(); err == nil || !strings.Contains(err.Error(), "KUBERNETES_SERVICE_HOST") {
		t.Fatalf("expected the in-cluster error, got %v", err)
	}

	setenv(t, "KUBERNETES_SERVICE_HOST", "10.0.0.1")
	setenv(t, "KUBERNETES_SERVICE_PORT", "443")
	// the service account token is not available on a test machine
	if _, err := getKubeConfig(); err == nil {
		if _, statErr := os.Stat("/var/run/secrets/kubernetes.io/serviceaccount/token"); statErr != nil {
			t.Fatal("expected an error without a service account token")
		}
	}
}

// setenv sets an environment variable for the duration of the test. It is used instead of t.Setenv,
// which needs Go 1.17, while go.mod and the pipelines are on Go 1.16.
func setenv(t *testing.T, key, value string) {
	t.Helper()
	old, had := os.LookupEnv(key)
	if err := os.Setenv(key, value); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if had {
			os.Setenv(key, old)
		} else {
			os.Unsetenv(key)
		}
	})
}
