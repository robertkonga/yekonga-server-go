package yekonga

import (
	"reflect"
	"testing"
)

func TestTokenPermissions(t *testing.T) {
	all := []string{"access:events", "events:event:view", "access:all", "events:event:update"}
	if got := tokenPermissions(all); !reflect.DeepEqual(got, []string{"access:all"}) {
		t.Fatalf("with access:all: got %v", got)
	}

	some := []string{"access:events", "events:event:view"}
	if got := tokenPermissions(some); !reflect.DeepEqual(got, some) {
		t.Fatalf("without access:all: got %v", got)
	}

	if got := tokenPermissions(nil); len(got) != 0 {
		t.Fatalf("none: got %v", got)
	}
}
