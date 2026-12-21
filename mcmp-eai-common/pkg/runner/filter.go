package runner

// Active filters a slice to only the entries where IsEnabled returns true.
// Both source configs and MCMP backends use the same mechanism, so a disabled
// block is ignored consistently everywhere.
func Active[T interface{ IsEnabled() bool }](items []T) []T {
	out := make([]T, 0, len(items))
	for _, it := range items {
		if it.IsEnabled() {
			out = append(out, it)
		}
	}
	return out
}
