package k8s

import (
	"context"
	"fmt"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// Well-known Prometheus service names and namespaces.
var wellKnownPrometheus = []struct {
	Namespace string
	Name      string
	Port      int
}{
	{"monitoring", "prometheus-server", 80},
	{"monitoring", "prometheus-kube-prometheus-prometheus", 9090},
	{"prometheus", "prometheus-server", 80},
	{"kube-system", "prometheus", 9090},
}

const prometheusAnnotation = "prometheus.io/scrape"

// DiscoverPrometheusURL attempts to find a Prometheus server in the cluster.
// Priority: explicit URL > well-known services > annotation scan.
func DiscoverPrometheusURL(ctx context.Context, clientset kubernetes.Interface, explicitURL string) (string, error) {
	if explicitURL != "" {
		return strings.TrimRight(explicitURL, "/"), nil
	}

	// Check well-known service locations
	for _, wk := range wellKnownPrometheus {
		svc, err := clientset.CoreV1().Services(wk.Namespace).Get(ctx, wk.Name, metav1.GetOptions{})
		if err == nil && svc != nil {
			return fmt.Sprintf("http://%s.%s.svc:%d", wk.Name, wk.Namespace, wk.Port), nil
		}
	}

	// Scan for services with prometheus annotation
	namespaces := []string{"monitoring", "prometheus", "kube-system", "default"}
	for _, ns := range namespaces {
		services, err := clientset.CoreV1().Services(ns).List(ctx, metav1.ListOptions{})
		if err != nil {
			continue
		}
		for _, svc := range services.Items {
			if svc.Annotations[prometheusAnnotation] == "true" {
				port := 9090
				if len(svc.Spec.Ports) > 0 {
					port = int(svc.Spec.Ports[0].Port)
				}
				return fmt.Sprintf("http://%s.%s.svc:%d", svc.Name, svc.Namespace, port), nil
			}
		}
	}

	return "", fmt.Errorf("prometheus server not found: use --prometheus-url to specify")
}
