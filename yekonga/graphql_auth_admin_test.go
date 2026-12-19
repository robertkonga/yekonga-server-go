package yekonga

import (
	"testing"

	"github.com/robertkonga/yekonga-server-go/v3/datatype"
)

// A sign-in's refresh token keeps the administrator's adminId.
func TestLoginAdminId(t *testing.T) {
	cases := []struct {
		user datatype.DataMap
		want string
	}{
		{datatype.DataMap{"isAdmin": true, "role": "admin"}, "u1"},
		{datatype.DataMap{"role": "admin"}, "u1"},
		{datatype.DataMap{"isAdmin": false, "role": "user"}, ""},
		{datatype.DataMap{"adminId": "a9", "isAdmin": false}, "a9"},
	}
	for _, c := range cases {
		if got := loginAdminId(c.user, "u1"); got != c.want {
			t.Fatalf("%v: got %q want %q", c.user, got, c.want)
		}
	}
}
