package logging

// Canonical attribute keys. Using constants instead of string literals keeps
// the field names stable across all EAIs: a typo would otherwise silently
// create a new field in the log backend or dashboard.
const (
	// KeySource identifies the processed data source.
	KeySource = "source"
	// KeyEndpoint identifies the MCMP backend an export was delivered to.
	KeyEndpoint = "endpoint"
	// KeyHostname identifies the host a data source belongs to.
	KeyHostname = "hostname"
	// KeyError carries an error value.
	KeyError = "error"
	// KeyDuration carries a duration or its string representation.
	KeyDuration = "duration"
	// KeyFilename names the export file that was written.
	KeyFilename = "filename"
	// KeyIndex is the position of an entry in a configuration list.
	KeyIndex = "index"
	// KeyStartedAt is the start timestamp of a run.
	KeyStartedAt = "started_at"
	// KeyFailedEndpoints lists the MCMP endpoints a delivery failed for.
	KeyFailedEndpoints = "failed_endpoints"
	// KeyPID identifies the process that wrote a log record. A second instance of
	// an EAI shares the same log file with the running one, so without it
	// interleaved lines cannot be attributed to the run that produced them.
	KeyPID = "pid"
)
