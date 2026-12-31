package main

// quickDiscoveryIncidentThreshold is the number of failed quick discovery
// attempts at which an incident is created instead of starting a new quick
// discovery.
const quickDiscoveryIncidentThreshold = 10

// quickDiscoveryNeedsIncident reports whether an incident has to be created for
// the given number of failed quick discovery attempts. Below the threshold a
// new quick discovery is started.
func quickDiscoveryNeedsIncident(attempts int) bool {
	return attempts >= quickDiscoveryIncidentThreshold
}
