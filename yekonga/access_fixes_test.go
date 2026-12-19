package yekonga

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sort"
	"testing"

	mainConfig "github.com/robertkonga/yekonga-server-go/v3/config"
	"github.com/robertkonga/yekonga-server-go/v3/datatype"
	"github.com/robertkonga/yekonga-server-go/v3/helper"
	"golang.org/x/crypto/bcrypt"
)

func TestGraphqlString(t *testing.T) {
	for value, want := range map[string]string{
		"6a3cb3193997fcd4fbe0553d": `"6a3cb3193997fcd4fbe0553d"`,
		`x"}}){id} other{id`:       `"x\"}}){id} other{id"`,
		`back\slash`:               `"back\\slash"`,
		"line\nbreak":              `"line\nbreak"`,
		"":                         `""`,
	} {
		if got := graphqlString(value); got != want {
			t.Errorf("graphqlString(%q) = %s, want %s", value, got, want)
		}
	}
}

// A service that calls another on its IP address names the site it means in
// the Origin header: the called server takes the tenant's domain from there.
// On a named host the host is the site, whatever the headers say.
func TestSiteOfARequestOnAnIPHost(t *testing.T) {
	site := func(target string, headers map[string]string) (string, string) {
		r := httptest.NewRequest(http.MethodGet, target, nil)
		for name, value := range headers {
			r.Header.Set(name, value)
		}

		req := &Request{HttpRequest: r, App: &YekongaData{Config: &mainConfig.YekongaConfig{}}}
		if _, err := ClientMiddleware(req, &Response{}); err != nil {
			t.Fatal(err)
		}

		return req.Client().OriginDomain(), req.Client().Origin
	}

	domain, origin := site("http://127.0.0.1:26201/auth/tenant", map[string]string{"Origin": "https://tenant.example.com", "X-Forwarded-Proto": "https"})
	if domain != "tenant.example.com" || origin != "https://tenant.example.com" {
		t.Errorf("on an IP host with an Origin: domain %q origin %q, want the Origin's site", domain, origin)
	}

	domain, _ = site("http://tenant.example.com/auth/tenant", map[string]string{"Origin": "https://other.example.com", "X-Forwarded-Host": "other.example.com"})
	if domain != "tenant.example.com" {
		t.Errorf("on a named host: domain %q, want the host's", domain)
	}
}

// A login proves the password whatever type the client says it is. Point it
// at a throwaway server; it drops its database:
//
//	YEKONGA_TEST_MONGO_PORT=27999 go test -run TestLoginNeedsThePassword ./yekonga/
func TestLoginNeedsThePassword(t *testing.T) {
	port := os.Getenv("YEKONGA_TEST_MONGO_PORT")
	if port == "" {
		t.Skip("set YEKONGA_TEST_MONGO_PORT to run against a throwaway MongoDB server")
	}

	t.Setenv("HOME", t.TempDir())

	const dbName = "yekonga_login_password_test"
	const authRoute = "/graphql/auth"
	const host = "agency.example.com"
	const password = "correct horse battery"
	const globalPassword = "the-global-password"

	var cfg mainConfig.YekongaConfig
	cfg.AppName = dbName
	cfg.Domain = "platform.example.com"
	cfg.HasTenant = true
	cfg.IsAuthorizationServer = true
	cfg.SecureAuthentication = true
	cfg.GlobalPassword = globalPassword
	cfg.Authentication.SecretToken = "cc927c050982A67Cec9Eb9fbbDA8aAfF"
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

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}

	mustCreate(t, y, "Tenant", datatype.DataMap{"name": "Agency", "domain": host})
	mustCreate(t, y, "User", datatype.DataMap{"username": "alice@example.com", "usernameType": "email", "email": "alice@example.com", "firstName": "Alice", "status": "active"})

	// The hash is written as it is: whatever Create does to a password, the
	// record holds this one.
	y.ModelQuery("User").SkipTenant().SkipBeforeCommit().Where("username", "alice@example.com").Update(datatype.DataMap{"password": string(hash)}, nil)

	type tokens struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
	}

	// login runs the mutation with the given input fields and returns the
	// tokens it answered with, nil when it refused.
	login := func(input string) *tokens {
		t.Helper()

		encoded, _ := json.Marshal(map[string]interface{}{
			"query": `mutation { login(input: {username: "alice@example.com", usernameType: email, ` + input + `}) { accessToken refreshToken } }`,
		})

		r := httptest.NewRequest(http.MethodPost, "http://"+host+authRoute, bytes.NewReader(encoded))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json")

		recorder := serve(y, r)

		var body struct {
			Data struct {
				Login *tokens `json:"login"`
			} `json:"data"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("login(%s): %d %s", input, recorder.Code, recorder.Body.String())
		}

		return body.Data.Login
	}

	signedIn := func(got *tokens) bool {
		return got != nil && (got.AccessToken != "" || got.RefreshToken != "")
	}

	if got := login(`password: "` + password + `"`); got == nil || got.AccessToken == "" || got.RefreshToken == "" {
		t.Fatalf("the right password did not sign in: %+v", got)
	}

	if got := login(`password: "` + globalPassword + `"`); got == nil || got.AccessToken == "" {
		t.Errorf("the global password did not sign in: %+v", got)
	}

	for name, input := range map[string]string{
		"a wrong password":                     `password: "not the password"`,
		`the password "true"`:                  `password: "true"`,
		"no password":                          `password: ""`,
		"type REGISTRATION without a password": `type: REGISTRATION`,
		"type REGISTRATION and password true":  `type: REGISTRATION, password: "true"`,
		"type REGISTRATION and a wrong one":    `type: REGISTRATION, password: "not the password"`,
		"type NORMAL and password true":        `type: NORMAL, password: "true"`,
	} {
		if got := login(input); signedIn(got) {
			t.Errorf("%s signed in: %+v", name, got)
		}
	}

	// With the password, a registration login still gets no access token.
	if got := login(`type: REGISTRATION, password: "` + password + `"`); got == nil || got.AccessToken != "" {
		t.Errorf("a registration login with the password: %+v, want it accepted with no access token", got)
	}
}

// The fixes that need a database, on one server: chart labels stay in the
// caller's tenant, a plain id inside AND/OR matches, and a refused page is an
// empty one. Point it at a throwaway server; it drops its database:
//
//	YEKONGA_TEST_MONGO_PORT=27999 go test -run TestAccessFixesAgainstMongo ./yekonga/
func TestAccessFixesAgainstMongo(t *testing.T) {
	port := os.Getenv("YEKONGA_TEST_MONGO_PORT")
	if port == "" {
		t.Skip("set YEKONGA_TEST_MONGO_PORT to run against a throwaway MongoDB server")
	}

	t.Setenv("HOME", t.TempDir())

	const dbName = "yekonga_access_fixes_test"

	var cfg mainConfig.YekongaConfig
	cfg.AppName = dbName
	cfg.Domain = "platform.example.com"
	cfg.HasTenant = true
	cfg.IsAuthorizationServer = true
	cfg.Database.Kind = mainConfig.DBTypeMongodb
	cfg.Database.Host = "127.0.0.1"
	cfg.Database.Port = port
	cfg.Database.DatabaseName = dbName

	tenant := CollectionFieldConfig{Kind: "ID", ForeignKey: CollectionFieldConfigForeignKey{Model: "Tenant", Key: "id"}}

	y := ServerConfig(cfg, DatabaseStructure{
		"outlets": {
			"tenantId": tenant,
			"name":     {Kind: "String"},
		},
		"orders": {
			"tenantId": tenant,
			"code":     {Kind: "String"},
			"amount":   {Kind: "Number"},
			"outletId": {Kind: "ID", ForeignKey: CollectionFieldConfigForeignKey{Model: "Outlet", Key: "id"}},
		},
		"vaults": {
			"tenantId": tenant,
			"name":     {Kind: "String"},
		},
	})
	y.graphqlBuild.initialize() // Start does this

	db := y.dbConnect.mongodbClient.Database(dbName)
	db.Drop(context.Background())
	t.Cleanup(func() { db.Drop(context.Background()) })

	const hostA, hostB = "a.example.com", "b.example.com"

	mustCreate(t, y, "Tenant", datatype.DataMap{"name": "Tenant A", "domain": hostA})
	mustCreate(t, y, "Tenant", datatype.DataMap{"name": "Tenant B", "domain": hostB})

	create := func(host string, model string, data datatype.DataMap) string {
		t.Helper()

		record, ok := y.ModelQuery(model).SetRequest(newHostRequest(t, y, host), &Response{}).Create(data).(*datatype.DataMap)
		if !ok || record == nil {
			t.Fatalf("create %s on %s failed", model, host)
		}

		return syncRecordId(*record)
	}

	a1 := create(hostA, "Outlet", datatype.DataMap{"name": "A1"})
	create(hostA, "Outlet", datatype.DataMap{"name": "A2"})
	b1 := create(hostB, "Outlet", datatype.DataMap{"name": "B1"})

	orderA := create(hostA, "Order", datatype.DataMap{"code": "ORD-A", "amount": 10, "outletId": a1})
	create(hostA, "Order", datatype.DataMap{"code": "ORD-A2", "amount": 5, "outletId": a1})
	create(hostB, "Order", datatype.DataMap{"code": "ORD-B", "amount": 7, "outletId": b1})
	create(hostA, "Vault", datatype.DataMap{"name": "Hidden"})

	// run executes a query as a request that came in on host.
	run := func(host string, query string) map[string]interface{} {
		t.Helper()

		req := newHostRequest(t, y, host)
		result := y.ExecuteGraphQL(query, nil, &RequestContext{App: y, Request: req, Client: req.Client()})
		if len(result.Errors) > 0 {
			t.Fatalf("%s on %s: %v", query, host, result.Errors)
		}

		var data map[string]interface{}
		encoded, _ := json.Marshal(result.Data)
		json.Unmarshal(encoded, &data)

		return data
	}

	t.Run("chart labels stay in the caller's tenant", func(t *testing.T) {
		labels := func(host string, args string) []string {
			t.Helper()

			data := run(host, `{ orderSummary { graph(type: PIE, dimension: outletId`+args+`) { labels } } }`)

			list := []string{}
			for _, label := range helper.ToList[interface{}](helper.GetValueOf(data, "orderSummary.graph.labels")) {
				list = append(list, helper.ToString(label))
			}
			sort.Strings(list)

			return list
		}

		if got := labels(hostA, ""); !reflect.DeepEqual(got, []string{"A1", "A2"}) {
			t.Errorf("tenant A's chart is labelled %v, want its own outlets [A1 A2]", got)
		}
		if got := labels(hostB, ""); !reflect.DeepEqual(got, []string{"B1"}) {
			t.Errorf("tenant B's chart is labelled %v, want its own outlet [B1]", got)
		}

		// Asking for the other tenant's outlet by name finds nothing.
		if got := labels(hostA, `, dimensionBreakdownWhere: {outlet: {name: {equalTo: "B1"}}}`); helper.Contains(got, "B1") {
			t.Errorf("tenant A's chart, filtered to the other tenant's outlet, is labelled %v", got)
		}
		if got := labels(hostA, `, dimensionBreakdownWhere: {outlet: {name: {equalTo: "A2"}}}`); !reflect.DeepEqual(got, []string{"A2"}) {
			t.Errorf("tenant A's chart, filtered to its outlet A2, is labelled %v, want [A2]", got)
		}
	})

	t.Run("a plain id inside a logical clause", func(t *testing.T) {
		codes := func(where datatype.DataMap) []string {
			list := []string{}
			for _, record := range *y.ModelQuery("Order").Find(where) {
				list = append(list, helper.GetValueOfString(record, "code"))
			}
			sort.Strings(list)

			return list
		}

		for name, where := range map[string]datatype.DataMap{
			"AND": {"AND": []interface{}{datatype.DataMap{"outletId": a1}}},
			"OR":  {"OR": []interface{}{datatype.DataMap{"outletId": a1}}},
		} {
			if got := codes(where); !reflect.DeepEqual(got, []string{"ORD-A", "ORD-A2"}) {
				t.Errorf("orders with the outlet's id as a plain value inside %s: %v, want [ORD-A ORD-A2]", name, got)
			}
		}

		if got := codes(datatype.DataMap{"AND": []interface{}{datatype.DataMap{"id": orderA}}}); !reflect.DeepEqual(got, []string{"ORD-A"}) {
			t.Errorf("orders with id as a plain value inside AND: %v, want [ORD-A]", got)
		}
		if got := codes(datatype.DataMap{"AND": []interface{}{datatype.DataMap{"outletId": []interface{}{a1}}}}); len(got) != 0 {
			t.Errorf("a list on a single-id field matched %v: a list is compared as a list, as at the top level", got)
		}

		// A value that isn't an ObjectID is left as it is.
		if got := codes(datatype.DataMap{"AND": []interface{}{datatype.DataMap{"code": "ORD-B"}}}); !reflect.DeepEqual(got, []string{"ORD-B"}) {
			t.Errorf("orders by code inside AND: %v, want [ORD-B]", got)
		}
		if got := codes(datatype.DataMap{"AND": []interface{}{datatype.DataMap{"outletId": "not-an-id"}}}); len(got) != 0 {
			t.Errorf("orders with a value that is no id: %v, want none", got)
		}
	})

	t.Run("a refused page is an empty page", func(t *testing.T) {
		y.BeforeFind("Vault", nil, nil, func(rc *RequestContext, qc *QueryContext) (interface{}, error) {
			return false, errors.New("not for you")
		})

		data := run(hostA, `{ vaultPaginate(limit: 5, page: 2) { total perPage currentPage lastPage data { name } } }`)

		page := helper.ToMap[interface{}](helper.GetValueOf(data, "vaultPaginate"))
		if page == nil {
			t.Fatalf("a refused page came back as %v", data)
		}
		if total := helper.ToInt(page["total"]); total != 0 {
			t.Errorf("a refused page counts %d records", total)
		}
		if rows := helper.ToList[interface{}](page["data"]); len(rows) != 0 {
			t.Errorf("a refused page holds %v", rows)
		}
		if helper.ToInt(page["perPage"]) != 5 || helper.ToInt(page["currentPage"]) != 2 {
			t.Errorf("a refused page is %v, want the page asked for (5 a page, page 2)", page)
		}
	})

	// Last: the trigger stays on the model.
	t.Run("a trigger adds a condition with AndFilter", func(t *testing.T) {
		y.BeforeFind("Order", nil, nil, func(rc *RequestContext, qc *QueryContext) (interface{}, error) {
			return qc.AndFilter(datatype.DataMap{"code": datatype.DataMap{"equalTo": "ORD-A"}}), nil
		})

		codes := func(where datatype.DataMap) []string {
			list := []string{}
			for _, record := range *y.ModelQuery("Order").Find(where) {
				list = append(list, helper.GetValueOfString(record, "code"))
			}
			sort.Strings(list)

			return list
		}

		if got := codes(nil); !reflect.DeepEqual(got, []string{"ORD-A"}) {
			t.Errorf("every order, narrowed by the trigger: %v, want [ORD-A]", got)
		}

		// The caller's filter on the same field is kept, not replaced: asking
		// for another order finds nothing, not the trigger's.
		if got := codes(datatype.DataMap{"code": "ORD-A2"}); len(got) != 0 {
			t.Errorf("another order by code: %v, want none", got)
		}

		// So is the caller's own AND.
		if got := codes(datatype.DataMap{"AND": []interface{}{datatype.DataMap{"amount": 10}}}); !reflect.DeepEqual(got, []string{"ORD-A"}) {
			t.Errorf("orders of 10 inside the caller's AND: %v, want [ORD-A]", got)
		}
		if got := codes(datatype.DataMap{"AND": []interface{}{datatype.DataMap{"amount": 5}}}); len(got) != 0 {
			t.Errorf("orders of 5 inside the caller's AND: %v, want none", got)
		}
	})
}
