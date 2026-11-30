package cmd

// syncTarget pushes a set of resolved key/value pairs into a CI variable
// store. Implementations must never print a value: reporting is limited to
// key names and statuses.
type syncTarget interface {
	// Sync uploads the given variables. The map is keyed by the variable
	// name to create on the target, which may differ from the source key
	// name (for example after a prefix is applied).
	Sync(vars map[string]string) error
}
