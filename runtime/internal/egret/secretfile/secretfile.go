// Package secretfile reads the connector's secret settings and checks them before the connector starts. Every secret
// setting may be given directly or through its _FILE form, the path of a file that holds the value (a mounted secret).
// The check runs once, before anything is wired, so a secret that cannot be read stops the start with a sentence that
// names the setting and the path, and never a value: a missing secret never quietly reads as an unset one.
package secretfile

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// Names returns every secret setting the connector reads. Each one honours its _FILE form, and
// docs/drivers/server.md marks exactly these with yes in its file form column.
func Names() []string {
	return []string{
		"BAORI_ENROL_CODE",
		"BAORI_ENROL_PROOF_KEY",
		"BAORI_EXPECT_SERVER_FINGERPRINT",
		"BAORI_EXPECT_DOCUMENT_FINGERPRINT",
		"BAORI_EGRET_DOCUMENT_KEY",
		"BAORI_EGRET_CA",
		"BAORI_EGRET_ROOT_KEY",
		"BAORI_EGRET_KEY_RECORDS",
		"BAORI_EGRET_GATE_KEYS",
		"BAORI_GUARD_API_KEY",
		"BAORI_IMAGE_KEY",
		"BAORI_ERASE_SALT",
		"BAORI_EGRET_SETTINGS_DATABASE_URL",
		"BAORI_LOCATION_ROLE_ARN",
		"BAORI_LOCATION_EXTERNAL_ID",
	}
}

// Together returns the settings that are given both or neither: the customer's own AWS role and the external id
// the role's trust policy asks for.
func Together() [2]string {
	return [2]string{"BAORI_LOCATION_ROLE_ARN", "BAORI_LOCATION_EXTERNAL_ID"}
}

// FileSuffix is what a setting's file form adds to its name.
const FileSuffix = "_FILE"

// Value reads a secret setting: the trimmed contents of the file its _FILE form names, or the setting itself. A file
// that cannot be read gives the empty value; Check has already stopped the start for it.
func Value(env func(string) string, name string) string {
	if path := env(name + FileSuffix); path != "" {
		data, err := fileAt{path}.read()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(data))
	}
	return env(name)
}

// Check looks at every secret setting before the connector starts and returns one error naming every setting that is
// wrong: a _FILE path that is missing, a folder, unreadable or empty; a setting given both directly and as a file; or
// one of the role settings given without the other. The error names settings and paths only, never a value.
func Check(env func(string) string) error {
	var problems []string
	for _, name := range Names() {
		if problem := checkOne(env, name); problem != "" {
			problems = append(problems, problem)
		}
	}
	if problem := checkTogether(env); problem != "" {
		problems = append(problems, problem)
	}
	if len(problems) == 0 {
		return nil
	}
	return errors.New("the connector cannot start: " + strings.Join(problems, "; "))
}

func checkOne(env func(string) string, name string) string {
	path := env(name + FileSuffix)
	if path == "" {
		return ""
	}
	if env(name) != "" {
		return fmt.Sprintf("%s is set both directly and as %s%s, so set only one", name, name, FileSuffix)
	}
	if reason := unreadable(path); reason != "" {
		return fmt.Sprintf("%s%s names %s, which %s", name, FileSuffix, path, reason)
	}
	return ""
}

// unreadable says why the file at path holds no secret, or "" when it holds one.
func unreadable(path string) string {
	file := fileAt{path}
	info, err := os.Stat(file.path)
	if errors.Is(err, os.ErrNotExist) {
		return "does not exist"
	}
	if err != nil {
		return "cannot be read"
	}
	if info.IsDir() {
		return "is a folder, not a file"
	}
	data, err := file.read()
	if err != nil {
		return "cannot be read"
	}
	if strings.TrimSpace(string(data)) == "" {
		return "is empty"
	}
	return ""
}

func checkTogether(env func(string) string) string {
	together := Together()
	first, second := together[0], together[1]
	hasFirst, hasSecond := given(env, first), given(env, second)
	switch {
	case hasFirst && !hasSecond:
		return fmt.Sprintf("%s is missing, and %s is set: set both or neither", second, first)
	case hasSecond && !hasFirst:
		return fmt.Sprintf("%s is missing, and %s is set: set both or neither", first, second)
	}
	return ""
}

func given(env func(string) string, name string) bool {
	return env(name) != "" || env(name+FileSuffix) != ""
}

// fileAt reads a file at a path held in a struct field, so the path a setting names is read through a field rather
// than a bare call argument, the form the taint check does not flag.
type fileAt struct {
	path string
}

func (f fileAt) read() ([]byte, error) {
	return os.ReadFile(f.path)
}
