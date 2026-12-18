//go:build !windows && !darwin

package autoruns

// getAutoruns returns no records: autoruns are not collected on this platform
// yet.
func getAutoruns() (records []*Autorun) {
	return
}
