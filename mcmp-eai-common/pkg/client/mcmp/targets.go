package mcmp

import (
	"context"
	"errors"
	"fmt"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/datasource"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/logging"
)

// NewSendTargets creates one OAuth2-backed client per configured MCMP backend
// and pairs it with the backend's API endpoint.
//
// Token acquisition is lazy, so no network traffic happens here. The only way
// client construction can fail is an invalid configuration - and that must be
// reported instead of skipped: a typo in a single endpoint would otherwise mean
// that all exports for that backend are lost while the run still reports
// success. Disabled backends are still skipped silently (debug level), because
// that is an intentional configuration choice.
func NewSendTargets(
	ctx context.Context, configs []Config, logger logging.Logger,
) ([]datasource.SendTarget, error) {
	if logger == nil {
		logger = logging.NewNoOpLogger()
	}

	targets := make([]datasource.SendTarget, 0, len(configs))
	var errs error
	for i, cfg := range configs {
		if !cfg.IsEnabled() {
			logger.Debug("Skipping disabled MCMP backend",
				logging.KeyIndex, i, logging.KeyEndpoint, cfg.ApiEndpoint)
			continue
		}
		client, err := NewClient(ctx, cfg.ToClientConfig(), logger)
		if err != nil {
			errs = errors.Join(errs, fmt.Errorf("MCMP backend #%d (%s): %w", i, cfg.ApiEndpoint, err))
			continue
		}
		targets = append(targets, datasource.SendTarget{Sender: client, Endpoint: cfg.ApiEndpoint})
	}
	if errs != nil {
		return nil, errs
	}
	return targets, nil
}
