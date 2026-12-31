package main

import (
	"strings"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/utils"
	"github.com/it-at-m/mcmp/mcmp-eai-scheduler/pkg/clients/mail"
)

// splitAndTrim splits s at sep, trims every part and drops empty values. A value
// which occurs several times is only kept once, so e.g. an email address which is
// configured in the To and the CC list does not receive the mail twice.
func splitAndTrim(s string, sep string) []string {
	collector := utils.NewStringCollector()
	// An empty input yields a single empty part, which the collector ignores, so no
	// special case for empty strings is needed here.
	for _, part := range strings.Split(s, sep) {
		collector.Add(part)
	}
	return collector.Values()
}

func sendNonPostgresEmail(cfg *Config, mcmpClient *db.Client, job *db.Job) {
	if job.HasTaggingActionOfType(db.TaggingActionServer) && job.NonPostgres && job.NonPostgresEmailStatus == db.EmailStatusNew {
		logger.Info("  -> Initiating Non-Postgres Email notification for Job", "id", job.ID)

		to := splitAndTrim(cfg.SMTP.ToNonPostgres, ",")

		if job.NonOSS {
			toNonOss := splitAndTrim(cfg.SMTP.ToNonOSS, ",")
			to = append(to, toNonOss...)
		}
		cc := splitAndTrim(cfg.SMTP.CC, ",")

		justification := ""
		if job.NonPostgresJustification != nil {
			justification = *job.NonPostgresJustification
		}

		err := mail.SendEmail(cfg.SMTP.Server, cfg.SMTP.Port, cfg.SMTP.Username, cfg.SMTP.Password, to, cc, cfg.SMTP.Subject, justification, true)

		if err != nil {
			logger.Warn("Error sending email", "jobId", job.ID, "error", err)
			job.NonPostgresEmailStatus = db.EmailStatusFailed
		} else {
			logger.Info("  -> Non-Postgres Email sent successfully for Job", "id", job.ID)
			job.NonPostgresEmailStatus = db.EmailStatusSent
		}

		if err := mcmpClient.UpdateJob(job); err != nil {
			logger.Error("Failed to update job after email attempt", "id", job.ID, "error", err)
		}
	} else if job.NonPostgresEmailStatus == db.EmailStatusNew {
		logger.Info("  -> Non-Postgres Email not required for Job. Skipping.", "id", job.ID)
		job.NonPostgresEmailStatus = db.EmailStatusSkipped
		if err := mcmpClient.UpdateJob(job); err != nil {
			logger.Error("Failed to update job to skipped email status", "id", job.ID, "error", err)
		}
	}
}
