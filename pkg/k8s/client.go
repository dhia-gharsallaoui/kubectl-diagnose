package k8s

import (
	"fmt"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// Client wraps the Kubernetes clientset with kubeconfig handling.
type Client struct {
	Clientset  kubernetes.Interface
	RestConfig *rest.Config
}

// NewClient creates a Client from kubeconfig path and context name.
// If kubeconfig is empty, the default loading rules apply (~/.kube/config, KUBECONFIG env).
// If context is empty, the current context is used.
func NewClient(kubeconfig, context string) (*Client, error) {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	if kubeconfig != "" {
		rules.ExplicitPath = kubeconfig
	}

	overrides := &clientcmd.ConfigOverrides{}
	if context != "" {
		overrides.CurrentContext = context
	}

	config := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, overrides)
	restConfig, err := config.ClientConfig()
	if err != nil {
		return nil, fmt.Errorf("building kubernetes config: %w", err)
	}

	clientset, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("creating kubernetes client: %w", err)
	}

	return &Client{
		Clientset:  clientset,
		RestConfig: restConfig,
	}, nil
}

// NewClientFromInterface wraps an existing clientset (useful for testing).
func NewClientFromInterface(clientset kubernetes.Interface) *Client {
	return &Client{Clientset: clientset}
}
