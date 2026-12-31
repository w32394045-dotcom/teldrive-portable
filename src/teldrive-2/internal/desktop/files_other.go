//go:build !windows

package desktop

// ChooseFiles reports that this platform has no native file picker wired up.
func ChooseFiles(string, string) ([]string, error) { return nil, ErrPickerUnavailable }
