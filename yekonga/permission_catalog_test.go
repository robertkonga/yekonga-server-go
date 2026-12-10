package yekonga

import (
	"testing"
)

func TestPermissionCatalog(t *testing.T) {
	y := &YekongaData{
		models: map[string]*DataModel{
			"EventGalleryPhoto": {Name: "EventGalleryPhoto", Collection: "eventGalleryPhotos", VariableSingle: "eventGalleryPhoto"},
			"Event":             {Name: "Event", Collection: "events", VariableSingle: "event"},
			// The framework's own models are never checked: not listed.
			"User": {Name: "User", Collection: "users", VariableSingle: "user"},
		},
		graphqlActionFunctions: map[string]map[string]map[string]ActionCloudFunction{
			"Event":  {"reviewApplication": nil, "publicApply": nil},
			"Orders": {"manualOrder": nil},
		},
	}

	list := y.PermissionCatalog("events")

	byCode := map[string]PermissionEntry{}
	for _, entry := range list {
		if _, dup := byCode[entry.Code]; dup {
			t.Errorf("code %q listed twice", entry.Code)
		}
		byCode[entry.Code] = entry
	}

	if got, want := len(list), 1+2*4+3; got != want {
		t.Fatalf("len = %d, want %d: %+v", got, want, list)
	}

	if list[0].Code != "access:events" || list[0].Group != "access" || list[0].ModuleName != "events" {
		t.Errorf("first entry = %+v, want access:events", list[0])
	}

	want := map[string]PermissionEntry{
		"events:event:view":               {Group: "event", Name: "View Event", IsVisible: true},
		"events:eventGalleryPhoto:delete": {Group: "eventGalleryPhoto", Name: "Delete Event Gallery Photo", IsVisible: true},
		"events:event:reviewApplication":  {Group: "event", Name: "Review Application (Event)", IsVisible: true},
		"events:event:publicApply":        {Group: "event", IsVisible: false},
		"events:order:manualOrder":        {Group: "order", IsVisible: true},
	}

	for code, w := range want {
		got, ok := byCode[code]
		if !ok {
			t.Errorf("missing %q", code)
			continue
		}

		if got.Group != w.Group || got.IsVisible != w.IsVisible || (w.Name != "" && got.Name != w.Name) || got.ModuleName != "events" {
			t.Errorf("%q = %+v, want %+v", code, got, w)
		}
	}

	if _, ok := byCode["events:user:view"]; ok {
		t.Errorf("built-in model User listed")
	}

	if y.PermissionCatalog("  ") != nil {
		t.Errorf("no module should give no permissions")
	}
}
