package yekonga

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"

	mainConfig "github.com/robertkonga/yekonga-server-go/v3/config"
	"github.com/robertkonga/yekonga-server-go/v3/datatype"
	"github.com/robertkonga/yekonga-server-go/v3/helper"
	"github.com/robertkonga/yekonga-server-go/v3/helper/jwt"
	"github.com/robertkonga/yekonga-server-go/v3/plugins/mongo-driver/bson"
)

// newHostRequest is a request on host that has been through the client and
// tenant middlewares.
func newHostRequest(t *testing.T, y *YekongaData, host string) *Request {
	t.Helper()

	httpRequest := httptest.NewRequest(http.MethodGet, "http://"+host+"/", nil)
	req := &Request{HttpRequest: httpRequest, App: y}
	res := &Response{}

	if _, err := ClientMiddleware(req, res); err != nil {
		t.Fatal(err)
	}
	if status, err := TenantCatchMiddleware(req, res); err != nil {
		t.Fatalf("%s: tenant middleware: %d %v", host, status, err)
	}

	return req
}

func TestTenantMiddlewareBindsHostProfile(t *testing.T) {
	y := newTestCacheServer(mainConfig.YekongaConfig{HasTenant: true, HasTenantProfile: true})
	tenant := &datatype.DataMap{"_id": "t1", "id": "t1", "name": "Agency"}
	profile := &datatype.DataMap{"_id": "p1", "id": "p1", "tenantId": "t1", "name": "Brand"}

	y.tenantCache.set("agency.example.com", tenantRecords{tenant: tenant})
	y.tenantCache.set("brand.example.com", tenantRecords{tenant: tenant, profile: profile})

	t.Run("a profile's host", func(t *testing.T) {
		req := newHostRequest(t, y, "brand.example.com")

		if got := req.TenantId(); got != "t1" {
			t.Errorf("TenantId() = %v, want the profile's tenant t1", got)
		}
		if got := req.ProfileId(); got != "p1" {
			t.Errorf("ProfileId() = %q, want p1", got)
		}
		if got := req.Client().ProfileId; got != "p1" {
			t.Errorf("Client().ProfileId = %q, want p1", got)
		}
		if got := req.Tenant(); got.ProfileId != "p1" || got.ProfileName != "Brand" || got.TenantName != "Agency" {
			t.Errorf("Tenant() = profile %q %q of tenant %q, want p1 Brand of Agency", got.ProfileId, got.ProfileName, got.TenantName)
		}

		// A handler changing its copy must not reach the cached record.
		req.Profile()["name"] = "changed by a handler"
		if (*profile)["name"] != "Brand" || req.Profile()["name"] != "Brand" {
			t.Error("a change to Profile() leaked into the shared record")
		}
	})

	t.Run("the tenant's own host", func(t *testing.T) {
		req := newHostRequest(t, y, "agency.example.com")

		if got := req.TenantId(); got != "t1" {
			t.Errorf("TenantId() = %v, want t1", got)
		}
		if req.ProfileId() != "" || req.Profile() != nil || req.Client().ProfileId != "" || req.Tenant().ProfileId != "" {
			t.Error("a request on the tenant's own host was bound to a profile")
		}
	})
}

func TestProfileSettingsOverrideTheTenants(t *testing.T) {
	tenantConfig := datatype.DataMap{
		"tenantId":     "t1",
		"defaultTheme": "lightTheme",
		"lightTheme": map[string]interface{}{
			"logo": "/tenant-logo.png",
			// Nested documents come out of MongoDB as bson.D.
			"semantic":   bson.D{{Key: "primary", Value: "#111111"}, {Key: "secondary", Value: "#222222"}},
			"background": map[string]interface{}{"body": "#ffffff"},
		},
		"darkTheme":         map[string]interface{}{"logo": "/tenant-dark.png"},
		"smtp":              map[string]interface{}{"host": "smtp.tenant.com", "password": "tenant-secret"},
		"sms":               map[string]interface{}{"sender": "TENANT"},
		"publicCanRegister": true,
		"hasMembership":     true,
		"websiteConfig":     map[string]interface{}{"title": "Agency", "footer": "Agency Ltd"},
	}
	profileConfig := datatype.DataMap{
		"profileId":    "p1",
		"defaultTheme": "darkTheme",
		"lightTheme": map[string]interface{}{
			"logo":       "", // left blank in the form: not set
			"semantic":   map[string]interface{}{"primary": "#ff0000", "secondary": nil},
			"background": map[string]interface{}{},
		},
		"darkTheme":         nil,
		"smtp":              map[string]interface{}{"host": "smtp.brand.com"},
		"sms":               map[string]interface{}{},
		"publicCanRegister": false,
		"hasMembership":     nil,
		"websiteConfig":     map[string]interface{}{"title": "Brand A"},
	}

	got := profileSettings(tenantConfig, profileConfig)

	want := datatype.DataMap{
		"tenantId":     "t1",
		"defaultTheme": "darkTheme",
		"lightTheme": map[string]interface{}{
			"logo":       "/tenant-logo.png",
			"semantic":   map[string]interface{}{"primary": "#ff0000", "secondary": "#222222"},
			"background": map[string]interface{}{"body": "#ffffff"},
		},
		"darkTheme": map[string]interface{}{"logo": "/tenant-dark.png"},
		// Gateway settings are taken whole: the tenant's password must not
		// end up with the profile's host.
		"smtp":              map[string]interface{}{"host": "smtp.brand.com"},
		"sms":               map[string]interface{}{"sender": "TENANT"},
		"publicCanRegister": false,
		"hasMembership":     true,
		"websiteConfig":     map[string]interface{}{"title": "Brand A", "footer": "Agency Ltd"},
	}

	if !reflect.DeepEqual(got, want) {
		gotJson, _ := json.MarshalIndent(got, "", "  ")
		wantJson, _ := json.MarshalIndent(want, "", "  ")
		t.Errorf("profileSettings:\n%s\nwant:\n%s", gotJson, wantJson)
	}

	// Both records are cached and shared between requests.
	semantic := tenantConfig["lightTheme"].(map[string]interface{})["semantic"].(bson.D)
	if tenantConfig["defaultTheme"] != "lightTheme" || semantic[0].Value != "#111111" ||
		helper.GetValueOfString(tenantConfig, "websiteConfig.title") != "Agency" {
		t.Errorf("the tenant's own settings were changed: %v", tenantConfig)
	}
}

// newProfileTestServer is a server with tenant profiles on, a model that is
// per profile (products) and one that is the whole tenant's (categories).
func newProfileTestServer(t *testing.T, port string, dbName string) *YekongaData {
	t.Helper()

	var cfg mainConfig.YekongaConfig
	cfg.AppName = dbName
	cfg.Domain = "platform.example.com"
	cfg.HasTenant = true
	cfg.HasTenantProfile = true
	cfg.IsAuthorizationServer = true
	cfg.Database.Kind = mainConfig.DBTypeMongodb
	cfg.Database.Host = "127.0.0.1"
	cfg.Database.Port = port
	cfg.Database.DatabaseName = dbName

	y := ServerConfig(cfg, DatabaseStructure{
		"products": {
			"tenantId":  {Kind: "ID", ForeignKey: CollectionFieldConfigForeignKey{Model: "Tenant", Key: "id"}},
			"profileId": {Kind: "ID", ForeignKey: CollectionFieldConfigForeignKey{Model: "Profile", Key: "id"}},
			"name":      {Kind: "String"},
			"code":      {Kind: "String"},
		},
		"categories": {
			"tenantId": {Kind: "ID", ForeignKey: CollectionFieldConfigForeignKey{Model: "Tenant", Key: "id"}},
			"name":     {Kind: "String"},
		},
	})

	db := y.dbConnect.mongodbClient.Database(dbName)
	db.Drop(context.Background())
	t.Cleanup(func() { db.Drop(context.Background()) })

	return y
}

// signIn makes req a request from userId.
func signIn(req *Request, userId string) *Request {
	req.SetContext(string(UserInfoPayloadKey), datatype.DataMap{"id": userId})

	return req
}

// names returns the sorted "name" of each record.
func names(records *[]datatype.DataMap) []string {
	list := []string{}
	if records != nil {
		for _, record := range *records {
			list = append(list, helper.GetValueOfString(record, "name"))
		}
	}
	sort.Strings(list)

	return list
}

func TestOnlyAppModelsArePerProfile(t *testing.T) {
	models := NewSystemModels(&mainConfig.YekongaConfig{IsAuthorizationServer: true, HasTenant: true, HasPaymentModule: true}, NewDatabaseStructure(DatabaseStructure{
		"products":   {"profileId": {Kind: "ID"}, "name": {Kind: "String"}},
		"categories": {"name": {Kind: "String"}},
	}, &mainConfig.YekongaConfig{IsAuthorizationServer: true, HasTenant: true, HasPaymentModule: true}, false))

	if !models["Product"].HasProfile {
		t.Error("an app model with a profileId should be per profile")
	}
	if models["Category"].HasProfile {
		t.Error("an app model without a profileId is not per profile")
	}

	// Built-in models have a profileId for other reasons; scoping them by
	// the host's profile would hide sessions, permissions and payments.
	for _, name := range []string{"RefreshToken", "LoginAttempt", "AuthUserPermission", "Payment", "Profile"} {
		model, ok := models[name]
		if !ok {
			t.Fatalf("no %s model", name)
		}
		if model.HasProfile {
			t.Errorf("built-in %s must not be scoped by profile", name)
		}
	}
}

// Records of a per-profile model stay within the profile whose domain the
// request came in on; the tenant's own domain sees them all.
//
//	YEKONGA_TEST_MONGO_PORT=27999 go test -run TestProfileScopedData ./yekonga/
func TestProfileScopedData(t *testing.T) {
	port := os.Getenv("YEKONGA_TEST_MONGO_PORT")
	if port == "" {
		t.Skip("set YEKONGA_TEST_MONGO_PORT to run against a throwaway MongoDB server")
	}

	t.Setenv("HOME", t.TempDir())

	y := newProfileTestServer(t, port, "yekonga_profile_scope_test")

	agency := mustCreate(t, y, "Tenant", datatype.DataMap{"name": "Agency", "domain": "agency.example.com"})
	brandA := mustCreate(t, y, "Profile", datatype.DataMap{"tenantId": agency, "name": "Brand A", "domain": "brand-a.com"})
	brandB := mustCreate(t, y, "Profile", datatype.DataMap{"tenantId": agency, "name": "Brand B", "domain": "brand-b.com"})

	on := func(host string, model string) *DataModelQuery {
		return y.ModelQuery(model).SetRequest(newHostRequest(t, y, host), &Response{})
	}
	create := func(host string, model string, data datatype.DataMap) datatype.DataMap {
		t.Helper()
		record, ok := on(host, model).Create(data).(*datatype.DataMap)
		if !ok || record == nil {
			t.Fatalf("create %s on %s failed", model, host)
		}
		return *record
	}
	same := func(got []string, want ...string) bool {
		return reflect.DeepEqual(got, append([]string{}, want...))
	}

	// One product made on each profile's domain (the first trying to plant
	// itself in the other profile), one on the tenant's, and a category.
	a1 := create("brand-a.com", "Product", datatype.DataMap{"name": "A1", "code": "p1", "profileId": brandB})
	b1 := create("brand-b.com", "Product", datatype.DataMap{"name": "B1", "code": "p1"})
	create("agency.example.com", "Product", datatype.DataMap{"name": "Shared"})
	create("agency.example.com", "Category", datatype.DataMap{"name": "Shoes"})

	t.Run("a create is stamped with the host's profile", func(t *testing.T) {
		if got := idString(a1[ProfileIDKey]); got != brandA {
			t.Errorf("made on brand-a.com: profileId %s, want %s (not the one the client sent)", got, brandA)
		}
		if got := idString(a1[TenantIDKey]); got != agency {
			t.Errorf("made on brand-a.com: tenantId %s, want %s", got, agency)
		}
	})

	t.Run("reads", func(t *testing.T) {
		if got := names(on("brand-a.com", "Product").Find(nil)); !same(got, "A1") {
			t.Errorf("brand-a.com sees %v, want [A1]", got)
		}
		if got := names(on("brand-b.com", "Product").Find(nil)); !same(got, "B1") {
			t.Errorf("brand-b.com sees %v, want [B1]", got)
		}
		if got := names(on("agency.example.com", "Product").Find(nil)); !same(got, "A1", "B1", "Shared") {
			t.Errorf("the tenant's domain sees %v, want every profile's", got)
		}
		if got := on("brand-a.com", "Product").Count(nil); got != 1 {
			t.Errorf("brand-a.com counts %d products, want 1", got)
		}

		// Asking for the other profile's records doesn't get them: the
		// host's profile replaces the filter.
		if got := names(on("brand-a.com", "Product").Find(datatype.DataMap{"profileId": brandB})); !same(got, "A1") {
			t.Errorf("brand-a.com read %v with a profileId filter for the other profile, want its own [A1]", got)
		}
		if got := on("brand-a.com", "Product").FindOne(datatype.DataMap{"_id": syncRecordId(b1)}); helper.IsNotEmpty(got) {
			t.Error("brand-a.com read the other profile's product by id")
		}

		if got := names(on("brand-a.com", "Category").Find(nil)); !same(got, "Shoes") {
			t.Errorf("brand-a.com sees categories %v, want the tenant's [Shoes]", got)
		}
		if got := names(on("brand-a.com", "Product").SkipProfile().Find(nil)); !same(got, "A1", "B1", "Shared") {
			t.Errorf("SkipProfile sees %v, want every profile's", got)
		}
	})

	t.Run("the generated GraphQL API", func(t *testing.T) {
		y.graphqlBuild.initialize()

		query := func(host string) string {
			req := newHostRequest(t, y, host)
			result := executeGraphql(graphqlExecution{
				Schema:        &y.graphqlBuild.Schema,
				Cache:         y.graphqlBuild.documentCache,
				RequestString: `{ products { name } }`,
				RootObject:    map[string]interface{}{},
				Context:       &RequestContext{App: y, Request: req, Client: req.Client()},
				Parent:        context.Background(),
			})
			if len(result.Errors) > 0 {
				t.Fatalf("products on %s: %v", host, result.Errors)
			}

			out, _ := json.Marshal(result.Data)
			return string(out)
		}

		onProfile, onTenant := query("brand-a.com"), query("agency.example.com")

		if !strings.Contains(onProfile, `"A1"`) || strings.Contains(onProfile, `"B1"`) || strings.Contains(onProfile, `"Shared"`) {
			t.Errorf("products on brand-a.com: %s, want A1 only", onProfile)
		}
		if !strings.Contains(onTenant, `"A1"`) || !strings.Contains(onTenant, `"B1"`) || !strings.Contains(onTenant, `"Shared"`) {
			t.Errorf("products on the tenant's domain: %s, want every profile's", onTenant)
		}
	})

	t.Run("writes", func(t *testing.T) {
		otherId := syncRecordId(b1)

		on("brand-a.com", "Product").Update(datatype.DataMap{"name": "hacked"}, datatype.DataMap{"_id": otherId})
		on("brand-a.com", "Product").Delete(datatype.DataMap{"_id": otherId})

		if got := find(y, "Product", otherId); got == nil || (*got)["name"] != "B1" {
			t.Errorf("brand-a.com changed or deleted the other profile's product: %v", got)
		}

		// Its own it can change, but not hand to the other profile.
		ownId := syncRecordId(a1)
		on("brand-a.com", "Product").Update(datatype.DataMap{"name": "A1 renamed", "profileId": brandB}, datatype.DataMap{"_id": ownId})

		got := find(y, "Product", ownId)
		if got == nil || (*got)["name"] != "A1 renamed" || idString((*got)[ProfileIDKey]) != brandA {
			t.Errorf("after its own update: %v, want it renamed and still Brand A's", got)
		}
	})

	t.Run("an import stays in the profile", func(t *testing.T) {
		// "p1" is also the code of Brand B's product.
		on("brand-a.com", "Product").Import([]interface{}{
			datatype.DataMap{"code": "p1", "name": "A1 imported"},
			datatype.DataMap{"code": "p2", "name": "A2"},
		}, []string{"code"})

		if got := find(y, "Product", syncRecordId(b1)); got == nil || (*got)["name"] != "B1" {
			t.Errorf("an import on brand-a.com overwrote the other profile's product: %v", got)
		}
		if got := names(on("brand-a.com", "Product").Find(nil)); !same(got, "A1 imported", "A2") {
			t.Errorf("brand-a.com has %v after the import, want [A1 imported A2]", got)
		}
		if got := names(on("brand-b.com", "Product").Find(nil)); !same(got, "B1") {
			t.Errorf("brand-b.com has %v after the other profile's import, want [B1]", got)
		}
	})
}

// A profile's own settings replace the tenant's on the profile's domains,
// and nowhere else.
//
//	YEKONGA_TEST_MONGO_PORT=27999 go test -run TestProfileConfigOverridesTenantConfig ./yekonga/
func TestProfileConfigOverridesTenantConfig(t *testing.T) {
	port := os.Getenv("YEKONGA_TEST_MONGO_PORT")
	if port == "" {
		t.Skip("set YEKONGA_TEST_MONGO_PORT to run against a throwaway MongoDB server")
	}

	t.Setenv("HOME", t.TempDir())

	y := newProfileTestServer(t, port, "yekonga_profile_config_test")

	agency := mustCreate(t, y, "Tenant", datatype.DataMap{"name": "Agency", "domain": "agency.example.com", "language": "en"})
	brandA := mustCreate(t, y, "Profile", datatype.DataMap{"tenantId": agency, "name": "Brand A", "domain": "brand-a.com"})
	mustCreate(t, y, "Profile", datatype.DataMap{"tenantId": agency, "name": "Brand B", "domain": "brand-b.com"})

	mustCreate(t, y, "TenantConfig", datatype.DataMap{
		"tenantId":     agency,
		"defaultTheme": "lightTheme",
		"lightTheme": map[string]interface{}{
			"logo":     "/uploads/agency.png",
			"semantic": map[string]interface{}{"primary": "#111111", "secondary": "#222222"},
		},
		"smtp":              map[string]interface{}{"host": "smtp.agency.com"},
		"publicCanRegister": true,
		"websiteConfig":     map[string]interface{}{"title": "Agency", "footer": "Agency Ltd"},
	})
	brandConfig := mustCreate(t, y, "ProfileConfig", datatype.DataMap{
		"tenantId":          agency,
		"profileId":         brandA,
		"defaultTheme":      "darkTheme",
		"lightTheme":        map[string]interface{}{"semantic": map[string]interface{}{"primary": "#ff0000"}},
		"smtp":              map[string]interface{}{"host": "smtp.brand-a.com"},
		"publicCanRegister": false,
		"websiteConfig":     map[string]interface{}{"title": "Brand A"},
		"language":          "sw",
	})

	on := func(host string) mainConfig.TenantConfig {
		return newHostRequest(t, y, host).Tenant()
	}
	check := func(t *testing.T, host string, primary, secondary, logo, defaultTheme, language, smtpHost, title string, publicCanRegister bool) {
		t.Helper()

		got := on(host)
		website := helper.ToDataMap(got.WebsiteConfig)

		values := []struct{ name, got, want string }{
			{"primary colour", string(got.LightTheme.Semantic.Primary), primary},
			{"secondary colour", string(got.LightTheme.Semantic.Secondary), secondary},
			{"logo", got.LightTheme.Logo, logo},
			{"default theme", got.DefaultTheme, defaultTheme},
			{"language", got.Language, language},
			{"smtp host", helper.GetValueOfString(got.Smtp, "host"), smtpHost},
			{"website title", helper.GetValueOfString(website, "title"), title},
			{"website footer", helper.GetValueOfString(website, "footer"), "Agency Ltd"},
		}
		for _, v := range values {
			if v.got != v.want {
				t.Errorf("%s: %s = %q, want %q", host, v.name, v.got, v.want)
			}
		}
		if got.PublicCanRegister != publicCanRegister {
			t.Errorf("%s: publicCanRegister = %v, want %v", host, got.PublicCanRegister, publicCanRegister)
		}
	}

	t.Run("the profile with settings of its own", func(t *testing.T) {
		check(t, "brand-a.com", "#ff0000", "#222222", "/uploads/agency.png", "dark", "sw", "smtp.brand-a.com", "Brand A", false)
	})

	t.Run("a profile without any, and the tenant", func(t *testing.T) {
		check(t, "brand-b.com", "#111111", "#222222", "/uploads/agency.png", "light", "en", "smtp.agency.com", "Agency", true)
		check(t, "agency.example.com", "#111111", "#222222", "/uploads/agency.png", "light", "en", "smtp.agency.com", "Agency", true)
	})

	t.Run("the public tenant config and theme", func(t *testing.T) {
		get := func(host, path string) string {
			return serve(y, httptest.NewRequest(http.MethodGet, "http://"+host+y.AppendBaseUrl(path), nil)).Body.String()
		}

		config := get("brand-a.com", "tenant-config")
		if !strings.Contains(config, "#ff0000") || !strings.Contains(config, `"profileName":"Brand A"`) {
			t.Errorf("/tenant-config on brand-a.com doesn't have the profile's theme: %s", config)
		}
		if strings.Contains(config, "smtp.brand-a.com") {
			t.Error("/tenant-config served the profile's SMTP settings")
		}

		// 255 0 0 is #ff0000 as the CSS variables carry it.
		if css := get("brand-a.com", "theme.css"); !strings.Contains(css, "255 0 0") {
			t.Error("/theme.css on brand-a.com doesn't use the profile's primary colour")
		}
		if css := get("agency.example.com", "theme.css"); strings.Contains(css, "255 0 0") {
			t.Error("/theme.css on the tenant's domain uses a profile's colour")
		}
	})

	t.Run("a change applies at once", func(t *testing.T) {
		mustUpdate(t, y, "ProfileConfig", brandConfig, datatype.DataMap{
			"lightTheme": map[string]interface{}{"semantic": map[string]interface{}{"primary": "#00ff00"}},
		})

		if got := string(on("brand-a.com").LightTheme.Semantic.Primary); got != "#00ff00" {
			t.Errorf("primary colour after the update = %q, want #00ff00", got)
		}
	})
}

// A host belongs to one tenant or one profile, and only the tenant's
// administrators can change its profiles' hosts.
//
//	YEKONGA_TEST_MONGO_PORT=27999 go test -run TestProfileHostWrites ./yekonga/
func TestProfileHostWrites(t *testing.T) {
	port := os.Getenv("YEKONGA_TEST_MONGO_PORT")
	if port == "" {
		t.Skip("set YEKONGA_TEST_MONGO_PORT to run against a throwaway MongoDB server")
	}

	t.Setenv("HOME", t.TempDir())

	y := newProfileTestServer(t, port, "yekonga_profile_hosts_test")

	owner := mustCreate(t, y, "User", datatype.DataMap{"username": "owner"})
	admin := mustCreate(t, y, "User", datatype.DataMap{"username": "admin"})
	staff := mustCreate(t, y, "User", datatype.DataMap{"username": "staff"})

	agency := mustCreate(t, y, "Tenant", datatype.DataMap{"name": "Agency", "domain": "agency.example.com", "userId": owner})
	other := mustCreate(t, y, "Tenant", datatype.DataMap{"name": "Other agency", "domain": "other.example.com"})
	mustCreate(t, y, "TenantUser", datatype.DataMap{"tenantId": agency, "userId": admin, "role": "admin", "status": "active"})
	mustCreate(t, y, "TenantUser", datatype.DataMap{"tenantId": agency, "userId": staff, "role": "public", "status": "active"})

	brandA := mustCreate(t, y, "Profile", datatype.DataMap{"tenantId": agency, "name": "Brand A", "domain": "brand-a.com"})
	brandB := mustCreate(t, y, "Profile", datatype.DataMap{"tenantId": agency, "name": "Brand B"})

	// refused reports the error a write was refused with, or "".
	refused := func(outcome interface{}) string {
		if err, ok := outcome.(error); ok && err != nil {
			return err.Error()
		}
		return ""
	}
	profiles := func() *DataModelQuery { return y.ModelQuery("Profile") }
	as := func(userId string) *DataModelQuery {
		req := newHostRequest(t, y, "agency.example.com")
		if userId != "" {
			signIn(req, userId)
		}
		return profiles().SetRequest(req, &Response{})
	}
	byId := func(id string) datatype.DataMap { return datatype.DataMap{"_id": id} }

	t.Run("a host is taken once", func(t *testing.T) {
		tests := []struct {
			name, field, host string
		}{
			{"a tenant's", "domain", "agency.example.com"},
			{"another tenant's", "customDomain", "other.example.com"},
			{"another profile's", "subdomain", "brand-a.com"},
			{"another profile's, in another case", "domain", " Brand-A.com "},
			{"the server's own", "domain", "platform.example.com"},
		}

		for _, tt := range tests {
			if refused(profiles().Create(datatype.DataMap{"tenantId": agency, "name": "New", tt.field: tt.host})) == "" {
				t.Errorf("a new profile took %s host %q", tt.name, tt.host)
			}
			if refused(profiles().Update(datatype.DataMap{tt.field: tt.host}, byId(brandB))) == "" {
				t.Errorf("an update gave a profile %s host %q", tt.name, tt.host)
			}
		}

		if reason := refused(profiles().UpdateMany(datatype.DataMap{"customDomain": "both.example.com"}, datatype.DataMap{"tenantId": agency})); reason == "" {
			t.Error("one update gave the same host to two profiles")
		}

		if refused(y.ModelQuery("Tenant").Update(datatype.DataMap{"customDomain": "brand-a.com"}, byId(other))) == "" {
			t.Error("a tenant took a profile's host")
		}
		if refused(y.ModelQuery("Tenant").Create(datatype.DataMap{"name": "Hijacker", "subdomain": "brand-a.com"})) == "" {
			t.Error("a new tenant took a profile's host")
		}
	})

	t.Run("free hosts and unchanged ones are fine", func(t *testing.T) {
		// Saved again with the host it already has, and given a new one.
		if reason := refused(profiles().Update(datatype.DataMap{"name": "Brand A", "domain": "brand-a.com", "customDomain": "Brand-A.Shop"}, byId(brandA))); reason != "" {
			t.Fatalf("refused: %s", reason)
		}

		got := find(y, "Profile", brandA)
		if got == nil || (*got)["customDomain"] != "brand-a.shop" {
			t.Errorf("customDomain stored as %v, want it lower-cased to brand-a.shop", (*got)["customDomain"])
		}

		if records := y.resolveHost("brand-a.shop"); records.profile == nil || syncRecordId(*records.profile) != brandA {
			t.Error("the new host doesn't resolve to the profile")
		}

		if reason := refused(y.ModelQuery("Tenant").Update(datatype.DataMap{"name": "Agency", "domain": "agency.example.com"}, byId(agency))); reason != "" {
			t.Errorf("a tenant saved again with its own domain was refused: %s", reason)
		}
	})

	t.Run("only the tenant's administrators change hosts", func(t *testing.T) {
		host := 0
		next := func() datatype.DataMap {
			host++
			return datatype.DataMap{"customSubdomain": fmt.Sprintf("b%d.example.com", host)}
		}

		for name, userId := range map[string]string{"nobody signed in": "", "a tenant user who isn't an administrator": staff} {
			if refused(as(userId).Update(next(), byId(brandB))) == "" {
				t.Errorf("%s gave a profile a host", name)
			}
			if refused(as(userId).Create(datatype.DataMap{"name": "New", "domain": fmt.Sprintf("new%d.example.com", host)})) == "" {
				t.Errorf("%s created a profile with a host", name)
			}
			if refused(as(userId).Update(datatype.DataMap{"domain": nil}, byId(brandA))) == "" {
				t.Errorf("%s took a profile's host away", name)
			}
			if refused(as(userId).Update(datatype.DataMap{"tenantId": other}, byId(brandA))) == "" {
				t.Errorf("%s moved a profile and its hosts to another tenant", name)
			}
		}

		// Anything else about the profile isn't restricted, even when the
		// form sends the domain back unchanged.
		if reason := refused(as(staff).Update(datatype.DataMap{"description": "Shoes", "domain": "brand-a.com"}, byId(brandA))); reason != "" {
			t.Errorf("a change that leaves the hosts alone was refused: %s", reason)
		}

		for name, userId := range map[string]string{"the tenant's owner": owner, "a tenant administrator": admin} {
			if reason := refused(as(userId).Update(next(), byId(brandB))); reason != "" {
				t.Errorf("%s was refused: %s", name, reason)
			}

			// Their tenant, but not the one the profile would move to.
			if refused(as(userId).Update(datatype.DataMap{"tenantId": other}, byId(brandA))) == "" {
				t.Errorf("%s moved a profile and its hosts into a tenant they don't run", name)
			}
		}

		withMasterKey := newHostRequest(t, y, "agency.example.com")
		withMasterKey.SetContext(string(MasterKey), "key")
		if reason := refused(profiles().SetRequest(withMasterKey, &Response{}).Update(next(), byId(brandB))); reason != "" {
			t.Errorf("a request with the master key was refused: %s", reason)
		}

		if got := find(y, "Profile", brandA); got == nil || (*got)["domain"] != "brand-a.com" || idString((*got)[TenantIDKey]) != agency {
			t.Errorf("Brand A after the refused writes: %v", got)
		}
	})

	t.Run("a profile's hosts can't be imported", func(t *testing.T) {
		outcome := profiles().Import([]interface{}{datatype.DataMap{"tenantId": agency, "name": "Imported", "domain": "imported.example.com"}}, nil)
		if refused(outcome) == "" {
			t.Error("an import gave a profile a host")
		}
	})
}

// A tenant with two profiles on their own domains, on MongoDB. Point it at a
// throwaway server; it drops its database:
//
//	YEKONGA_TEST_MONGO_PORT=27999 go test -run TestTenantProfileHosts ./yekonga/
func TestTenantProfileHosts(t *testing.T) {
	port := os.Getenv("YEKONGA_TEST_MONGO_PORT")
	if port == "" {
		t.Skip("set YEKONGA_TEST_MONGO_PORT to run against a throwaway MongoDB server")
	}

	t.Setenv("HOME", t.TempDir())

	y := newProfileTestServer(t, port, "yekonga_tenant_profile_test")

	agency := mustCreate(t, y, "Tenant", datatype.DataMap{"name": "Agency", "domain": "agency.example.com"})
	other := mustCreate(t, y, "Tenant", datatype.DataMap{"name": "Other agency", "domain": "other.example.com"})

	brandA := mustCreate(t, y, "Profile", datatype.DataMap{"tenantId": agency, "name": "Brand A", "subdomain": "a.agency.example.com", "customDomain": "brand-a.com"})
	brandB := mustCreate(t, y, "Profile", datatype.DataMap{"tenantId": agency, "name": "Brand B", "domain": "brand-b.com"})

	// Profiles that must not resolve: a personal profile (no tenant), and
	// ones claiming a tenant's host or the server's own. Writes refuse the
	// latter now, so it's put there as data from before the feature was on.
	mustCreate(t, y, "Profile", datatype.DataMap{"name": "Private Profile", "domain": "personal.example.com"})
	y.Config.HasTenantProfile = false
	mustCreate(t, y, "Profile", datatype.DataMap{"tenantId": other, "name": "Squatter", "domain": "agency.example.com", "customDomain": "platform.example.com"})
	y.Config.HasTenantProfile = true

	type landing struct {
		Domain      string `json:"domain"`
		TenantId    string `json:"tenantId"`
		ProfileId   string `json:"profileId"`
		ProfileName string `json:"profileName"`
	}

	land := func(t *testing.T, host string) (int, landing) {
		t.Helper()

		var body landing
		recorder := serve(y, httptest.NewRequest(http.MethodGet, "http://"+host+"/tenant", nil))
		json.Unmarshal(recorder.Body.Bytes(), &body)

		return recorder.Code, body
	}

	tests := []struct {
		host              string
		status            int
		tenant, profileId string
	}{
		{"agency.example.com", http.StatusOK, agency, ""}, // the tenant's host, even with a profile claiming it
		{"a.agency.example.com", http.StatusOK, agency, brandA},
		{"brand-a.com", http.StatusOK, agency, brandA},
		{"brand-b.com", http.StatusOK, agency, brandB},
		{"other.example.com", http.StatusOK, other, ""},
		{"personal.example.com", http.StatusNotFound, "", ""},
		{"unknown.example.com", http.StatusNotFound, "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.host, func(t *testing.T) {
			status, got := land(t, tt.host)

			if status != tt.status || got.TenantId != tt.tenant || got.ProfileId != tt.profileId {
				t.Errorf("GET /tenant = %d tenant %q profile %q, want %d tenant %q profile %q",
					status, got.TenantId, got.ProfileId, tt.status, tt.tenant, tt.profileId)
			}
		})
	}

	t.Run("the server's own domain is never a profile's", func(t *testing.T) {
		if records := y.resolveHost("platform.example.com"); records.tenant != nil || records.profile != nil {
			t.Error("a profile naming the server's domain captured it")
		}
	})

	t.Run("a domain given to a profile later resolves at once", func(t *testing.T) {
		if status, _ := land(t, "brand-b.shop"); status != http.StatusNotFound {
			t.Fatalf("brand-b.shop resolved before any profile had it (%d)", status)
		}

		mustUpdate(t, y, "Profile", brandB, datatype.DataMap{"customDomain": "brand-b.shop"})

		// The miss above is cached; the profile write has to drop it.
		if _, got := land(t, "brand-b.shop"); got.ProfileId != brandB {
			t.Errorf("brand-b.shop resolved to profile %q after the update, want %q", got.ProfileId, brandB)
		}
	})

	t.Run("signing in on a profile's domain binds the session to it", func(t *testing.T) {
		user := mustCreate(t, y, "User", datatype.DataMap{"username": "ana", "firstName": "Ana", "role": "user"})
		own := mustCreate(t, y, "Profile", datatype.DataMap{"userId": user, "name": "Private Profile"})

		login := func(host string) datatype.DataMap {
			req := newHostRequest(t, y, host)
			result := y.GetLoginData(&RequestContext{App: y, Request: req, Client: req.Client(), Response: &Response{}}, &LoginData{UserID: user})
			if result == nil {
				t.Fatalf("%s: no login data", host)
			}
			return *result
		}

		if got := login("brand-a.com"); got["profileId"] != brandA || got["profileName"] != "Brand A" {
			t.Errorf("on brand-a.com: profile %v %q, want %s Brand A", got["profileId"], got["profileName"], brandA)
		}
		if got := login("agency.example.com"); got["profileId"] != own {
			t.Errorf("on the tenant's host: profile %v, want the user's own %s", got["profileId"], own)
		}
	})

	t.Run("login data and the token say whether the user owns the tenant and the profile", func(t *testing.T) {
		owner := mustCreate(t, y, "User", datatype.DataMap{"username": "olive", "role": "user"})
		ownersProfile := mustCreate(t, y, "Profile", datatype.DataMap{"userId": owner, "tenantId": agency, "name": "Olive"})
		mustUpdate(t, y, "Tenant", agency, datatype.DataMap{"userId": owner})

		member := mustCreate(t, y, "User", datatype.DataMap{"username": "max", "role": "user"})
		membersProfile := mustCreate(t, y, "Profile", datatype.DataMap{"userId": member, "tenantId": agency, "name": "Max"})

		tests := []struct {
			name, host, user, profileId string
			tenantOwner, profileOwner   bool
		}{
			{"the owner on their own profile", "agency.example.com", owner, ownersProfile, true, true},
			{"the owner on a profile of the tenant's", "brand-a.com", owner, brandA, true, false},
			{"a member on their own profile", "agency.example.com", member, membersProfile, false, true},
			{"a member on a profile of the tenant's", "brand-a.com", member, brandA, false, false},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				req := newHostRequest(t, y, tt.host)
				result := y.GetLoginData(&RequestContext{App: y, Request: req, Client: req.Client(), Response: &Response{}}, &LoginData{UserID: tt.user})
				if result == nil {
					t.Fatal("no login data")
				}
				got := *result

				if got["profileId"] != tt.profileId {
					t.Fatalf("on profile %v, want %s", got["profileId"], tt.profileId)
				}
				if got["tenantOwner"] != tt.tenantOwner || got["profileOwner"] != tt.profileOwner {
					t.Errorf("login data: tenantOwner %v profileOwner %v, want %v %v", got["tenantOwner"], got["profileOwner"], tt.tenantOwner, tt.profileOwner)
				}

				var payload TokenPayload
				if ok, _ := jwt.DecodeJWTInto(helper.GetValueOfString(got, "token"), y.Config.Authentication.SecretToken, &payload); !ok {
					t.Fatal("not a valid access token")
				}
				if payload.TenantOwner != tt.tenantOwner || payload.ProfileOwner != tt.profileOwner {
					t.Errorf("token: tenantOwner %v profileOwner %v, want %v %v", payload.TenantOwner, payload.ProfileOwner, tt.tenantOwner, tt.profileOwner)
				}

				// What a refreshed token is given.
				if y.isTenantOwner(agency, tt.user) != tt.tenantOwner || y.isProfileOwner(tt.profileId, tt.user) != tt.profileOwner {
					t.Errorf("isTenantOwner/isProfileOwner disagree with the login")
				}
			})
		}
	})

	t.Run("off by default", func(t *testing.T) {
		y.Config.HasTenantProfile = false
		y.tenantCache.clear()
		t.Cleanup(func() { y.Config.HasTenantProfile = true; y.tenantCache.clear() })

		if status, got := land(t, "brand-a.com"); status != http.StatusNotFound || got.ProfileId != "" {
			t.Errorf("brand-a.com resolved without hasTenantProfile (%d, profile %q)", status, got.ProfileId)
		}
	})
}
