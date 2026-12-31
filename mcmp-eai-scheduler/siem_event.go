package main

import (
	"strconv"

	"github.com/it-at-m/mcmp/mcmp-eai-common/pkg/db"
	"github.com/it-at-m/mcmp/mcmp-eai-scheduler/pkg/clients/siem"
)

// logVmStatusChange logs a virtual machine status change event using siemLogger and job details.
func logVMStatusChange(siemLogger *siem.SiemLogger, job *db.Job, defaultServiceNowUserSysID string) {
	actionIdentifier := job.ActionIdentifier
	username := "MCMP_default_user_" + defaultServiceNowUserSysID

	if job.User != nil {
		username = job.User.Username
	}

	hostname := ""
	if job.Server != nil {
		if job.Server.FQDN != nil {
			hostname = *job.Server.FQDN
		} else {
			hostname = job.Server.Name
		}
	}
	if job.Hostname != nil {
		hostname = *job.Hostname
	}

	appService := ""
	appServiceNumber := ""
	if job.Appservice != nil {
		if job.Appservice.Name != nil {
			appService = *job.Appservice.Name
		}
		appServiceNumber = job.Appservice.Number
	}

	changeNumber := ""
	if job.ChangeNumber != nil {
		changeNumber = *job.ChangeNumber
	}

	jobNumber := strconv.FormatInt(job.ID, 10)

	msg := ""
	if job.Description != nil {
		msg = *job.Description
	}

	siemLogger.LogVMStatusChange(actionIdentifier, username, hostname, appService, appServiceNumber, changeNumber, jobNumber, msg)
}
