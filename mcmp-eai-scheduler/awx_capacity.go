package main

import (
	"errors"
	"fmt"

	awx "github.com/euerla/goawx/client"
)

// bulkLaunchCapacity calculates how many AWX jobs may be started with the given capacity
// values. It mirrors AWX' calculated_bulk_launch_capacity:
//
//	((capacity - consumedCapacity) * capacityGreedinessPct / 100) / syntheticPerJobCapacity
//
// capacityGreedinessPct is a percentage and is therefore divided by 100. The result is 0
// when no capacity is left or the configuration is not usable.
func bulkLaunchCapacity(capacity, consumedCapacity, capacityGreedinessPct, syntheticPerJobCapacity int) int {
	if capacityGreedinessPct <= 0 || syntheticPerJobCapacity <= 0 {
		return 0
	}

	available := capacity - consumedCapacity
	if available <= 0 {
		return 0
	}

	return available * capacityGreedinessPct / (100 * syntheticPerJobCapacity)
}

// readAwxCapacity returns the total and the already consumed capacity of the ready
// control nodes of the given AWX instance.
func readAwxCapacity(apiClient *awx.AWX) (int, int, error) {
	if apiClient == nil {
		return 0, 0, errors.New("AWX client must not be nil")
	}

	instances, err := apiClient.InstancesService.ListReadyControlInstances()
	if err != nil {
		return 0, 0, fmt.Errorf("failed to read the ready control instances: %w", err)
	}

	capacity, consumed := awx.TotalCapacity(instances)
	return capacity, consumed, nil
}
