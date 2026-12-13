package helm

import "time"

type ReleaseItem struct {
	Name         string
	Namespace    string
	Revision     int
	Status       string
	Chart        string
	ChartName    string
	ChartVersion string
	AppVersion   string
	Description  string
	UpdatedAt    time.Time
	Updated      string
	Age          string
}

type RevisionItem struct {
	Revision       int
	Status         string
	Chart          string
	AppVersion     string
	Description    string
	UpdatedAt      time.Time
	Updated        string
	UserValuesYAML string
	ManifestYAML   string
}

type ReleaseDetail struct {
	Name               string
	Namespace          string
	Revision           int
	Status             string
	Description        string
	ChartName          string
	ChartVersion       string
	AppVersion         string
	Updated            string
	Notes              string
	UserValuesYAML     string
	ComputedValuesYAML string
	ManifestYAML       string
	HooksYAML          string
	History            []RevisionItem
}

type RepoItem struct {
	Name       string
	URL        string
	ChartCount int
}

type ChartItem struct {
	Repo        string
	Ref         string // repo/name
	Name        string
	Version     string
	AppVersion  string
	Description string
	Home        string
}

type InstallOptions struct {
	ReleaseName     string
	Namespace       string
	ChartRef        string
	RepoURL         string
	Version         string
	ValuesYAML      string
	CreateNamespace bool
	Wait            bool
	Timeout         time.Duration
}

type UpgradeOptions struct {
	ReleaseName string
	Namespace   string
	ChartRef    string // empty = reuse deployed release's chart
	RepoURL     string
	Version     string
	ValuesYAML  string
	ReuseValues bool
	ResetValues bool
	Wait        bool
	Timeout     time.Duration
}
