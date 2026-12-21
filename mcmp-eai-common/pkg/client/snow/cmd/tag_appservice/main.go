// Command tag-appservice tags exactly one Configuration Item (CI) to an
// application service in ServiceNow. The appservice number and the CI sys_id
// are asked interactively when they are not passed as flags; credentials and
// endpoint are read from the SNOW_* environment variables, identical to the
// other snow CLI commands.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow/cmd/internal/prompt"
)

const usageText = `Usage:
  tag-appservice [flags]

Every parameter which is not passed as a flag is asked interactively.

Flags:
  -appservice  number of the application service (e.g. SNSVC0000001)
  -ci          sys_id of the CI which should be tagged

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
  tag-appservice
  tag-appservice -appservice SNSVC0000001 -ci 0123456789abcdef0123456789abcdef

The command exits with status code 1 when the CI could not be tagged. An
existing tag is not an error: PostTag treats the ServiceNow message
"There is already a Key Value record with the specified properties" as success.
`

func main() {
	var (
		appServiceNumber string
		ciSysID          string
	)

	flag.StringVar(&appServiceNumber, "appservice", "", "number of the application service (asked if empty)")
	flag.StringVar(&ciSysID, "ci", "", "sys_id of the CI which should be tagged (asked if empty)")
	flag.Usage = func() {
		fmt.Fprint(os.Stderr, usageText)
		flag.PrintDefaults()
	}
	flag.Parse()

	if flag.NArg() != 0 {
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(2)
	}

	reader := prompt.New()

	number, err := reader.AskUnlessSet(appServiceNumber,
		"AppService number (e.g. SNSVC0000001)", "", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}

	sysID, err := reader.AskUnlessSet(ciSysID, "CI sys_id", "", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}

	fmt.Fprintf(os.Stderr, "\nTagging CI %s to appservice %s\n\n", sysID, number)

	client := newSnowClient()

	if err := client.PostTag(number, sysID); err != nil {
		fmt.Fprintf(os.Stderr, "error: failed to tag CI %s to appservice %s: %v\n", sysID, number, err)
		os.Exit(1)
	}

	fmt.Printf("ok: tagged CI %s to appservice %s\n", sysID, number)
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
		os.Exit(1)
	}
	return client
}
