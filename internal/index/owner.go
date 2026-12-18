package index

// Owner finds the nearest item that a checkpoint delivers, starting with id itself.
// Keep all its checkpoints, even when two deliver the same item.
func Owner(id string, deliveries func(string) []string, parent func(string) string) (via string, checkpoints []string) {
	for seen := map[string]bool{}; id != "" && !seen[id]; id = parent(id) {
		seen[id] = true
		if cps := deliveries(id); len(cps) > 0 {
			return id, cps
		}
	}
	return "", nil
}
