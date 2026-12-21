// Command close-change closes an existing ServiceNow change request through the
// MCMP ServiceNow wrapper API. Values which are not passed as flags are asked
// interactively; credentials and endpoint are read from the SNOW_* environment
// variables, identical to the other snow CLI commands.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/client/snow/cmd/internal/prompt"
)

// inputTimeLayout is the human friendly timestamp format of the dialog and of the
// -start/-end flags. Values in this format are interpreted in berlinLocation.
const inputTimeLayout = "2006-01-02 15:04:05"

// isoTimeLayoutWithoutOffset is accepted as input as well, because RFC3339 is
// sometimes shortened by hand.
const isoTimeLayoutWithoutOffset = "2006-01-02T15:04:05"

// serviceNowTimeLayout is the timestamp format sent to ServiceNow:
// ISO 8601 in UTC with milliseconds and a trailing "Z", e.g.
// "2026-12-10T11:17:30.459Z".
//
// This is exactly the representation the close endpoint of the MCMP ServiceNow app
// accepts. Three details matter:
//   - The space separated "YYYY-MM-DD HH:MM:SS" form is interpreted by
//     GlideDateTime using the display format of the OAuth user and is therefore
//     rejected on instances with another locale ("cannot be parsed to a
//     GlideDateTime object").
//   - A numeric UTC offset such as "+01:00" is rejected as well.
//   - The fractional seconds are mandatory; ""Z" without milliseconds is rejected too.
const serviceNowTimeLayout = "2006-01-02T15:04:05.000Z"

const usageText = `Usage:
  close-change [flags]

Every parameter which is not passed as a flag is asked interactively.

Flags:
  -change      sys_id of the change request which should be closed
  -close-code  one of: successful, successful_issues, unsuccessful
  -notes       close notes passed to ServiceNow
  -start       actual start of the change, "YYYY-MM-DD HH:MM:SS" (Europe/Berlin)
               or RFC3339, e.g. "2026-12-08T16:18:40+01:00" (interactive default: now)
  -end         actual end of the change, "YYYY-MM-DD HH:MM:SS" (Europe/Berlin)
               or RFC3339, e.g. "2026-12-08T17:18:40+01:00" (interactive default: now)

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
  close-change
  close-change -change 1a2b3c4d5e6f -close-code successful \
    -notes "deployment done" -start "2026-12-11 08:00:00" -end "2026-12-11 09:30:00"

The timestamps are sent to ServiceNow as ISO 8601 in UTC with milliseconds, e.g.
"2026-12-10T11:17:30.459Z". This is the only representation the close endpoint of
the MCMP ServiceNow app accepts: the space separated form depends on the display
format of the OAuth user, a numeric offset such as "+01:00" is rejected and the
fractional seconds are mandatory. Values without an explicit offset are interpreted
as Europe/Berlin and converted to UTC before they are sent.
`

// berlinLocation is the time zone used to interpret and to render timestamps
// without an explicit offset. It matches the MCMP scheduler, which also works in
// Europe/Berlin, so the same input produces the same GlideDateTime on both sides.
var berlinLocation = mustLoadLocation("Europe/Berlin")

// mustLoadLocation loads a time zone and falls back to UTC on minimal containers
// without tzdata, so the command never fails because of a missing zone database.
func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: time zone %q is not available (%v), using UTC\n", name, err)
		return time.UTC
	}
	return loc
}

// closeInput bundles the validated values of one interactive run. The parsed
// start and end times are kept, so the summary can show the local input next to
// the UTC value which is sent to ServiceNow.
type closeInput struct {
	changeSysID string
	start       time.Time
	end         time.Time
	request     snow.ChangeCloseRequest
}

func main() {
	var (
		changeSysID string
		closeCode   string
		closeNotes  string
		startDate   string
		endDate     string
	)

	flag.StringVar(&changeSysID, "change", "", "sys_id of the change request to close (asked if empty)")
	flag.StringVar(&closeCode, "close-code", "", "close code: successful, successful_issues or unsuccessful (asked if empty)")
	flag.StringVar(&closeNotes, "notes", "", "close notes passed to ServiceNow (asked if empty)")
	flag.StringVar(&startDate, "start", "", "actual start date (asked if empty)")
	flag.StringVar(&endDate, "end", "", "actual end date (asked if empty)")
	flag.Usage = func() {
		fmt.Fprint(os.Stderr, usageText)
		flag.PrintDefaults()
	}
	flag.Parse()

	if flag.NArg() != 0 {
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(2)
	}

	input, err := collectInput(changeSysID, closeCode, closeNotes, startDate, endDate)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(2)
	}

	printSummary(input)

	client := newSnowClient()

	response, err := client.CloseChangeTicket(input.changeSysID, input.request)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	printResponse(client, response)
}

// collectInput asks for every value which was not passed as a flag and returns
// the validated change close request. The order of the questions follows the
// order of the flags, so the interactive run is easy to follow.
func collectInput(changeSysID, closeCode, closeNotes, startDate, endDate string) (*closeInput, error) {
	reader := prompt.New()

	sysID, err := reader.AskUnlessSet(changeSysID, "Change sys_id", "", nil)
	if err != nil {
		return nil, err
	}

	notes, err := reader.AskUnlessSet(closeNotes, "Close notes", "", nil)
	if err != nil {
		return nil, err
	}

	codeValue, err := reader.AskUnlessSet(closeCode,
		"Close code (successful, successful_issues, unsuccessful)", "", validateCloseCode)
	if err != nil {
		return nil, err
	}
	code, err := parseCloseCode(codeValue)
	if err != nil {
		return nil, err
	}

	// The current time is offered as default, because a change is usually closed
	// right after it happened.
	now := time.Now().In(berlinLocation).Format(inputTimeLayout)

	startValue, err := reader.AskUnlessSet(startDate,
		"Actual start date (YYYY-MM-DD HH:MM:SS or RFC3339)", now, validateTimestamp)
	if err != nil {
		return nil, err
	}
	start, err := parseTimestamp(startValue)
	if err != nil {
		return nil, err
	}

	endValue, err := reader.AskUnlessSet(endDate,
		"Actual end date (YYYY-MM-DD HH:MM:SS or RFC3339)", now, validateTimestamp)
	if err != nil {
		return nil, err
	}
	end, err := parseTimestamp(endValue)
	if err != nil {
		return nil, err
	}

	// Both values are time.Time now, so the comparison also works when one of them
	// was entered with an explicit UTC offset.
	if end.Before(start) {
		return nil, fmt.Errorf("actual end date %s is before actual start date %s",
			end.In(berlinLocation).Format(inputTimeLayout), start.In(berlinLocation).Format(inputTimeLayout))
	}

	return &closeInput{
		changeSysID: sysID,
		start:       start,
		end:         end,
		request: snow.ChangeCloseRequest{
			CloseCode:       code.String(),
			CloseNotes:      notes,
			ActualStartDate: formatServiceNowDateTime(start),
			ActualEndDate:   formatServiceNowDateTime(end),
		},
	}, nil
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

// validateCloseCode is the input validator of the close code question and flag.
func validateCloseCode(value string) error {
	_, err := parseCloseCode(value)
	return err
}

// parseCloseCode converts user input into a validated snow.ChangeCloseCode.
// It reuses the JSON unmarshaller of the client type, so the CLI accepts exactly
// the same values as the ServiceNow API and the mapping is not duplicated here.
func parseCloseCode(value string) (snow.ChangeCloseCode, error) {
	var code snow.ChangeCloseCode
	if err := json.Unmarshal([]byte(strconv.Quote(strings.TrimSpace(value))), &code); err != nil {
		return code, fmt.Errorf("invalid close code %q: allowed values are %s, %s and %s",
			value,
			snow.Successful, snow.SuccessfulIssues, snow.Unsuccessful)
	}
	return code, nil
}

// validateTimestamp is the input validator of the date questions and flags.
func validateTimestamp(value string) error {
	_, err := parseTimestamp(value)
	return err
}

// parseTimestamp parses the user input. Values without an explicit UTC offset are
// interpreted in Europe/Berlin, which is the same zone the interactive default is
// taken from and the zone the scheduler uses.
func parseTimestamp(value string) (time.Time, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return time.Time{}, errors.New("timestamp must not be empty")
	}

	for _, layout := range []string{inputTimeLayout, isoTimeLayoutWithoutOffset, time.RFC3339} {
		parsed, err := time.ParseInLocation(layout, trimmed, berlinLocation)
		if err != nil {
			continue
		}
		return parsed, nil
	}

	return time.Time{}, fmt.Errorf("%q does not match %q, %q or RFC3339",
		trimmed, inputTimeLayout, isoTimeLayoutWithoutOffset)
}

// formatServiceNowDateTime renders the value in the format sent to ServiceNow:
// ISO 8601 in UTC with milliseconds, e.g. "2026-12-10T11:17:30.459Z". The value is
// converted to UTC first, so the result does not depend on the time zone of the
// machine or on the display format of the OAuth user.
func formatServiceNowDateTime(t time.Time) string {
	return t.UTC().Format(serviceNowTimeLayout)
}

// printSummary writes the collected input to stderr before the request is sent,
// so a typo can be spotted while the command still runs interactively. Both the
// entered local time and the value sent to ServiceNow are shown.
func printSummary(input *closeInput) {
	fmt.Fprintf(os.Stderr, "\nClosing change:\n")
	fmt.Fprintf(os.Stderr, "  change : %s\n", input.changeSysID)
	fmt.Fprintf(os.Stderr, "  code   : %s\n", input.request.CloseCode)
	fmt.Fprintf(os.Stderr, "  notes  : %s\n", input.request.CloseNotes)
	fmt.Fprintf(os.Stderr, "  start  : %s (%s) -> %s (sent)\n",
		input.start.In(berlinLocation).Format(inputTimeLayout), berlinLocation, input.request.ActualStartDate)
	fmt.Fprintf(os.Stderr, "  end    : %s (%s) -> %s (sent)\n\n",
		input.end.In(berlinLocation).Format(inputTimeLayout), berlinLocation, input.request.ActualEndDate)
}

// printResponse writes the closed change in a readable form to stdout and adds
// the web UI link of the change, so the result can be verified manually.
func printResponse(client *snow.Client, response snow.ChangeResponse) {
	b, err := json.MarshalIndent(response, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to marshal response: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(string(b))

	if response.SysID == "" {
		return
	}
	link, err := client.GetChangeURL(response.SysID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: failed to build the change URL: %v\n", err)
		return
	}
	fmt.Println(link)
}
