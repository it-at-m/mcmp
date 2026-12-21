package processor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/it-at-m/mcmp/mcmp-eai-checkmk/pkg/client/checkmk"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
)

const (
	descriptionCPU    = "CPU utilization"
	descriptionMemory = "Memory"
)

var ErrNilClient = errors.New("CheckMK client must not be nil")

// performanceFetcher is the only capability the processor needs from the CheckMK
// client. It is deliberately declared in terms of the client's own types:
// *checkmk.Client already satisfies it, so there is neither an adapter nor a
// duplicated data type that would have to be kept in sync with checkmk.Extensions.
type performanceFetcher interface {
	FetchPerformanceData(ctx context.Context) ([]checkmk.PerformanceItem, error)
}

// Compile-time proof that the concrete client fits the interface. If the client
// signature ever drifts, the build fails here instead of in NewProcessor.
var _ performanceFetcher = (*checkmk.Client)(nil)

type Processor struct {
	checkMkClient performanceFetcher
	logger        logging.Logger
}

func NewProcessor(client *checkmk.Client, logger logging.Logger) (*Processor, error) {
	if client == nil {
		return nil, ErrNilClient
	}

	return newProcessor(client, logger), nil
}

// newProcessor is the injection point for tests: it accepts any
// performanceFetcher and never fails.
func newProcessor(fetcher performanceFetcher, logger logging.Logger) *Processor {
	if logger == nil {
		logger = logging.NewNoOpLogger()
	}

	return &Processor{
		checkMkClient: fetcher,
		logger:        logger,
	}
}

func (p *Processor) AggregateData(ctx context.Context) (*CheckmkAggregatedData, error) {
	performanceItems, err := p.checkMkClient.FetchPerformanceData(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to aggregate performance data: %w", err)
	}

	// Optimize memory allocation by estimating map capacity based on expected hosts
	// Assuming roughly half the items are unique hosts (CPU and Memory per host)
	estimatedHosts := len(performanceItems) / 2
	if estimatedHosts < 1 {
		estimatedHosts = 1 // Minimum capacity
	}
	aggregatedData := &CheckmkAggregatedData{
		Hosts: make(map[string]HostMetrics, estimatedHosts),
	}

	for _, item := range performanceItems {
		ext := item.Extensions

		hostName := ext.HostName
		if hostName == "" {
			p.logger.Warn("Encountered performance item with empty hostname, skipping")
			continue
		}

		hostMetrics := aggregatedData.Hosts[hostName]

		switch ext.Description {
		case descriptionCPU:
			if val, ok := ext.PerformanceData["util"]; ok && val >= 0 {
				hostMetrics.CPUUtil = val
			}
		case descriptionMemory:
			if val, ok := ext.PerformanceData["mem_used_percent"]; ok && val >= 0 {
				hostMetrics.MemUsedPercent = val
			}
		default:
			name, path, _ := strings.Cut(ext.Description, " ")
			if name != "Filesystem" {
				p.logger.Debug("Unexpected performance item, skipping",
					"description", ext.Description)
				continue
			}

			hostMetrics.FilesystemMetrics = append(hostMetrics.FilesystemMetrics, FilesystemMetrics{
				Path: path,
				Size: ext.PerformanceData["fs_size"],
				Free: ext.PerformanceData["fs_free"],
			})
		}

		aggregatedData.Hosts[hostName] = hostMetrics
	}

	// Deterministic order for the exported document: sort once, after all items
	// have been aggregated.
	sortAggregatedData(aggregatedData)

	return aggregatedData, nil
}

// sortAggregatedData brings the export document into a stable, deterministic order.
//
// The hosts map needs no extra work: encoding/json marshals map keys in sorted
// order, so the exported JSON always lists the hosts alphabetically by key.
// The filesystem metrics, however, are appended in the order the CheckMK API
// returns them, so they are sorted by path here. The sort is stable, so two
// entries with the same path keep the API order.
//
// Call this once after aggregation. Sorting inside the aggregation loop is both
// wasteful and error prone, because the result depends on the loop running to
// completion.
func sortAggregatedData(data *CheckmkAggregatedData) {
	if data == nil {
		return
	}

	for hostName, metrics := range data.Hosts {
		if len(metrics.FilesystemMetrics) < 2 {
			continue
		}

		// The slice header is copied together with the map value, but the
		// backing array is shared, so the slice stored in the map is sorted.
		slices.SortStableFunc(metrics.FilesystemMetrics, func(a, b FilesystemMetrics) int {
			return strings.Compare(a.Path, b.Path)
		})

		// Write the value back to keep the intent explicit and stay correct if
		// the struct is ever copied deeper.
		data.Hosts[hostName] = metrics
	}
}
