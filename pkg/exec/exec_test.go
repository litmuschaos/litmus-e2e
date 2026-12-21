package pkg

import "testing"

func TestSetExecCommandAttributes(t *testing.T) {
	details := PodDetails{}
	SetExecCommandAttributes(&details, "web-1", "nginx", "app-ns")
	if details.PodName != "web-1" || details.ContainerName != "nginx" || details.Namespace != "app-ns" {
		t.Fatalf("unexpected pod details %+v", details)
	}

	// calling it again replaces the previous values
	SetExecCommandAttributes(&details, "web-2", "sidecar", "other-ns")
	if details.PodName != "web-2" || details.ContainerName != "sidecar" || details.Namespace != "other-ns" {
		t.Fatalf("unexpected pod details %+v", details)
	}
}
