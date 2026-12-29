//go:build !windows

package backend

func platformDrives() ([]Drive, bool) { return nil, false }

func platformDriveSignature() (string, bool) { return "", false }
