package k8s

import (
	"context"
	"io"
	"testing"

	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/utils/ptr"
)

func TestParseServiceURL(t *testing.T) {
	tests := []struct {
		name     string
		url      string
		wantNil  bool
		wantName string
		wantNS   string
		wantPort int
	}{
		{
			name:     "standard svc URL with port",
			url:      "http://prometheus-server.monitoring.svc:9090",
			wantName: "prometheus-server",
			wantNS:   "monitoring",
			wantPort: 9090,
		},
		{
			name:     "svc.cluster.local URL",
			url:      "http://victoria-metrics-single-server.monitoring.svc.cluster.local:8428",
			wantName: "victoria-metrics-single-server",
			wantNS:   "monitoring",
			wantPort: 8428,
		},
		{
			name:     "svc URL without port defaults to 80",
			url:      "http://my-service.default.svc",
			wantName: "my-service",
			wantNS:   "default",
			wantPort: 80,
		},
		{
			name:     "svc URL with path",
			url:      "http://prometheus.monitoring.svc:9090/api/v1/query",
			wantName: "prometheus",
			wantNS:   "monitoring",
			wantPort: 9090,
		},
		{
			name:    "localhost URL returns nil",
			url:     "http://localhost:9090",
			wantNil: true,
		},
		{
			name:    "external domain returns nil",
			url:     "https://prometheus.example.com:9090",
			wantNil: true,
		},
		{
			name:    "empty string returns nil",
			url:     "",
			wantNil: true,
		},
		{
			name:    "IP address returns nil",
			url:     "http://10.0.0.1:9090",
			wantNil: true,
		},
		{
			name:     "https svc URL",
			url:      "https://my-svc.kube-system.svc:443",
			wantName: "my-svc",
			wantNS:   "kube-system",
			wantPort: 443,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ref := ParseServiceURL(tt.url)
			if tt.wantNil {
				if ref != nil {
					t.Errorf("ParseServiceURL(%q) = %+v, want nil", tt.url, ref)
				}
				return
			}
			if ref == nil {
				t.Fatalf("ParseServiceURL(%q) = nil, want non-nil", tt.url)
			}
			if ref.Name != tt.wantName {
				t.Errorf("Name = %q, want %q", ref.Name, tt.wantName)
			}
			if ref.Namespace != tt.wantNS {
				t.Errorf("Namespace = %q, want %q", ref.Namespace, tt.wantNS)
			}
			if ref.Port != tt.wantPort {
				t.Errorf("Port = %d, want %d", ref.Port, tt.wantPort)
			}
		})
	}
}

func TestFindPodForService(t *testing.T) {
	ctx := context.Background()

	t.Run("finds ready pod", func(t *testing.T) {
		clientset := fake.NewSimpleClientset(&discoveryv1.EndpointSlice{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "my-service-abc",
				Namespace: "default",
				Labels:    map[string]string{"kubernetes.io/service-name": "my-service"},
			},
			Endpoints: []discoveryv1.Endpoint{
				{
					Addresses: []string{"10.0.0.1"},
					Conditions: discoveryv1.EndpointConditions{
						Ready: ptr.To(true),
					},
					TargetRef: &corev1.ObjectReference{
						Kind: "Pod",
						Name: "my-pod-abc",
					},
				},
			},
		})

		svcRef := &ServiceRef{Name: "my-service", Namespace: "default", Port: 80}
		podName, err := findPodForService(ctx, clientset, svcRef)
		if err != nil {
			t.Fatalf("findPodForService: %v", err)
		}
		if podName != "my-pod-abc" {
			t.Errorf("podName = %q, want %q", podName, "my-pod-abc")
		}
	})

	t.Run("falls back to not-ready pod", func(t *testing.T) {
		clientset := fake.NewSimpleClientset(&discoveryv1.EndpointSlice{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "my-service-def",
				Namespace: "default",
				Labels:    map[string]string{"kubernetes.io/service-name": "my-service"},
			},
			Endpoints: []discoveryv1.Endpoint{
				{
					Addresses: []string{"10.0.0.2"},
					Conditions: discoveryv1.EndpointConditions{
						Ready: ptr.To(false),
					},
					TargetRef: &corev1.ObjectReference{
						Kind: "Pod",
						Name: "my-pod-starting",
					},
				},
			},
		})

		svcRef := &ServiceRef{Name: "my-service", Namespace: "default", Port: 80}
		podName, err := findPodForService(ctx, clientset, svcRef)
		if err != nil {
			t.Fatalf("findPodForService: %v", err)
		}
		if podName != "my-pod-starting" {
			t.Errorf("podName = %q, want %q", podName, "my-pod-starting")
		}
	})

	t.Run("no pods error", func(t *testing.T) {
		clientset := fake.NewSimpleClientset(&discoveryv1.EndpointSlice{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "my-service-ghi",
				Namespace: "default",
				Labels:    map[string]string{"kubernetes.io/service-name": "my-service"},
			},
			Endpoints: []discoveryv1.Endpoint{},
		})

		svcRef := &ServiceRef{Name: "my-service", Namespace: "default", Port: 80}
		_, err := findPodForService(ctx, clientset, svcRef)
		if err == nil {
			t.Fatal("expected error when no pods found")
		}
	})

	t.Run("no endpoint slices error", func(t *testing.T) {
		clientset := fake.NewSimpleClientset()

		svcRef := &ServiceRef{Name: "nonexistent", Namespace: "default", Port: 80}
		_, err := findPodForService(ctx, clientset, svcRef)
		if err == nil {
			t.Fatal("expected error for nonexistent service")
		}
	})
}

func TestResolvePrometheusAccess_NonClusterURL(t *testing.T) {
	ctx := context.Background()
	clientset := fake.NewSimpleClientset()

	// A localhost URL should be returned as-is with no tunnel
	url, tunnel, err := ResolvePrometheusAccess(
		ctx, clientset, nil,
		"http://localhost:9090", false, false, io.Discard,
	)
	if err != nil {
		t.Fatalf("ResolvePrometheusAccess: %v", err)
	}
	if tunnel != nil {
		t.Error("expected nil tunnel for localhost URL")
	}
	if url != "http://localhost:9090" {
		t.Errorf("url = %q, want %q", url, "http://localhost:9090")
	}
}

func TestResolvePrometheusAccess_NoPortForward(t *testing.T) {
	ctx := context.Background()

	// Create a fake clientset with a service so DiscoverPrometheusURL succeeds
	clientset := fake.NewSimpleClientset(&corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "prometheus-server",
			Namespace: "monitoring",
		},
	})

	// With noPortForward=true, in-cluster URL should be returned with warning
	url, tunnel, err := ResolvePrometheusAccess(
		ctx, clientset, nil,
		"http://prometheus-server.monitoring.svc:80", true, false, io.Discard,
	)
	if err != nil {
		t.Fatalf("ResolvePrometheusAccess: %v", err)
	}
	if tunnel != nil {
		t.Error("expected nil tunnel with noPortForward")
	}
	if url != "http://prometheus-server.monitoring.svc:80" {
		t.Errorf("url = %q, expected in-cluster URL", url)
	}
}

func TestPortForwardTunnel_Close_NilSafe(t *testing.T) {
	var tunnel *PortForwardTunnel
	// Should not panic
	tunnel.Close()
}
