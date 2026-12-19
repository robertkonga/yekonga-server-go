package yekonga

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	mainConfig "github.com/robertkonga/yekonga-server-go/v3/config"
	"github.com/robertkonga/yekonga-server-go/v3/datatype"
	"github.com/robertkonga/yekonga-server-go/v3/helper"
	"github.com/robertkonga/yekonga-server-go/v3/helper/jwt"
)

func TestEmptyId(t *testing.T) {
	for id, want := range map[string]bool{
		"":                         true,
		"000000000000000000000000": true,
		"6a3cb3193997fcd4fbe0553d": false,
	} {
		if got := emptyId(id); got != want {
			t.Errorf("emptyId(%q) = %v, want %v", id, got, want)
		}
	}
}

// A user's session moving between their profiles of one tenant, on MongoDB.
// Point it at a throwaway server; it drops its database:
//
//	YEKONGA_TEST_MONGO_PORT=27999 go test -run TestSwitchProfile ./yekonga/
func TestSwitchProfile(t *testing.T) {
	port := os.Getenv("YEKONGA_TEST_MONGO_PORT")
	if port == "" {
		t.Skip("set YEKONGA_TEST_MONGO_PORT to run against a throwaway MongoDB server")
	}

	t.Setenv("HOME", t.TempDir())

	const dbName = "yekonga_switch_profile_test"
	const secret = "cc927c050982A67Cec9Eb9fbbDA8aAfF"
	const authRoute = "/graphql/auth"

	var cfg mainConfig.YekongaConfig
	cfg.AppName = dbName
	cfg.Domain = "platform.example.com"
	cfg.HasTenant = true
	cfg.HasTenantProfile = true
	cfg.IsAuthorizationServer = true
	cfg.Authentication.SecretToken = secret
	cfg.Graphql.ApiRoute = "/graphql"
	cfg.Graphql.ApiAuthRoute = authRoute
	cfg.Database.Kind = mainConfig.DBTypeMongodb
	cfg.Database.Host = "127.0.0.1"
	cfg.Database.Port = port
	cfg.Database.DatabaseName = dbName

	y := ServerConfig(cfg, DatabaseStructure{})
	y.graphqlBuild.initialize() // Start does this

	db := y.dbConnect.mongodbClient.Database(dbName)
	db.Drop(context.Background())
	t.Cleanup(func() { db.Drop(context.Background()) })

	user := func(name string) string {
		return mustCreate(t, y, "User", datatype.DataMap{"username": name + "@example.com", "usernameType": "email", "firstName": name, "status": "active"})
	}

	alice, boss, staff := user("alice"), user("boss"), user("staff")

	agency := mustCreate(t, y, "Tenant", datatype.DataMap{"name": "Agency", "domain": "agency.example.com", "userId": boss})
	other := mustCreate(t, y, "Tenant", datatype.DataMap{"name": "Other agency", "domain": "other.example.com"})
	mustCreate(t, y, "TenantUser", datatype.DataMap{"tenantId": agency, "userId": staff, "role": "admin", "status": "active"})

	personal := mustCreate(t, y, "Profile", datatype.DataMap{"userId": alice, "name": "Private Profile"})
	brandA := mustCreate(t, y, "Profile", datatype.DataMap{"tenantId": agency, "name": "Brand A"})
	brandB := mustCreate(t, y, "Profile", datatype.DataMap{"tenantId": agency, "name": "Brand B", "domain": "brand-b.com"})
	brandC := mustCreate(t, y, "Profile", datatype.DataMap{"tenantId": agency, "name": "Brand C"})
	closed := mustCreate(t, y, "Profile", datatype.DataMap{"tenantId": agency, "name": "Closed brand", "status": "inactive"})
	elsewhere := mustCreate(t, y, "Profile", datatype.DataMap{"tenantId": other, "userId": alice, "name": "Alice elsewhere"})

	membership := mustCreate(t, y, "ProfileUser", datatype.DataMap{"tenantId": agency, "profileId": brandA, "userId": alice, "role": "manager", "status": "active"})
	mustCreate(t, y, "ProfileUser", datatype.DataMap{"tenantId": agency, "profileId": brandC, "userId": alice, "role": "user", "status": "inactive"})
	mustCreate(t, y, "ProfileUser", datatype.DataMap{"tenantId": agency, "profileId": closed, "userId": alice, "role": "user", "status": "active"})

	listed := func(profiles []accountProfile) []string {
		list := []string{}
		for _, profile := range profiles {
			list = append(list, helper.GetValueOfString(profile.record, "name")+":"+profile.role)
		}
		return list
	}
	same := func(got []string, want ...string) bool {
		return reflect.DeepEqual(got, append([]string{}, want...))
	}

	t.Run("the profiles a user can be on", func(t *testing.T) {
		// Her own outside any tenant and the one she's an active member of:
		// not Brand B (no membership), Brand C (membership inactive), the
		// closed one, or her profile in another tenant.
		if got := listed(y.accountProfiles(alice, agency)); !same(got, "Private Profile:owner", "Brand A:manager") {
			t.Errorf("alice in the agency: %v", got)
		}

		if got := listed(y.accountProfiles(alice, other)); !same(got, "Private Profile:owner", "Alice elsewhere:owner") {
			t.Errorf("alice in the other tenant: %v", got)
		}

		// Without a tenant, all of hers.
		if got := listed(y.accountProfiles(alice, "")); !same(got, "Private Profile:owner", "Alice elsewhere:owner", "Brand A:manager") {
			t.Errorf("alice without a tenant: %v", got)
		}

		// The tenant's owner and its administrators get every active profile
		// of the tenant.
		for name, admin := range map[string]string{"owner": boss, "administrator": staff} {
			if got := listed(y.accountProfiles(admin, agency)); !same(got, "Brand A:admin", "Brand B:admin", "Brand C:admin") {
				t.Errorf("the tenant's %s: %v", name, got)
			}
		}

		if got := listed(y.accountProfiles(staff, other)); len(got) != 0 {
			t.Errorf("an administrator of one tenant got profiles of another: %v", got)
		}
	})

	// token is an access token for userId on host, on profileId.
	token := func(host string, tenantId string, userId string, profileId string) string {
		payload := TokenPayload{Domain: host, TenantId: tenantId, UserId: userId, ProfileId: profileId, ExpiresAt: time.Now().Add(time.Hour)}
		value, err := jwt.EncodeJWT(payload.ToMap(), secret)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}

	type session struct {
		host    string
		access  string
		refresh string
	}

	signIn := func(host string, tenantId string, userId string, profileId string) *session {
		s := &session{host: host, access: token(host, tenantId, userId, profileId)}
		s.refresh = y.getRefreshToken(ClientPayload{Host: host}, TokenPayload{Domain: host, TenantId: tenantId, UserId: userId, ProfileId: profileId}, false)

		return s
	}

	do := func(s *session, method string, path string, body interface{}) *httptest.ResponseRecorder {
		var reader *bytes.Reader
		if body != nil {
			encoded, _ := json.Marshal(body)
			reader = bytes.NewReader(encoded)
		} else {
			reader = bytes.NewReader(nil)
		}

		r := httptest.NewRequest(method, "http://"+s.host+path, reader)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json")
		r.Header.Set("Authorization", "Bearer "+s.access)
		if s.refresh != "" {
			r.AddCookie(&http.Cookie{Name: string(RefreshTokenKey), Value: s.refresh})
		}

		return serve(y, r)
	}

	type me struct {
		ID          string `json:"id"`
		ProfileId   string `json:"profileId"`
		ProfileName string `json:"profileName"`
		Token       string `json:"token"`
		Profiles    []struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			Role      string `json:"role"`
			IsCurrent bool   `json:"isCurrent"`
		} `json:"profiles"`
	}

	whoAmI := func(s *session) me {
		t.Helper()

		var body me
		recorder := do(s, http.MethodGet, "/me", nil)
		if recorder.Code != http.StatusOK {
			t.Fatalf("/me: %d %s", recorder.Code, recorder.Body.String())
		}
		json.Unmarshal(recorder.Body.Bytes(), &body)

		return body
	}

	// switchTo runs the mutation and returns its result, its error and the
	// cookies it set.
	switchTo := func(s *session, args string) (me, string, map[string]string) {
		t.Helper()

		recorder := do(s, http.MethodPost, authRoute, map[string]interface{}{
			"query": `mutation { switchAccount(` + args + `) { id profileId profileName token profiles { id name role isCurrent } } }`,
		})

		var body struct {
			Data struct {
				SwitchAccount *me `json:"switchAccount"`
			} `json:"data"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("switchAccount: %v in %s", err, recorder.Body.String())
		}

		cookies := map[string]string{}
		for _, cookie := range recorder.Result().Cookies() {
			cookies[cookie.Name] = cookie.Value
		}

		message := ""
		if len(body.Errors) > 0 {
			message = body.Errors[0].Message
		}

		if body.Data.SwitchAccount == nil {
			return me{}, message, cookies
		}

		return *body.Data.SwitchAccount, message, cookies
	}

	tokenProfile := func(access string) string {
		var payload TokenPayload
		if ok, _ := jwt.DecodeJWTInto(access, secret, &payload); !ok {
			t.Fatalf("not a valid access token: %q", access)
		}
		return payload.ProfileId
	}

	refreshRow := func(refresh string) datatype.DataMap {
		row := y.ModelQuery("RefreshToken").SkipBeforeCommit().Where("tokenHash", helper.HashRefreshToken(refresh)).FindOne(nil)
		if helper.IsEmpty(row) {
			t.Fatalf("no refresh token row")
		}
		return *row
	}

	t.Run("me reports the token's profile and the ones to switch to", func(t *testing.T) {
		got := whoAmI(signIn("agency.example.com", agency, alice, personal))

		if got.ID != alice || got.ProfileId != personal || got.ProfileName != "Private Profile" {
			t.Errorf("on her personal profile: %+v", got)
		}
		if len(got.Profiles) != 2 || !got.Profiles[0].IsCurrent || got.Profiles[1].IsCurrent || got.Profiles[1].ID != brandA || got.Profiles[1].Role != "manager" {
			t.Errorf("profiles: %+v", got.Profiles)
		}

		// The authorization server used to ignore the token's profile.
		if got := whoAmI(signIn("agency.example.com", agency, alice, brandA)); got.ProfileId != brandA || got.ProfileName != "Brand A" {
			t.Errorf("with a token on Brand A: %+v", got)
		}

		// A token can't put the user on a profile that isn't theirs.
		if got := whoAmI(signIn("agency.example.com", agency, alice, brandB)); got.ProfileId != personal {
			t.Errorf("with a token on Brand B, not hers: on %s (%s)", got.ProfileName, got.ProfileId)
		}
	})

	t.Run("switching issues tokens for the profile", func(t *testing.T) {
		s := signIn("agency.example.com", agency, alice, personal)

		got, message, cookies := switchTo(s, `profileId: "`+brandA+`"`)
		if message != "" {
			t.Fatalf("refused: %s", message)
		}

		if got.ProfileId != brandA || got.ProfileName != "Brand A" {
			t.Errorf("result: %+v", got)
		}
		if len(got.Profiles) != 2 || got.Profiles[0].IsCurrent || !got.Profiles[1].IsCurrent {
			t.Errorf("profiles after the switch: %+v", got.Profiles)
		}

		access, refresh := cookies[string(AccessTokenKey)], cookies[string(RefreshTokenKey)]
		if access == "" || refresh == "" {
			t.Fatalf("cookies not set: %v", cookies)
		}
		if got := tokenProfile(access); got != brandA {
			t.Errorf("the access token is on %s, want Brand A", got)
		}
		if row := refreshRow(refresh); idString(row[ProfileIDKey]) != brandA || idString(row["userId"]) != alice || helper.GetValueOfBoolean(row, "revoked") {
			t.Errorf("the new refresh token: %v", row)
		}
		if row := refreshRow(s.refresh); !helper.GetValueOfBoolean(row, "revoked") {
			t.Error("the refresh token of the old profile still works")
		}

		// The new tokens are the session from here on.
		next := &session{host: s.host, access: access, refresh: refresh}
		if got := whoAmI(next); got.ProfileId != brandA {
			t.Errorf("me after the switch: on %s", got.ProfileName)
		}

		// And back.
		if got, message, _ := switchTo(next, `profileId: "`+personal+`"`); message != "" || got.ProfileId != personal {
			t.Errorf("back to the personal profile: %+v %s", got, message)
		}
	})

	t.Run("an administrator of the tenant can be on any of its profiles", func(t *testing.T) {
		s := signIn("agency.example.com", agency, staff, "")

		got, message, cookies := switchTo(s, `profileId: "`+brandB+`"`)
		if message != "" || got.ProfileId != brandB || tokenProfile(cookies[string(AccessTokenKey)]) != brandB {
			t.Errorf("to Brand B: %+v %s", got, message)
		}
	})

	t.Run("refused", func(t *testing.T) {
		refusals := map[string]struct {
			s    *session
			args string
		}{
			"a profile she has no part in":       {signIn("agency.example.com", agency, alice, personal), `profileId: "` + brandB + `"`},
			"a profile her membership ended in":  {signIn("agency.example.com", agency, alice, personal), `profileId: "` + brandC + `"`},
			"an inactive profile":                {signIn("agency.example.com", agency, alice, personal), `profileId: "` + closed + `"`},
			"her profile in another tenant":      {signIn("agency.example.com", agency, alice, personal), `profileId: "` + elsewhere + `"`},
			"something that isn't a profile":     {signIn("agency.example.com", agency, alice, personal), `profileId: "nonsense"`},
			"no profile":                         {signIn("agency.example.com", agency, alice, personal), `profileId: ""`},
			"as another user":                    {signIn("agency.example.com", agency, alice, personal), `profileId: "` + brandA + `", userId: "` + boss + `"`},
			"on a profile's own domain":          {signIn("brand-b.com", agency, alice, brandB), `profileId: "` + brandA + `"`},
			"without signing in":                 {&session{host: "agency.example.com", access: "not-a-token"}, `profileId: "` + brandA + `"`},
			"another tenant's administrator":     {signIn("other.example.com", other, staff, ""), `profileId: "` + brandA + `"`},
			"a profile of a tenant she isn't on": {signIn("other.example.com", other, alice, personal), `profileId: "` + brandA + `"`},
		}

		for name, refusal := range refusals {
			got, message, cookies := switchTo(refusal.s, refusal.args)

			if message == "" || got.ProfileId != "" {
				t.Errorf("%s: allowed (%+v)", name, got)
			}
			if cookies[string(AccessTokenKey)] != "" || cookies[string(RefreshTokenKey)] != "" {
				t.Errorf("%s: refused, but tokens were issued", name)
			}
			if refusal.s.refresh != "" {
				if row := refreshRow(refusal.s.refresh); helper.GetValueOfBoolean(row, "revoked") {
					t.Errorf("%s: refused, but the session's refresh token was retired", name)
				}
			}
		}
	})

	t.Run("a new user's first requests make one personal profile", func(t *testing.T) {
		carol := user("carol")

		var wait sync.WaitGroup
		for i := 0; i < 8; i++ {
			wait.Add(1)
			go func() {
				defer wait.Done()
				y.GetUser(datatype.DataMap{"userId": carol}, false)
			}()
		}
		wait.Wait()

		if got := listed(y.accountProfiles(carol, agency)); !same(got, "Private Profile:owner") {
			t.Errorf("carol's profiles after signing in: %v", got)
		}
	})

	t.Run("a profile's own domain keeps its profile", func(t *testing.T) {
		got := whoAmI(signIn("brand-b.com", agency, alice, personal))

		if got.ProfileId != brandB || len(got.Profiles) != 1 || got.Profiles[0].ID != brandB || !got.Profiles[0].IsCurrent {
			t.Errorf("on brand-b.com: %+v", got)
		}
	})

	t.Run("a refresh keeps the profile while it is still the user's", func(t *testing.T) {
		refresh := func(s *session) string {
			t.Helper()

			recorder := do(s, http.MethodGet, "/refresh", nil)
			if recorder.Code != http.StatusOK {
				t.Fatalf("/refresh: %d %s", recorder.Code, recorder.Body.String())
			}

			for _, cookie := range recorder.Result().Cookies() {
				if cookie.Name == string(AccessTokenKey) && cookie.Value != "" {
					return tokenProfile(cookie.Value)
				}
			}

			t.Fatalf("/refresh set no access token: %s", recorder.Body.String())
			return ""
		}

		if got := refresh(signIn("agency.example.com", agency, alice, brandA)); got != brandA {
			t.Errorf("still a member: refreshed onto %s, want Brand A", got)
		}

		// Her membership ends: the next refresh takes her off the profile.
		mustUpdate(t, y, "ProfileUser", membership, datatype.DataMap{"status": "inactive"})

		if got := refresh(signIn("agency.example.com", agency, alice, brandA)); got != personal {
			t.Errorf("no longer a member: refreshed onto %s, want her personal profile", got)
		}
		if got := listed(y.accountProfiles(alice, agency)); !same(got, "Private Profile:owner") {
			t.Errorf("no longer a member: %v", got)
		}

		// A session with no profile stays without one.
		if got := refresh(signIn("agency.example.com", agency, staff, "")); got != "" {
			t.Errorf("a session without a profile was put on %s", got)
		}
	})
}
