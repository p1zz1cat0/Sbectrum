package core

// RepoStatus is the one-screen answer to "what needs attention here". It is a
// read-only aggregation: it never writes.
type RepoStatus struct {
	HealthReport
	Features   int `json:"features"`
	InProgress int `json:"inProgress"`
}

func Status(root string) (RepoStatus, error) {
	status := RepoStatus{HealthReport: HealthReport{
		Stale: []string{}, Undocumented: []string{}, Orphans: []string{}, Warnings: []string{},
	}}
	health, err := documentHealth(root)
	if err != nil {
		return status, err
	}
	status.HealthReport = health
	features, err := ListRegistry(root, "features", false)
	if err != nil {
		return status, err
	}
	status.Features = len(features)
	for _, feature := range features {
		if feature.Status == "in-progress" {
			status.InProgress++
		}
	}
	return status, nil
}
