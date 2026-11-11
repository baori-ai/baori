package connections

import (
	"errors"
	"testing"
)

func TestASchemaThatDoesNotCompileReadsNothing(t *testing.T) {
	saved := contractSchema
	t.Cleanup(func() { contractSchema = saved })
	contractSchema = []byte(`{"type":7}`)
	if _, err := Parse([]byte(`{"format":1,"connections":{}}`)); !errors.Is(err, ErrInvalid) {
		t.Errorf("a schema that does not compile must read nothing, got %v", err)
	}
}

func TestAConnectionThatDoesNotDecodeIsRefused(t *testing.T) {
	saved := contractSchema
	t.Cleanup(func() { contractSchema = saved })
	contractSchema = []byte(`{}`)
	if _, err := Parse([]byte(`{"format":1,"connections":[]}`)); !errors.Is(err, ErrInvalid) {
		t.Errorf("a file that does not decode must be refused, got %v", err)
	}
}

func TestAToolsSchemaThatDoesNotCompileReadsNothing(t *testing.T) {
	saved := toolsSchema
	t.Cleanup(func() { toolsSchema = saved })
	toolsSchema = []byte(`{"type":7}`)
	if _, err := ParseTools([]byte(`{"format":1,"tools":{}}`)); !errors.Is(err, ErrToolsInvalid) {
		t.Errorf("a schema that does not compile must read nothing, got %v", err)
	}
}

func TestAToolsFileThatDoesNotDecodeIsRefused(t *testing.T) {
	saved := toolsSchema
	t.Cleanup(func() { toolsSchema = saved })
	toolsSchema = []byte(`{}`)
	if _, err := ParseTools([]byte(`{"format":1,"tools":[]}`)); !errors.Is(err, ErrToolsInvalid) {
		t.Errorf("a file that does not decode must be refused, got %v", err)
	}
}
