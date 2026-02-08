package k8s

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/portforward"
	"k8s.io/client-go/transport/spdy"
)

// ServiceRef holds parsed information about a Kubernetes in-cluster service URL.
type ServiceRef struct {
	Name      string
	Namespace string
	Port      int
}

// PortForwardTunnel represents an active port-forward connection.
type PortForwardTunnel struct {
	LocalPort uint16
	stopChan  chan struct{}
	fw        *portforward.PortForwarder
}

// Close shuts down the port-forward tunnel.
func (t *PortForwardTunnel) Close() {
	if t == nil {
		return
	}
	close(t.stopChan)
	if t.fw != nil {
		t.fw.Close()
	}
}

// LocalURL returns the localhost URL for the forwarded port.
func (t *PortForwardTunnel) LocalURL() string {
	return fmt.Sprintf("http://localhost:%d", t.LocalPort)
}

// svcURLPattern matches in-cluster Kubernetes service URLs:
//   - http://name.namespace.svc:port
//   - http://name.namespace.svc.cluster.local:port
//   - http://name.namespace.svc (default port 80)
var svcURLPattern = regexp.MustCompile(
	`^https?://([a-z0-9](?:[a-z0-9-]*[a-z0-9])?)\.([a-z0-9](?:[a-z0-9-]*[a-z0-9])?)\.svc(?:\.cluster\.local)?(?::(\d+))?(?:/.*)?$`,
)

// ParseServiceURL parses an in-cluster Kubernetes service URL and returns
// a ServiceRef. Returns nil if the URL is not an in-cluster service URL
// (e.g. localhost, external domain).
func ParseServiceURL(rawURL string) *ServiceRef {
	m := svcURLPattern.FindStringSubmatch(rawURL)
	if m == nil {
		return nil
	}

	port := 80
	if m[3] != "" {
		if p, err := strconv.Atoi(m[3]); err == nil {
			port = p
		}
	}

	return &ServiceRef{
		Name:      m[1],
		Namespace: m[2],
		Port:      port,
	}
}

// IsInCluster returns true if we're running inside a Kubernetes cluster
// by checking for the service account token mount.
func IsInCluster() bool {
	_, err := os.Stat("/var/run/secrets/kubernetes.io/serviceaccount/token")
	return err == nil
}

// findPodForService looks up EndpointSlices for a service and returns the
// name of the first ready pod.
func findPodForService(ctx context.Context, clientset kubernetes.Interface, svcRef *ServiceRef) (string, error) {
	slices, err := clientset.DiscoveryV1().EndpointSlices(svcRef.Namespace).List(ctx, metav1.ListOptions{
		LabelSelector: fmt.Sprintf("kubernetes.io/service-name=%s", svcRef.Name),
	})
	if err != nil {
		return "", fmt.Errorf("listing endpoint slices for %s/%s: %w", svcRef.Namespace, svcRef.Name, err)
	}

	// First pass: find a ready pod
	for _, slice := range slices.Items {
		for _, ep := range slice.Endpoints {
			if ep.Conditions.Ready != nil && *ep.Conditions.Ready && ep.TargetRef != nil && ep.TargetRef.Kind == "Pod" {
				return ep.TargetRef.Name, nil
			}
		}
	}

	// Fallback: any pod (may be starting up)
	for _, slice := range slices.Items {
		for _, ep := range slice.Endpoints {
			if ep.TargetRef != nil && ep.TargetRef.Kind == "Pod" {
				return ep.TargetRef.Name, nil
			}
		}
	}

	return "", fmt.Errorf("no pods found in endpoint slices for service %s/%s", svcRef.Namespace, svcRef.Name)
}

// SetupPortForward establishes a port-forward tunnel to a pod backing the given service.
func SetupPortForward(ctx context.Context, clientset kubernetes.Interface, restConfig *rest.Config, svcRef *ServiceRef, errOut io.Writer) (*PortForwardTunnel, error) {
	podName, err := findPodForService(ctx, clientset, svcRef)
	if err != nil {
		return nil, err
	}

	// Build the URL for the portforward subresource
	reqURL := clientset.CoreV1().RESTClient().Post().
		Resource("pods").
		Namespace(svcRef.Namespace).
		Name(podName).
		SubResource("portforward").
		URL()

	transport, upgrader, err := spdy.RoundTripperFor(restConfig)
	if err != nil {
		return nil, fmt.Errorf("creating SPDY round-tripper: %w", err)
	}

	dialer := spdy.NewDialer(upgrader, &http.Client{Transport: transport}, http.MethodPost, reqURL)

	stopChan := make(chan struct{})
	readyChan := make(chan struct{})

	// Port spec: "0:<remotePort>" means random local port
	ports := []string{fmt.Sprintf("0:%d", svcRef.Port)}

	fw, err := portforward.New(dialer, ports, stopChan, readyChan, io.Discard, errOut)
	if err != nil {
		return nil, fmt.Errorf("creating port-forwarder: %w", err)
	}

	// Start the forwarder in a goroutine
	errChan := make(chan error, 1)
	go func() {
		errChan <- fw.ForwardPorts()
	}()

	// Wait for the forwarder to be ready or fail
	select {
	case <-readyChan:
		// Port-forward is ready
	case err := <-errChan:
		return nil, fmt.Errorf("port-forward failed: %w", err)
	case <-ctx.Done():
		close(stopChan)
		return nil, ctx.Err()
	}

	// Get the assigned local port
	forwardedPorts, err := fw.GetPorts()
	if err != nil {
		close(stopChan)
		return nil, fmt.Errorf("getting forwarded ports: %w", err)
	}

	if len(forwardedPorts) == 0 {
		close(stopChan)
		return nil, fmt.Errorf("no ports forwarded")
	}

	return &PortForwardTunnel{
		LocalPort: forwardedPorts[0].Local,
		stopChan:  stopChan,
		fw:        fw,
	}, nil
}

// ResolvePrometheusAccess discovers the Prometheus URL and sets up port-forwarding
// if needed. Returns the accessible URL, an optional tunnel (caller must Close),
// and any error.
func ResolvePrometheusAccess(
	ctx context.Context,
	clientset kubernetes.Interface,
	restConfig *rest.Config,
	explicitURL string,
	noPortForward bool,
	verbose bool,
	errOut io.Writer,
) (string, *PortForwardTunnel, error) {
	// Discover URL (explicit or auto-discovered)
	promURL, err := DiscoverPrometheusURL(ctx, clientset, explicitURL)
	if err != nil {
		return "", nil, err
	}

	// Check if it's an in-cluster URL
	svcRef := ParseServiceURL(promURL)
	if svcRef == nil {
		// Not an in-cluster URL (localhost, external domain) — use as-is
		return promURL, nil, nil
	}

	// It is an in-cluster URL. Are we in-cluster?
	if IsInCluster() {
		// DNS will resolve — use as-is
		return promURL, nil, nil
	}

	// We're outside the cluster. Need port-forward?
	if noPortForward {
		fmt.Fprintf(errOut, "Warning: %s is an in-cluster URL but port-forwarding is disabled\n", promURL)
		return promURL, nil, nil
	}

	if restConfig == nil {
		return promURL, nil, fmt.Errorf("cannot port-forward: no REST config available")
	}

	if verbose {
		fmt.Fprintf(errOut, "Setting up port-forward to %s/%s:%d ...\n", svcRef.Namespace, svcRef.Name, svcRef.Port)
	}

	tunnel, err := SetupPortForward(ctx, clientset, restConfig, svcRef, errOut)
	if err != nil {
		return "", nil, fmt.Errorf("auto port-forward to %s: %w", promURL, err)
	}

	localURL := tunnel.LocalURL()

	// Preserve path from original URL if present
	if parsed, parseErr := url.Parse(promURL); parseErr == nil && parsed.Path != "" && parsed.Path != "/" {
		localURL = localURL + strings.TrimRight(parsed.Path, "/")
	}

	if verbose {
		fmt.Fprintf(errOut, "Port-forward established: %s → %s\n", promURL, localURL)
	}

	return localURL, tunnel, nil
}
