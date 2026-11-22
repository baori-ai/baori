package home

// Entry is one document a list tool named: its name in the set, its address in the connector and its precondition
// value.
type Entry struct {
	Name, Address, ETag string
}

// Shape is how one connector package's tools take and answer a home's calls. The home knows no field name; the shape
// of the package does.
type Shape interface {
	StoreInput(folder, name, text string) map[string]any
	ListInput(folder, cursor string) map[string]any
	Entries(answer any, folder string) ([]Entry, string, error)
	UpdateInput(entry Entry, text string) map[string]any
	ReadInput(entry Entry) map[string]any
	Stored(answer any) string
	Body(answer any) string
}

// ShapeFor gives the shape of a connector driver's tools, or false for a driver that has none.
func ShapeFor(driver string) (Shape, bool) {
	switch driver {
	case "s3":
		return S3{}, true
	case "google-drive":
		return Drive{}, true
	default:
		return nil, false
	}
}

func text(value any) string {
	got, _ := value.(string)
	return got
}

func fields(answer any) map[string]any {
	got, _ := answer.(map[string]any)
	return got
}
