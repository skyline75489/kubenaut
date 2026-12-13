package brand

// Central application identity and naming.
// Update Name and Slug here to rename the application across the UI, window title,
// system tray, Kubernetes API fieldManager, preferences storage, and temp/config paths.
const (
	// Name is the user-visible application name.
	Name = "Kubenaut"

	// Slug is the lowercase ASCII identifier used for machine-facing paths and IDs.
	Slug = "kubenaut"

	// Derived identifiers.
	FieldManager   = Slug
	PrefStorageKey = Slug + ".preferences.v1"
	TrayID         = Slug + "-main-tray"
	TempFilePrefix = Slug + "-"
	KubeconfigDir  = Slug
)
