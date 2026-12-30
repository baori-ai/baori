package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"
)

// libraryFrom reads the path of the PKCS#11 library out of the settings file. The library runs inside this program and
// sees the PIN, so neither the file, the library nor a folder on the way to one may be changed by another user than
// the owner given, who is the administrator.
func libraryFrom(file string, owner uint32) (string, error) {
	if !onlyOwnerChanges(file, owner) {
		return "", deviceFailed("The file " + file + " is missing, or others than the administrator can change it. " +
			"Install the helper again.")
	}
	text, err := os.ReadFile(file) //nolint:gosec // The path is fixed, and only the administrator can change the file.
	if err != nil {
		return "", err
	}
	var settings struct {
		Library string `json:"library"`
	}
	reader := json.NewDecoder(bytes.NewReader(text))
	reader.DisallowUnknownFields()
	if reader.Decode(&settings) != nil || !filepath.IsAbs(settings.Library) {
		return "", deviceFailed("The file " + file + " must name the PKCS#11 library of your hardware key, " +
			"with its full path.")
	}
	if !onlyOwnerChanges(settings.Library, owner) {
		return "", deviceFailed("The PKCS#11 library that " + file + " names is missing, or others than the " +
			"administrator can change it.")
	}
	return settings.Library, nil
}

// onlyOwnerChanges reports whether the real file and every folder above it belong to root or the owner, and no other
// user can write to them. A sticky folder, in which nobody replaces the files of others, is safe above the first.
func onlyOwnerChanges(path string, owner uint32) bool {
	at, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	for depth := 0; ; depth++ {
		found, err := os.Stat(at)
		if err != nil || !kept(found, owner, depth > 1) {
			return false
		}
		above := filepath.Dir(at)
		if above == at {
			return true
		}
		at = above
	}
}

func kept(found os.FileInfo, owner uint32, sticky bool) bool {
	system, ok := found.Sys().(*syscall.Stat_t)
	if !ok || (system.Uid != 0 && system.Uid != owner) {
		return false
	}
	return found.Mode().Perm()&0o022 == 0 || (sticky && found.Mode()&os.ModeSticky != 0)
}
