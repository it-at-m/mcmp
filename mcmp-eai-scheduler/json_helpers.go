package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// parseStringToIntSlice extracts integers from a string and returns them as a slice of ints or an error if parsing fails.
func parseStringToIntSlice(input string) ([]int, error) {
	// Regex pattern for numbers (including negative ones)
	re := regexp.MustCompile(`-?\d+`)

	// Find all numbers in string
	matches := re.FindAllString(input, -1)

	var integers []int
	for _, match := range matches {
		num, err := strconv.Atoi(match)
		if err != nil {
			return nil, fmt.Errorf("cannot convert '%s' to integer: %v", match, err)
		}
		integers = append(integers, num)
	}

	return integers, nil
}

// mergeExtraVars merges a JSON string of variables with an additional map, overwriting conflicting keys with new values.
func mergeExtraVars(existingVars string, additionalVars map[string]interface{}) (string, error) {
	// Base-Map for merging
	mergedVars := make(map[string]interface{})

	// Parse existing variables if present
	if existingVars != "" {
		if err := json.Unmarshal([]byte(existingVars), &mergedVars); err != nil {
			return "", fmt.Errorf("error parsing existing extra_vars: %v", err)
		}
	}

	// Add additional variables to the base map
	// Additional variables overwrite existing ones in case of conflicts
	for key, value := range additionalVars {
		mergedVars[key] = value
	}

	// Convert merged map back to JSON
	result, err := json.Marshal(mergedVars)
	if err != nil {
		return "", fmt.Errorf("error converting to JSON: %v", err)
	}

	return string(result), nil
}

// prepareAndSortMap resolves nested JSON in "extra_vars" and returns a sorted JSON string of the map.
func prepareAndSortMap(data map[string]interface{}) *string {
	// Resolve nested JSON for better readability if "extra_vars" is a string
	if extraVarsStr, ok := data["extra_vars"].(string); ok {
		var extraVarsObj interface{}
		if err := json.Unmarshal([]byte(extraVarsStr), &extraVarsObj); err == nil {
			data["extra_vars"] = extraVarsObj
		}
	}
	return sortExtraVarsFromMap(data)
}

// sortExtraVarsFromMap takes a map and returns a sorted, indented JSON string.
func sortExtraVarsFromMap(data map[string]interface{}) *string {
	sortedJSON, err := marshalSortedJSON(data)
	if err != nil {
		logger.DebugPrintf("failed to marshal sorted data: %v", err)
		return new(fmt.Sprintf("failed to marshal data to JSON: %v", err))
	}

	return new(string(sortedJSON))
}

// sortExtraVars takes a JSON string, unmarshals it, and returns a sorted, indented JSON string.
// If unmarshaling or marshaling fails, it returns a pointer to the original string.
func sortExtraVars(extraVars string) *string {
	if extraVars == "" {
		return &extraVars
	}

	var extraVarsMap map[string]interface{}
	if err := json.Unmarshal([]byte(extraVars), &extraVarsMap); err != nil {
		logger.DebugPrintf("failed to unmarshal extra_vars for sorting: %v", err)
		return &extraVars
	}

	return sortExtraVarsFromMap(extraVarsMap)
}

// marshalSortedJSON converts a map into sorted, formatted JSON
// The keys are sorted alphabetically for consistent output
func marshalSortedJSON(data map[string]interface{}) ([]byte, error) {
	buffer := &strings.Builder{}
	encoder := json.NewEncoder(buffer)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)

	// To sort keys, we must convert the map into a structure with sorted keys
	// Since json.Encoder does not sort map keys, we create the JSON manually
	return marshalSortedJSONRecursive(data, 0)
}

// marshalSortedJSONRecursive recursively creates sorted JSON with indentation
func marshalSortedJSONRecursive(v interface{}, indent int) ([]byte, error) {
	indentStr := strings.Repeat("  ", indent)
	nextIndentStr := strings.Repeat("  ", indent+1)

	switch val := v.(type) {
	case map[string]interface{}:
		if len(val) == 0 {
			return []byte("{}"), nil
		}

		// Sort keys
		keys := make([]string, 0, len(val))
		for k := range val {
			keys = append(keys, k)
		}
		// Alphabetical sort of keys
		for i := 0; i < len(keys); i++ {
			for j := i + 1; j < len(keys); j++ {
				if keys[i] > keys[j] {
					keys[i], keys[j] = keys[j], keys[i]
				}
			}
		}

		var builder strings.Builder
		builder.WriteString("{\n")
		for i, k := range keys {
			builder.WriteString(nextIndentStr)
			builder.WriteString(`"`)
			builder.WriteString(k)
			builder.WriteString(`": `)

			childJSON, err := marshalSortedJSONRecursive(val[k], indent+1)
			if err != nil {
				return nil, err
			}
			builder.Write(childJSON)

			if i < len(keys)-1 {
				builder.WriteString(",")
			}
			builder.WriteString("\n")
		}
		builder.WriteString(indentStr)
		builder.WriteString("}")
		return []byte(builder.String()), nil

	case []interface{}:
		if len(val) == 0 {
			return []byte("[]"), nil
		}

		var builder strings.Builder
		builder.WriteString("[\n")
		for i, item := range val {
			builder.WriteString(nextIndentStr)
			childJSON, err := marshalSortedJSONRecursive(item, indent+1)
			if err != nil {
				return nil, err
			}
			builder.Write(childJSON)

			if i < len(val)-1 {
				builder.WriteString(",")
			}
			builder.WriteString("\n")
		}
		builder.WriteString(indentStr)
		builder.WriteString("]")
		return []byte(builder.String()), nil

	default:
		// Use json.Marshal for primitive types
		return json.Marshal(val)
	}
}
