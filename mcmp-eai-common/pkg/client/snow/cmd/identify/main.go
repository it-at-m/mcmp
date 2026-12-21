// Command identify reconciles a load balancer service or a Kubernetes
// namespace in ServiceNow through the Identify and Reconcile API.
//
// Every value which is not passed as a flag is asked interactively; credentials
// and endpoint are read from the SNOW_* environment variables, identical to the
// other snow CLI commands.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow/cmd/internal/prompt"
)

// Exit codes of the command. Usage errors (invalid input) are separated from
// runtime errors (ServiceNow rejected the request), so the command stays usable
// in scripts.
const (
	exitRequest = 1
	exitUsage   = 2
)

// Supported modes of the command. They are used as flag value as well as in the
// interactive question, so they are defined only once.
const (
	modeLoadBalancer = "lb"
	modeNamespace    = "ns"

	// modeList is the readable list of all modes for error messages and usage text.
	modeList = "lb, ns"
)

const usageText = `Usage:
  identify [flags]

Every value which is not passed as a flag is asked interactively, so
"identify" alone starts a complete dialog.

General flags:
  -mode  lb (load balancer service) or ns (kubernetes namespace)

Load balancer flags (-mode lb):
  -service-name      name of the load balancer service
  -service-hostname  hostname of the load balancer service
  -service-ip        IP address of the load balancer service
  -service-port      port of the load balancer service (1-65535)
  -serial-number     serial number of the load balancer device
  -lb-name           name of the load balancer device

Kubernetes namespace flags (-mode ns):
  -k8s-uid          k8s_uid of the namespace
  -name             name of the namespace
  -cluster-k8s-uid  k8s_uid of the cluster
  -environment      environment of the namespace: Production or Test

Only the flags of the selected mode are used; the flags of the other mode are
ignored, so a dialog can be started with the values of the current run.

Required environment variables:
  SNOW_OAUTH_URL          OAuth token URL (e.g. https://.../oauth_token.do)
  SNOW_CLIENT_ID          OAuth client ID
  SNOW_CLIENT_SECRET      OAuth client secret
  SNOW_API_ENDPOINT       ServiceNow API base endpoint (e.g. https://instance.service-now.com)
  SNOW_PROXY_URL          HTTP/HTTPS proxy URL

Optional environment variables:
  SNOW_ENABLE_TLS_VERIFY  set to "true" to enable TLS certificate verification
  SNOW_DEBUG              set to "true" to enable debug logging

Examples:
  identify
  identify -mode lb
  identify -mode lb -service-name lb-svc-1 -service-hostname lb-svc-1.example.com \
    -service-ip 10.0.0.10 -service-port 443 -serial-number SN12345 -lb-name bigip-1
  identify -mode ns -k8s-uid ns-uid-1 -name my-namespace \
    -cluster-k8s-uid cluster-uid-1 -environment Production
`

// lbInput bundles the validated values of a load balancer reconcile.
type lbInput struct {
	serviceName     string
	serviceHostname string
	serviceIP       string
	servicePort     int
	serialNumber    string
	lbName          string
}

// nsInput bundles the validated values of a namespace reconcile.
type nsInput struct {
	k8sUID        string
	name          string
	clusterK8sUID string
	environment   snow.CMDBEnvironment
}

func main() {
	var (
		mode string

		serviceName     string
		serviceHostname string
		serviceIP       string
		servicePort     string
		serialNumber    string
		lbName          string

		k8sUID        string
		namespaceName string
		clusterK8sUID string
		environment   string
	)

	flag.StringVar(&mode, "mode", "", "mode of the reconcile: lb (load balancer) or ns (kubernetes namespace), asked if empty")
	flag.StringVar(&serviceName, "service-name", "", "lb: name of the load balancer service (asked if empty)")
	flag.StringVar(&serviceHostname, "service-hostname", "", "lb: hostname of the load balancer service (asked if empty)")
	flag.StringVar(&serviceIP, "service-ip", "", "lb: IP address of the load balancer service (asked if empty)")
	flag.StringVar(&servicePort, "service-port", "", "lb: port of the load balancer service (asked if empty)")
	flag.StringVar(&serialNumber, "serial-number", "", "lb: serial number of the load balancer device (asked if empty)")
	flag.StringVar(&lbName, "lb-name", "", "lb: name of the load balancer device (asked if empty)")
	flag.StringVar(&k8sUID, "k8s-uid", "", "ns: k8s_uid of the namespace (asked if empty)")
	flag.StringVar(&namespaceName, "name", "", "ns: name of the namespace (asked if empty)")
	flag.StringVar(&clusterK8sUID, "cluster-k8s-uid", "", "ns: k8s_uid of the cluster (asked if empty)")
	flag.StringVar(&environment, "environment", "", "ns: environment, Production or Test (asked if empty)")
	flag.Usage = func() {
		fmt.Fprint(os.Stderr, usageText)
		flag.PrintDefaults()
	}
	flag.Parse()

	if flag.NArg() != 0 {
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(exitUsage)
	}

	reader := prompt.New()

	modeValue, err := reader.AskUnlessSet(mode, "Mode (lb, ns)", "", validateMode)
	if err != nil {
		failUsage(err)
	}

	ctx := context.Background()

	switch modeValue {
	case modeLoadBalancer:
		input, inputErr := collectLoadBalancerInput(reader, serviceName, serviceHostname,
			serviceIP, servicePort, serialNumber, lbName)
		if inputErr != nil {
			failUsage(inputErr)
		}
		printLoadBalancerSummary(input)

		// The client is created after the input is complete, so a typo does not
		// cost an OAuth connection.
		client := newSnowClient()
		resp, reqErr := client.IdentifyReconcileLoadBalancer(ctx,
			input.serviceName, input.serviceHostname, input.serviceIP,
			input.servicePort, input.serialNumber, input.lbName)
		if reqErr != nil {
			failRequest(reqErr)
		}
		printResponse(resp)

	case modeNamespace:
		input, inputErr := collectNamespaceInput(reader, k8sUID, namespaceName,
			clusterK8sUID, environment)
		if inputErr != nil {
			failUsage(inputErr)
		}
		printNamespaceSummary(input)

		client := newSnowClient()
		resp, reqErr := client.IdentifyReconcileKubernetesNamespace(ctx,
			input.k8sUID, input.name, input.clusterK8sUID, input.environment)
		if reqErr != nil {
			failRequest(reqErr)
		}
		printResponse(resp)
	}
}

// failUsage reports invalid input or wrong usage and exits with exitUsage.
// Callers can rely on the function not returning, so no else branch is needed.
func failUsage(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(exitUsage)
}

// failRequest reports a failed request against ServiceNow and exits with
// exitRequest.
func failRequest(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(exitRequest)
}

// newSnowClient builds a ServiceNow client from environment variables. It exits
// with a non-zero status code when the configuration is missing or invalid, so
// the error path does not have to be repeated by the callers.
func newSnowClient() *snow.Client {
	cfg := snow.ClientConfig{
		Debug:           os.Getenv("SNOW_DEBUG") == "true",
		AuthServerURL:   os.Getenv("SNOW_OAUTH_URL"),
		ClientID:        os.Getenv("SNOW_CLIENT_ID"),
		ClientSecret:    os.Getenv("SNOW_CLIENT_SECRET"),
		ApiEndpoint:     os.Getenv("SNOW_API_ENDPOINT"),
		ProxyURL:        os.Getenv("SNOW_PROXY_URL"),
		EnableTLSVerify: os.Getenv("SNOW_ENABLE_TLS_VERIFY") == "true",
		RequestTimeout:  30 * time.Second,
	}

	client, err := snow.NewClient(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to create snow client (check SNOW_* environment variables): %v\n", err)
		os.Exit(exitRequest)
	}
	return client
}

// validateMode is the input validator of the mode question and the -mode flag.
func validateMode(value string) error {
	switch value {
	case modeLoadBalancer, modeNamespace:
		return nil
	default:
		return fmt.Errorf("unknown mode %q, allowed values are %s", value, modeList)
	}
}

// validatePort is the input validator of the service port question and the
// -service-port flag.
func validatePort(value string) error {
	port, err := strconv.Atoi(value)
	if err != nil {
		return fmt.Errorf("%q is not a number", value)
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("port %d is out of range 1-65535", port)
	}
	return nil
}

// validateEnvironment reuses the client parser, so the CLI accepts exactly the
// environments the ServiceNow client accepts.
func validateEnvironment(value string) error {
	_, err := snow.ParseCMDBEnvironment(value)
	return err
}

// collectLoadBalancerInput asks for every load balancer value which was not
// passed as a flag and returns the complete, validated input.
func collectLoadBalancerInput(reader *prompt.Reader, serviceName, serviceHostname, serviceIP, servicePort, serialNumber, lbName string) (*lbInput, error) {
	name, err := reader.AskUnlessSet(serviceName, "Service name", "", nil)
	if err != nil {
		return nil, err
	}

	hostname, err := reader.AskUnlessSet(serviceHostname, "Service hostname", "", nil)
	if err != nil {
		return nil, err
	}

	ip, err := reader.AskUnlessSet(serviceIP, "Service IP address", "", nil)
	if err != nil {
		return nil, err
	}

	portValue, err := reader.AskUnlessSet(servicePort, "Service port", "", validatePort)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(portValue)
	if err != nil {
		return nil, fmt.Errorf("invalid service port %q: %w", portValue, err)
	}

	serial, err := reader.AskUnlessSet(serialNumber, "Load balancer serial number", "", nil)
	if err != nil {
		return nil, err
	}

	deviceName, err := reader.AskUnlessSet(lbName, "Load balancer name", "", nil)
	if err != nil {
		return nil, err
	}

	return &lbInput{
		serviceName:     name,
		serviceHostname: hostname,
		serviceIP:       ip,
		servicePort:     port,
		serialNumber:    serial,
		lbName:          deviceName,
	}, nil
}

// collectNamespaceInput asks for every namespace value which was not passed as
// a flag and returns the complete, validated input.
func collectNamespaceInput(reader *prompt.Reader, k8sUID, name, clusterK8sUID, environment string) (*nsInput, error) {
	namespaceUID, err := reader.AskUnlessSet(k8sUID, "Kubernetes namespace UID", "", nil)
	if err != nil {
		return nil, err
	}

	namespaceName, err := reader.AskUnlessSet(name, "Kubernetes namespace name", "", nil)
	if err != nil {
		return nil, err
	}

	clusterUID, err := reader.AskUnlessSet(clusterK8sUID, "Kubernetes cluster UID", "", nil)
	if err != nil {
		return nil, err
	}

	environmentValue, err := reader.AskUnlessSet(environment,
		"Environment (Production, Test)", "", validateEnvironment)
	if err != nil {
		return nil, err
	}
	parsedEnvironment, err := snow.ParseCMDBEnvironment(environmentValue)
	if err != nil {
		return nil, err
	}

	return &nsInput{
		k8sUID:        namespaceUID,
		name:          namespaceName,
		clusterK8sUID: clusterUID,
		environment:   parsedEnvironment,
	}, nil
}

// printLoadBalancerSummary writes the collected input to stderr before the
// request is sent, so a typo can be spotted while the command still runs.
func printLoadBalancerSummary(input *lbInput) {
	fmt.Fprintf(os.Stderr, "\nReconciling load balancer service:\n")
	fmt.Fprintf(os.Stderr, "  service name : %s\n", input.serviceName)
	fmt.Fprintf(os.Stderr, "  hostname     : %s\n", input.serviceHostname)
	fmt.Fprintf(os.Stderr, "  ip address   : %s\n", input.serviceIP)
	fmt.Fprintf(os.Stderr, "  port         : %d\n", input.servicePort)
	fmt.Fprintf(os.Stderr, "  serial number: %s\n", input.serialNumber)
	fmt.Fprintf(os.Stderr, "  lb name      : %s\n\n", input.lbName)
}

// printNamespaceSummary writes the collected input to stderr before the request
// is sent, so a typo can be spotted while the command still runs.
func printNamespaceSummary(input *nsInput) {
	fmt.Fprintf(os.Stderr, "\nReconciling Kubernetes namespace:\n")
	fmt.Fprintf(os.Stderr, "  k8s uid        : %s\n", input.k8sUID)
	fmt.Fprintf(os.Stderr, "  name           : %s\n", input.name)
	fmt.Fprintf(os.Stderr, "  cluster k8s uid: %s\n", input.clusterK8sUID)
	fmt.Fprintf(os.Stderr, "  environment    : %s\n\n", input.environment)
}

// printResponse writes the Identify and Reconcile result in a readable form to
// stdout, so the reconciled CI can be inspected manually.
func printResponse(resp snow.IdentifyReconcileCiResult) {
	b, err := json.MarshalIndent(resp, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to marshal response: %v\n", err)
		os.Exit(exitRequest)
	}
	fmt.Println(string(b))
}
