//go:build !windows

package credstore

func list(string) ([]Entry, error) { return nil, ErrUnsupported }

func remove(string) error { return ErrUnsupported }
