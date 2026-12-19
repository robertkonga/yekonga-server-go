package yekonga

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	mainConfig "github.com/robertkonga/yekonga-server-go/v3/config"
	"github.com/robertkonga/yekonga-server-go/v3/datatype"
	"github.com/robertkonga/yekonga-server-go/v3/helper"
	"github.com/robertkonga/yekonga-server-go/v3/plugins/mongo-driver/bson"
)

func TestMatchPermissionCode(t *testing.T) {
	tests := []struct {
		pattern, code string
		want          bool
	}{
		{"events:event:view", "events:event:view", true},
		{"events:event:view", "events:event:update", false},
		{"events:*:view", "events:ticket:view", true},
		{"events:*:view", "events:ticket:update", false},
		{"events:event:*", "events:event:delete", true},
		{"*:*:view", "promo:client:view", true},
		// A "*" is one segment, not the rest of the code.
		{"events:*", "events:event:view", false},
		{"*", "events:event:view", false},
	}

	for _, test := range tests {
		if got := matchPermissionCode(test.pattern, test.code); got != test.want {
			t.Errorf("matchPermissionCode(%q, %q) = %v, want %v", test.pattern, test.code, got, test.want)
		}
	}
}

func TestUserPermissions(t *testing.T) {
	permissions := newUserPermissions()
	permissions.AddCode("events:event:view")
	permissions.AddCode("events:*:report")
	permissions.AddCode("  ")
	permissions.AddEntry("events", "e1", PermissionUpdate)
	permissions.AddEntry("Event", "e2")
	permissions.AddEntry("Event", "")
	permissions.seal()

	if !permissions.Has("events:event:view") || permissions.Has("events:event:update") {
		t.Error("a code allows its own action only")
	}
	if !permissions.Has("events:ticket:report") {
		t.Error("a code with a * segment should match any model")
	}
	if permissions.All {
		t.Error("nothing here makes the user an administrator")
	}

	// However the model was written, it's the one model.
	if got := permissions.Entries["Event"]; len(got) != 2 {
		t.Fatalf("grants on Event: %v, want e1 and e2", got)
	}
	if !permissions.EntryAllows("Event", "e1", PermissionUpdate) || !permissions.EntryAllows("event", "e1", PermissionView) {
		t.Error("an update grant lets the record be changed and seen")
	}
	if permissions.EntryAllows("Event", "e1", PermissionDelete) {
		t.Error("an update grant doesn't let the record be deleted")
	}
	if !permissions.EntryAllows("Event", "e2", PermissionView) || permissions.EntryAllows("Event", "e2", PermissionUpdate) {
		t.Error("a grant without actions is to view")
	}
	if permissions.EntryAllows("Event", "e3", PermissionView) {
		t.Error("no grant, no access")
	}

	// A copy is the caller's own.
	copied := permissions.copy()
	copied.AddCode("events:event:delete")
	copied.AddEntry("Event", "e1", PermissionDelete)
	if permissions.Has("events:event:delete") || permissions.EntryAllows("Event", "e1", PermissionDelete) {
		t.Error("a change to a copy reached the original")
	}

	all := newUserPermissions()
	all.AddCode(accessAllPermission)
	all.seal()
	if !all.All || !all.Has("anything:at:all") || !all.EntryAllows("Event", "e9", PermissionDelete) {
		t.Error("access:all is every permission")
	}

	var none *UserPermissions
	if none.Has("events:event:view") || none.EntryAllows("Event", "e1", PermissionView) {
		t.Error("no permissions allow nothing")
	}
}

func TestEntryGrantActions(t *testing.T) {
	tests := []struct {
		actions        []string
		action         string
		entry, related bool
	}{
		{[]string{"view"}, PermissionView, true, true},
		{[]string{"view"}, PermissionUpdate, false, false},
		{[]string{"view"}, PermissionCreate, false, false},
		{[]string{"update"}, PermissionView, true, true},
		{[]string{"update"}, PermissionUpdate, true, true},
		// What belongs to the record is part of it: updating it includes
		// adding to it and removing from it.
		{[]string{"update"}, PermissionCreate, false, true},
		{[]string{"update"}, PermissionDelete, false, true},
		// Deleting the record is its own grant, and says nothing about its parts.
		{[]string{"delete"}, PermissionDelete, true, false},
		{[]string{"delete"}, PermissionView, true, true},
		{[]string{"all"}, PermissionDelete, true, true},
		// A new record of the granted model is never made under a grant.
		{[]string{"all"}, PermissionCreate, false, true},
		{nil, PermissionView, false, false},
	}

	for _, test := range tests {
		if got := entryAllows(test.actions, test.action); got != test.entry {
			t.Errorf("entryAllows(%v, %s) = %v, want %v", test.actions, test.action, got, test.entry)
		}
		if got := relatedAllows(test.actions, test.action); got != test.related {
			t.Errorf("relatedAllows(%v, %s) = %v, want %v", test.actions, test.action, got, test.related)
		}
	}
}

// permissionTestSchema: an event has tickets and orders, a ticket has scans,
// an order has items; a venue belongs to nothing.
var permissionTestSchema = DatabaseStructure{
	"events": {
		"tenantId": {Kind: "ID", ForeignKey: CollectionFieldConfigForeignKey{Model: "Tenant", Key: "id"}},
		"userId":   {Kind: "ID", ForeignKey: CollectionFieldConfigForeignKey{Model: "User", Key: "id"}},
		"name":     {Kind: "String"},
	},
	"tickets": {
		"tenantId": {Kind: "ID", ForeignKey: CollectionFieldConfigForeignKey{Model: "Tenant", Key: "id"}},
		"eventId":  {Kind: "ID", ForeignKey: CollectionFieldConfigForeignKey{Model: "Event", Key: "id"}},
		"name":     {Kind: "String"},
		"code":     {Kind: "String"},
	},
	"ticket_scans": {
		"tenantId": {Kind: "ID", ForeignKey: CollectionFieldConfigForeignKey{Model: "Tenant", Key: "id"}},
		"ticketId": {Kind: "ID", ForeignKey: CollectionFieldConfigForeignKey{Model: "Ticket", Key: "id"}},
		"name":     {Kind: "String"},
	},
	"orders": {
		"tenantId": {Kind: "ID", ForeignKey: CollectionFieldConfigForeignKey{Model: "Tenant", Key: "id"}},
		"eventId":  {Kind: "ID", ForeignKey: CollectionFieldConfigForeignKey{Model: "Event", Key: "id"}},
		"name":     {Kind: "String"},
	},
	"order_items": {
		"tenantId": {Kind: "ID", ForeignKey: CollectionFieldConfigForeignKey{Model: "Tenant", Key: "id"}},
		"orderId":  {Kind: "ID", ForeignKey: CollectionFieldConfigForeignKey{Model: "Order", Key: "id"}},
		"ticketId": {Kind: "ID", ForeignKey: CollectionFieldConfigForeignKey{Model: "Ticket", Key: "id"}},
		"name":     {Kind: "String"},
	},
	"venues": {
		"tenantId": {Kind: "ID", ForeignKey: CollectionFieldConfigForeignKey{Model: "Tenant", Key: "id"}},
		"name":     {Kind: "String"},
	},
}

func pathNames(paths []entryPath) []string {
	names := []string{}
	for _, path := range paths {
		fields := []string{}
		for _, hop := range path.hops {
			fields = append(fields, hop.field)
		}
		names = append(names, strings.Join(fields, ">")+" -> "+path.root)
	}

	return names
}

func TestEntryPaths(t *testing.T) {
	cfg := mainConfig.YekongaConfig{IsAuthorizationServer: true, HasTenant: true}
	y := newTestCacheServer(cfg)
	y.models = NewSystemModels(&cfg, NewDatabaseStructure(permissionTestSchema, &cfg, false))

	tests := []struct {
		model string
		depth int
		want  []string
	}{
		// Not its tenant, and not the user who made it.
		{"Event", 2, []string{}},
		{"Venue", 2, []string{}},
		{"Ticket", 2, []string{"eventId -> Event"}},
		{"TicketScan", 1, []string{"ticketId -> Ticket"}},
		{"TicketScan", 2, []string{"ticketId -> Ticket", "ticketId>eventId -> Event"}},
		// The event is two foreign keys away either way; both ways count.
		{"OrderItem", 2, []string{"orderId -> Order", "ticketId -> Ticket", "orderId>eventId -> Event", "ticketId>eventId -> Event"}},
	}

	for _, test := range tests {
		if got := pathNames(y.buildEntryPaths(y.models[test.model], test.depth)); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s within %d: %v, want %v", test.model, test.depth, got, test.want)
		}
	}

	// Worked out once, with the config's depth (2 by default).
	first := y.entryPathsOf(y.models["TicketScan"])
	if len(first) != 2 || len(y.entryPathsOf(y.models["TicketScan"])) != 2 {
		t.Errorf("entryPathsOf(TicketScan) = %v, want the two paths", pathNames(first))
	}
}

func TestPermitDecision(t *testing.T) {
	scoped := permitDecision{scope: []entryScopeItem{
		{field: "_id", ids: []string{"e1"}, set: map[string]bool{"e1": true}},
		{field: "eventId", ids: []string{"e1"}, set: map[string]bool{"e1": true}},
	}}

	if !scoped.allowsRecord(datatype.DataMap{"_id": "e1"}) || !scoped.allowsRecord(datatype.DataMap{"id": "e1"}) {
		t.Error("the granted record is covered, whichever key holds its id")
	}
	if !scoped.allowsRecord(datatype.DataMap{"_id": "t1", "eventId": "e1"}) || scoped.allowsRecord(datatype.DataMap{"_id": "t2", "eventId": "e2"}) {
		t.Error("a record is covered when it belongs to the granted one, and only then")
	}
	if !scoped.allowsNew(datatype.DataMap{"eventId": "e1"}) || scoped.allowsNew(datatype.DataMap{"eventId": "e2"}) || scoped.allowsNew(datatype.DataMap{"name": "loose"}) {
		t.Error("a new record has to belong to the granted one")
	}
	if scoped.allowsNew(datatype.DataMap{"_id": "e1"}) {
		t.Error("a grant on a record doesn't let it be made")
	}
	if !scoped.allowsChange(datatype.DataMap{"name": "renamed"}) || !scoped.allowsChange(datatype.DataMap{"eventId": "e1"}) || scoped.allowsChange(datatype.DataMap{"eventId": "e2"}) {
		t.Error("a change can't hand the record to something outside the grants")
	}

	everything := permitDecision{}
	if everything.scoped() || !everything.allowsRecord(datatype.DataMap{}) || !everything.allowsNew(datatype.DataMap{}) || !everything.allowsChange(datatype.DataMap{"eventId": "e2"}) {
		t.Error("a decision without a scope allows every record")
	}

	refused := permitDecision{err: os.ErrPermission}
	if refused.allowsRecord(datatype.DataMap{"_id": "e1"}) || refused.allowsNew(datatype.DataMap{}) || refused.allowsChange(datatype.DataMap{}) {
		t.Error("a refusal allows nothing")
	}
}

// asUser makes req a request from userId with an access token for tenantId
// and profileId that carries codes.
func asUser(req *Request, userId string, tenantId string, profileId string, codes ...string) *Request {
	req.SetContext(string(UserInfoPayloadKey), datatype.DataMap{"id": userId, "profileId": profileId, "permissions": codes})
	req.SetContext(string(TokenPayloadKey), TokenPayload{UserId: userId, TenantId: tenantId, ProfileId: profileId, ModuleName: "events", Permissions: codes})

	return req
}

func permissionsOn(y *YekongaData, req *Request) (*UserPermissions, bool) {
	return y.requestPermissions(&RequestContext{App: y, Request: req})
}

// A server that isn't the authorization server has the codes in the access
// token to go by.
func TestPermissionsFromTheToken(t *testing.T) {
	var cfg mainConfig.YekongaConfig
	cfg.MasterKey = "master"
	cfg.Permissions.AuthActions = []string{"events:venue:view"}
	cfg.Permissions.GuestActions = []string{"events:event:view"}

	y := newTestCacheServer(cfg)
	request := func() *Request { return &Request{App: y} }

	t.Run("a signed-in user", func(t *testing.T) {
		permissions, trusted := permissionsOn(y, asUser(request(), "u1", "t1", "p1", "events:ticket:update"))

		if trusted || permissions.All {
			t.Fatal("a user with one code is neither trusted nor an administrator")
		}
		if !permissions.Has("events:ticket:update") || !permissions.Has("events:venue:view") {
			t.Error("the user has the token's codes and the ones every signed-in user has")
		}
		if permissions.Has("events:event:view") {
			t.Error("the guests' codes aren't the signed-in users'")
		}
	})

	t.Run("a guest", func(t *testing.T) {
		permissions, trusted := permissionsOn(y, request())

		if trusted || !permissions.Has("events:event:view") || permissions.Has("events:venue:view") {
			t.Error("a guest has the guests' codes and no others")
		}
	})

	t.Run("access:all in the token", func(t *testing.T) {
		if permissions, _ := permissionsOn(y, asUser(request(), "u2", "t1", "p1", accessAllPermission)); !permissions.All {
			t.Error("access:all makes the user an administrator")
		}
	})

	t.Run("a newer token of the same user", func(t *testing.T) {
		// Cached under its own key: the first token's codes aren't served
		// for it.
		if permissions, _ := permissionsOn(y, asUser(request(), "u1", "t1", "p1", "events:ticket:delete")); !permissions.Has("events:ticket:delete") || permissions.Has("events:ticket:update") {
			t.Error("a token with other codes got the first token's permissions")
		}
	})

	t.Run("nothing to check", func(t *testing.T) {
		if _, trusted := y.requestPermissions(nil); !trusted {
			t.Error("code running without a request is trusted")
		}

		withKey := request()
		withKey.SetContext(string(MasterKey), "master")
		if _, trusted := permissionsOn(y, withKey); !trusted {
			t.Error("a request with the master key is trusted")
		}

		wrongKey := request()
		wrongKey.SetContext(string(MasterKey), "guess")
		if _, trusted := permissionsOn(y, wrongKey); trusted {
			t.Error("a wrong master key is not")
		}

		admin := request()
		admin.SetContext(string(TokenPayloadKey), TokenPayload{UserId: "u9", AdminId: "u9"})
		if _, trusted := permissionsOn(y, admin); !trusted {
			t.Error("a system administrator is trusted")
		}
	})

	t.Run("on the request", func(t *testing.T) {
		req := asUser(request(), "u3", "t1", "p1", "events:ticket:update")

		if !req.Can("events:ticket:update") || req.Can("events:ticket:delete") {
			t.Error("Can should answer from the user's codes")
		}

		own := req.Permissions()
		own.AddCode("events:ticket:delete")
		if req.Can("events:ticket:delete") {
			t.Error("a change to Permissions() reached the cached permissions")
		}

		withKey := request()
		withKey.SetContext(string(MasterKey), "master")
		if !withKey.Can("anything") || withKey.Permissions() != nil {
			t.Error("a request with the master key can do anything, and has no permissions of its own")
		}
	})
}

func TestPermissionResolverAndCache(t *testing.T) {
	y := newTestCacheServer(mainConfig.YekongaConfig{})
	calls := 0

	y.PermissionResolver(func(rc *RequestContext, permissions *UserPermissions) {
		calls++
		permissions.AddEntry("Event", "e1", PermissionUpdate)
	}, "event_managers")

	req := asUser(&Request{App: y}, "u1", "t1", "p1")

	for i := 0; i < 3; i++ {
		if permissions, _ := permissionsOn(y, req); !permissions.EntryAllows("Event", "e1", PermissionUpdate) {
			t.Fatal("the resolver's grant is missing")
		}
	}
	if calls != 1 {
		t.Errorf("the resolver ran %d times for one user, want once (then cached)", calls)
	}

	// A write to anything else leaves the cache alone.
	y.invalidateCaches("Venue")
	permissionsOn(y, req)
	if calls != 1 {
		t.Error("a write to an unrelated model dropped the cached permissions")
	}

	for _, model := range []string{"EventManager", authUserPermissionModelName, authGroupModelName, authGroupPermissionModelName,
		authPermissionModelName, authEntryPermissionModelName, tenantModelName, tenantUserModelName} {
		before := calls
		y.invalidateCaches(model)
		permissionsOn(y, req)

		if calls != before+1 {
			t.Errorf("a write to %s should drop the cached permissions", model)
		}
	}

	var disabled mainConfig.YekongaConfig
	disabled.Cache.PermissionSeconds = -1
	if off := newTestCacheServer(disabled); off.permissionCache != nil || off.permissionCodeCache != nil {
		t.Error("permissionSeconds < 0 should disable the permission caches")
	}
	if y.permissionCache.ttl != defaultPermissionCacheTTL {
		t.Error("permissionSeconds = 0 should use the default TTL")
	}
}

// newPermissionTestServer is an authorization server with tenants and
// permission checks on, over permissionTestSchema.
func newPermissionTestServer(t *testing.T, port string, dbName string) *YekongaData {
	t.Helper()

	var cfg mainConfig.YekongaConfig
	cfg.AppName = dbName
	cfg.Domain = "platform.example.com"
	cfg.MasterKey = "master"
	cfg.HasTenant = true
	cfg.HasTenantProfile = true
	cfg.IsAuthorizationServer = true
	cfg.Permissions.Enforce = true
	cfg.Permissions.ModuleName = "events"
	cfg.Database.Kind = mainConfig.DBTypeMongodb
	cfg.Database.Host = "127.0.0.1"
	cfg.Database.Port = port
	cfg.Database.DatabaseName = dbName

	y := ServerConfig(cfg, permissionTestSchema)

	db := y.dbConnect.mongodbClient.Database(dbName)
	db.Drop(context.Background())
	t.Cleanup(func() { db.Drop(context.Background()) })

	return y
}

// The checks, against real records.
//
//	YEKONGA_TEST_MONGO_PORT=27999 go test -run TestPermissionChecks ./yekonga/
func TestPermissionChecks(t *testing.T) {
	port := os.Getenv("YEKONGA_TEST_MONGO_PORT")
	if port == "" {
		t.Skip("set YEKONGA_TEST_MONGO_PORT to run against a throwaway MongoDB server")
	}

	t.Setenv("HOME", t.TempDir())

	y := newPermissionTestServer(t, port, "yekonga_permission_test")

	newId := func() string { return bson.NewObjectID().Hex() }
	owner, viewer, editor, grouped, manager, watcher, stranger := newId(), newId(), newId(), newId(), newId(), newId(), newId()

	agency := mustCreate(t, y, "Tenant", datatype.DataMap{"name": "Agency", "domain": "agency.example.com", "userId": owner})
	other := mustCreate(t, y, "Tenant", datatype.DataMap{"name": "Other", "domain": "other.example.com"})
	brandA := mustCreate(t, y, "Profile", datatype.DataMap{"tenantId": agency, "name": "Brand A"})
	brandB := mustCreate(t, y, "Profile", datatype.DataMap{"tenantId": agency, "name": "Brand B"})

	record := func(model string, data datatype.DataMap) string {
		data["tenantId"] = agency
		return mustCreate(t, y, model, data)
	}

	gala := record("Event", datatype.DataMap{"name": "Gala"})
	expo := record("Event", datatype.DataMap{"name": "Expo"})
	galaTicket := record("Ticket", datatype.DataMap{"name": "Gala VIP", "eventId": gala, "code": "g1"})
	expoTicket := record("Ticket", datatype.DataMap{"name": "Expo VIP", "eventId": expo, "code": "x1"})
	record("TicketScan", datatype.DataMap{"name": "Gala scan", "ticketId": galaTicket})
	expoScan := record("TicketScan", datatype.DataMap{"name": "Expo scan", "ticketId": expoTicket})
	record("Venue", datatype.DataMap{"name": "Hall"})

	give := func(userId string, data datatype.DataMap) {
		data["tenantId"] = agency
		data["userId"] = userId
		data["moduleName"] = "events"
		mustCreate(t, y, authUserPermissionModelName, data)
	}

	// viewer: one code, on every profile. editor: one code, on Brand A only.
	// grouped: no code of their own, but in a group that has one.
	give(viewer, datatype.DataMap{"code": "events:event:view"})
	give(editor, datatype.DataMap{"code": "events:event:update", "profileId": brandA})

	venueView := mustCreate(t, y, authPermissionModelName, datatype.DataMap{"moduleName": "events", "group": "venue", "code": "events:venue:view"})
	ushers := mustCreate(t, y, authGroupModelName, datatype.DataMap{"tenantId": agency, "moduleName": "events", "name": "Ushers"})
	mustCreate(t, y, authGroupPermissionModelName, datatype.DataMap{"tenantId": agency, "authGroupId": ushers, "authPermissionId": venueView})
	give(grouped, datatype.DataMap{"authGroupId": ushers})

	// manager may update the gala; watcher may look at it.
	if err := y.GrantEntry(agency, "", manager, "Event", gala, []string{PermissionUpdate}); err != nil {
		t.Fatal(err)
	}
	if err := y.GrantEntry(agency, "", watcher, "events", gala, nil); err != nil {
		t.Fatal(err)
	}

	request := func(userId string, profileId string) *Request {
		req := newHostRequest(t, y, "agency.example.com")
		if userId != "" {
			asUser(req, userId, agency, profileId)
		}
		return req
	}
	// as is a query the user's client asked for.
	as := func(userId string, model string) *DataModelQuery {
		return y.ModelQuery(model).SetRequest(request(userId, brandA), &Response{}).Authorize()
	}
	same := func(got []string, want ...string) bool {
		return reflect.DeepEqual(got, append([]string{}, want...))
	}
	refused := func(outcome interface{}) bool {
		err, ok := outcome.(error)
		return ok && err != nil && strings.HasPrefix(err.Error(), "Permission denied")
	}
	nameOf := func(model string, id string) string {
		return helper.GetValueOfString(find(y, model, id), "name")
	}

	t.Run("the server's own queries aren't checked", func(t *testing.T) {
		query := y.ModelQuery("Event").SetRequest(request(stranger, brandA), &Response{})

		if got := names(query.Find(nil)); !same(got, "Expo", "Gala") {
			t.Errorf("a query without Authorize sees %v, want every event", got)
		}
	})

	t.Run("a code allows its action on every record", func(t *testing.T) {
		if got := names(as(viewer, "Event").Find(nil)); !same(got, "Expo", "Gala") {
			t.Errorf("events:event:view sees %v, want every event", got)
		}
		if got := as(viewer, "Event").Count(nil); got != 2 {
			t.Errorf("events:event:view counts %d events, want 2", got)
		}

		if outcome := as(viewer, "Event").Create(datatype.DataMap{"name": "Made by a viewer"}); !refused(outcome) {
			t.Errorf("create with only the view code: %v, want a refusal", outcome)
		}
		if outcome := as(viewer, "Event").Update(datatype.DataMap{"name": "hacked"}, datatype.DataMap{"_id": gala}); !refused(outcome) {
			t.Errorf("update with only the view code: %v, want a refusal", outcome)
		}
		if outcome := as(viewer, "Event").Delete(datatype.DataMap{"_id": gala}); !refused(outcome) {
			t.Errorf("delete with only the view code: %v, want a refusal", outcome)
		}
		if nameOf("Event", gala) != "Gala" {
			t.Error("a refused write changed the record")
		}

		// The code is for events: tickets are another model.
		query := as(viewer, "Ticket")
		if got := names(query.Find(nil)); len(got) != 0 {
			t.Errorf("events:event:view read tickets %v", got)
		}
		if reason := query.VetoReason(); reason == nil || reason.Error() != "Permission denied: events:ticket:view" {
			t.Errorf("the refusal's reason: %v, want the missing code", reason)
		}
	})

	t.Run("someone with nothing", func(t *testing.T) {
		if got := names(as(stranger, "Event").Find(nil)); len(got) != 0 {
			t.Errorf("a user without permissions read %v", got)
		}
		if got := names(as("", "Event").Find(nil)); len(got) != 0 {
			t.Errorf("a guest read %v", got)
		}
		if got := as(stranger, "Event").FindOne(datatype.DataMap{"_id": gala}); helper.IsNotEmpty(got) {
			t.Error("a user without permissions read an event by id")
		}
	})

	t.Run("a permission on one profile", func(t *testing.T) {
		onProfile := func(profileId string) *DataModelQuery {
			return y.ModelQuery("Event").SetRequest(request(editor, profileId), &Response{}).Authorize()
		}

		if outcome := onProfile(brandB).Update(datatype.DataMap{"name": "Gala B"}, datatype.DataMap{"_id": gala}); !refused(outcome) {
			t.Errorf("update on the other profile: %v, want a refusal", outcome)
		}
		if outcome := onProfile(brandA).Update(datatype.DataMap{"name": "Gala A"}, datatype.DataMap{"_id": gala}); refused(outcome) || nameOf("Event", gala) != "Gala A" {
			t.Errorf("update on the profile the permission is for: %v, event now %q", outcome, nameOf("Event", gala))
		}

		y.ModelQuery("Event").Update(datatype.DataMap{"name": "Gala"}, datatype.DataMap{"_id": gala})

		if got := y.GetUserPermissionFor(agency, brandA, editor, "events"); !same(got, "events:event:update") {
			t.Errorf("codes on Brand A: %v", got)
		}
		if got := y.GetUserPermissionFor(agency, brandB, editor, "events"); len(got) != 0 {
			t.Errorf("codes on Brand B: %v, want none", got)
		}
		// Asked without a profile, as before profiles: all of them.
		if got := y.GetUserPermission(agency, editor, "events"); !same(got, "events:event:update") {
			t.Errorf("codes on any profile: %v", got)
		}
	})

	t.Run("a group's permissions", func(t *testing.T) {
		if got := names(as(grouped, "Venue").Find(nil)); !same(got, "Hall") {
			t.Errorf("a member of the group sees venues %v, want [Hall]", got)
		}
		if got := names(as(grouped, "Event").Find(nil)); len(got) != 0 {
			t.Errorf("the group has no code for events, but its member read %v", got)
		}
	})

	t.Run("the tenant's owner, the master key and system administrators", func(t *testing.T) {
		if got := names(as(owner, "Ticket").Find(nil)); !same(got, "Expo VIP", "Gala VIP") {
			t.Errorf("the tenant's owner sees %v, want every ticket", got)
		}

		withKey := request("", "")
		withKey.SetContext(string(MasterKey), "master")
		if got := names(y.ModelQuery("Ticket").SetRequest(withKey, &Response{}).Authorize().Find(nil)); !same(got, "Expo VIP", "Gala VIP") {
			t.Errorf("the master key sees %v, want every ticket", got)
		}

		admin := request(stranger, brandA)
		admin.SetContext(string(TokenPayloadKey), TokenPayload{UserId: stranger, AdminId: stranger, TenantId: agency})
		if got := names(y.ModelQuery("Ticket").SetRequest(admin, &Response{}).Authorize().Find(nil)); !same(got, "Expo VIP", "Gala VIP") {
			t.Errorf("a system administrator sees %v, want every ticket", got)
		}
	})

	t.Run("a grant on one record", func(t *testing.T) {
		if got := names(as(manager, "Event").Find(nil)); !same(got, "Gala") {
			t.Errorf("the gala's manager sees events %v, want [Gala]", got)
		}
		if got := as(manager, "Event").FindOne(datatype.DataMap{"_id": expo}); helper.IsNotEmpty(got) {
			t.Error("the gala's manager read the expo by id")
		}
		if got := as(manager, "Event").Count(nil); got != 1 {
			t.Errorf("the gala's manager counts %d events, want 1", got)
		}

		as(manager, "Event").Update(datatype.DataMap{"name": "Gala Night"}, datatype.DataMap{"_id": gala})
		as(manager, "Event").Update(datatype.DataMap{"name": "hacked"}, datatype.DataMap{"_id": expo})
		as(manager, "Event").UpdateMany(datatype.DataMap{"name": "Gala"}, nil)
		if nameOf("Event", gala) != "Gala" || nameOf("Event", expo) != "Expo" {
			t.Errorf("after the manager's updates: %q and %q, want only the gala changed (and back)", nameOf("Event", gala), nameOf("Event", expo))
		}

		if outcome := as(manager, "Event").Create(datatype.DataMap{"name": "Another"}); !refused(outcome) {
			t.Errorf("making an event under a grant on one: %v, want a refusal", outcome)
		}
		// The grant is to update, not to delete.
		if outcome := as(manager, "Event").Delete(datatype.DataMap{"_id": gala}); !refused(outcome) || nameOf("Event", gala) != "Gala" {
			t.Errorf("deleting the gala with an update grant: %v", outcome)
		}
	})

	t.Run("what belongs to the granted record", func(t *testing.T) {
		if got := names(as(manager, "Ticket").Find(nil)); !same(got, "Gala VIP") {
			t.Errorf("the gala's manager sees tickets %v, want the gala's", got)
		}
		// Two foreign keys away.
		if got := names(as(manager, "TicketScan").Find(nil)); !same(got, "Gala scan") {
			t.Errorf("the gala's manager sees scans %v, want the gala's", got)
		}
		// Belongs to no event.
		if got := names(as(manager, "Venue").Find(nil)); len(got) != 0 {
			t.Errorf("the gala's manager read venues %v", got)
		}

		// Asking for the other event's doesn't get them, however it's asked.
		for name, where := range map[string]datatype.DataMap{
			"by its event": {"eventId": expo},
			"by id":        {"_id": expoTicket},
			"with an OR":   {"OR": []datatype.DataMap{{"eventId": expo}, {"name": "Expo VIP"}}},
			"with an in":   {"eventId": datatype.DataMap{"in": []string{expo, gala}}, "name": "Expo VIP"},
		} {
			if got := names(as(manager, "Ticket").Find(where)); len(got) != 0 {
				t.Errorf("the gala's manager read %v %s", got, name)
			}
		}

		created, ok := as(manager, "Ticket").Create(datatype.DataMap{"name": "Gala Standard", "eventId": gala, "code": "g2"}).(*datatype.DataMap)
		if !ok || created == nil {
			t.Fatal("the gala's manager couldn't add a ticket to the gala")
		}
		added := syncRecordId(*created)

		if outcome := as(manager, "Ticket").Create(datatype.DataMap{"name": "Planted", "eventId": expo}); !refused(outcome) {
			t.Errorf("adding a ticket to the other event: %v, want a refusal", outcome)
		}
		if outcome := as(manager, "Ticket").Create(datatype.DataMap{"name": "Loose"}); !refused(outcome) {
			t.Errorf("adding a ticket to no event: %v, want a refusal", outcome)
		}

		as(manager, "Ticket").Update(datatype.DataMap{"name": "Gala Regular"}, datatype.DataMap{"_id": added})
		as(manager, "Ticket").Update(datatype.DataMap{"name": "hacked"}, datatype.DataMap{"_id": expoTicket})
		if nameOf("Ticket", added) != "Gala Regular" || nameOf("Ticket", expoTicket) != "Expo VIP" {
			t.Errorf("after the manager's updates: %q and %q", nameOf("Ticket", added), nameOf("Ticket", expoTicket))
		}

		if outcome := as(manager, "Ticket").Update(datatype.DataMap{"eventId": expo}, datatype.DataMap{"_id": added}); !refused(outcome) {
			t.Errorf("moving a ticket to the other event: %v, want a refusal", outcome)
		}
		if got := idString((*find(y, "Ticket", added))["eventId"]); got != gala {
			t.Errorf("the ticket is now in event %s, want still the gala", got)
		}

		if outcome := as(manager, "TicketScan").Create(datatype.DataMap{"name": "Door 2", "ticketId": galaTicket}); refused(outcome) {
			t.Errorf("adding a scan to a gala ticket: %v", outcome)
		}
		if outcome := as(manager, "TicketScan").Create(datatype.DataMap{"name": "Planted", "ticketId": expoTicket}); !refused(outcome) {
			t.Errorf("adding a scan to the other event's ticket: %v, want a refusal", outcome)
		}

		as(manager, "TicketScan").Delete(datatype.DataMap{"_id": expoScan})
		as(manager, "Ticket").Delete(datatype.DataMap{"_id": expoTicket})
		as(manager, "Ticket").Delete(datatype.DataMap{"_id": added})
		if find(y, "TicketScan", expoScan) == nil || find(y, "Ticket", expoTicket) == nil {
			t.Error("the gala's manager deleted the other event's records")
		}
		if find(y, "Ticket", added) != nil {
			t.Error("the gala's manager couldn't remove a ticket from the gala")
		}
	})

	t.Run("an import under a grant", func(t *testing.T) {
		// A new ticket for the gala, and a change to one of its own.
		outcome := as(manager, "Ticket").Import([]interface{}{
			datatype.DataMap{"code": "g3", "name": "Gala Imported", "eventId": gala},
			datatype.DataMap{"code": "g1", "name": "Gala VIP+", "eventId": gala},
		}, []string{"code"})
		if refused(outcome) || nameOf("Ticket", galaTicket) != "Gala VIP+" {
			t.Errorf("an import into the gala: %v, its ticket now %q", outcome, nameOf("Ticket", galaTicket))
		}

		// "x1" is the other event's ticket: the row would take it over.
		outcome = as(manager, "Ticket").Import([]interface{}{
			datatype.DataMap{"code": "x1", "name": "Taken over", "eventId": gala},
		}, []string{"code"})
		if !refused(outcome) || nameOf("Ticket", expoTicket) != "Expo VIP" {
			t.Errorf("an import over the other event's ticket: %v, that ticket now %q", outcome, nameOf("Ticket", expoTicket))
		}

		outcome = as(manager, "Ticket").Import([]interface{}{
			datatype.DataMap{"code": "x9", "name": "Planted", "eventId": expo},
		}, []string{"code"})
		if !refused(outcome) {
			t.Errorf("an import into the other event: %v, want a refusal", outcome)
		}

		// With only the view code there's nothing an import could do.
		if outcome := as(viewer, "Event").Import([]interface{}{datatype.DataMap{"name": "Imported"}}, nil); !refused(outcome) {
			t.Errorf("an import with only the view code: %v, want a refusal", outcome)
		}

		y.ModelQuery("Ticket").Update(datatype.DataMap{"name": "Gala VIP"}, datatype.DataMap{"_id": galaTicket})
		y.ModelQuery("Ticket").Delete(datatype.DataMap{"code": "g3"})
	})

	t.Run("a grant to view", func(t *testing.T) {
		if got := names(as(watcher, "Ticket").Find(nil)); !same(got, "Gala VIP") {
			t.Errorf("a viewer of the gala sees tickets %v, want the gala's", got)
		}
		if outcome := as(watcher, "Ticket").Create(datatype.DataMap{"name": "Planted", "eventId": gala}); !refused(outcome) {
			t.Errorf("adding a ticket with a view grant: %v, want a refusal", outcome)
		}
		if outcome := as(watcher, "Ticket").Update(datatype.DataMap{"name": "hacked"}, datatype.DataMap{"_id": galaTicket}); !refused(outcome) {
			t.Errorf("changing a ticket with a view grant: %v, want a refusal", outcome)
		}
		if outcome := as(watcher, "Event").Update(datatype.DataMap{"name": "hacked"}, datatype.DataMap{"_id": gala}); !refused(outcome) {
			t.Errorf("changing the gala with a view grant: %v, want a refusal", outcome)
		}
	})

	t.Run("the generated GraphQL API", func(t *testing.T) {
		y.graphqlBuild.initialize()

		run := func(userId string, query string) string {
			req := request(userId, brandA)
			result := executeGraphql(graphqlExecution{
				Schema:        &y.graphqlBuild.Schema,
				Cache:         y.graphqlBuild.documentCache,
				RequestString: query,
				RootObject:    map[string]interface{}{},
				Context:       &RequestContext{App: y, Request: req, Client: req.Client(), Auth: req.Auth(), TokenPayload: req.TokenPayload()},
				Parent:        context.Background(),
			})
			if len(result.Errors) > 0 {
				t.Fatalf("%s: %v", query, result.Errors)
			}

			out, _ := json.Marshal(result.Data)
			return string(out)
		}

		list := `{ events { name tickets { name } } tickets { name } venues { name } }`

		if got := run(manager, list); !strings.Contains(got, `"Gala VIP"`) || strings.Contains(got, `Expo`) || strings.Contains(got, `"Hall"`) {
			t.Errorf("the gala's manager got %s, want the gala and its tickets only", got)
		}
		if got := run(owner, list); !strings.Contains(got, `"Expo VIP"`) || !strings.Contains(got, `"Hall"`) {
			t.Errorf("the tenant's owner got %s, want everything", got)
		}
		if got := run(stranger, list); strings.Contains(got, `Gala`) || strings.Contains(got, `"Hall"`) {
			t.Errorf("a user without permissions got %s, want nothing", got)
		}
		// The viewer's code is for events; the tickets under them are refused.
		if got := run(viewer, list); !strings.Contains(got, `"Expo"`) || strings.Contains(got, `VIP`) {
			t.Errorf("events:event:view got %s, want events without tickets", got)
		}

		planted := run(manager, `mutation { createTicket(input: {name: "Planted", eventId: "`+expo+`"}) { status message } }`)
		if !strings.Contains(planted, `"status":false`) || !strings.Contains(planted, `Permission denied`) {
			t.Errorf("creating a ticket in the other event: %s, want it refused with the reason", planted)
		}

		made := run(manager, `mutation { createTicket(input: {name: "Gala Late", eventId: "`+gala+`", code: "g4"}) { status message } }`)
		if !strings.Contains(made, `"status":true`) {
			t.Errorf("creating a ticket in the gala: %s", made)
		}

		// A refused event gets no tickets made under it either.
		nested := run(manager, `mutation { createEvent(input: {name: "Mine", tickets: [{name: "Orphan"}]}) { status message } }`)
		if !strings.Contains(nested, `"status":false`) {
			t.Errorf("creating an event with a grant on another: %s, want it refused", nested)
		}
		if got := y.ModelQuery("Ticket").Count(datatype.DataMap{"name": "Orphan"}); got != 0 {
			t.Errorf("%d tickets were made for an event that was refused", got)
		}

		hacked := run(manager, `mutation { updateTicket(where: {id: {equalTo: "`+expoTicket+`"}}, input: {name: "hacked"}) { status } }`)
		if !strings.Contains(hacked, `"status":false`) || nameOf("Ticket", expoTicket) != "Expo VIP" {
			t.Errorf("updating the other event's ticket: %s, the ticket now %q", hacked, nameOf("Ticket", expoTicket))
		}

		gone := run(manager, `mutation { deleteTicket(where: {eventId: {equalTo: "`+expo+`"}}) { status } }`)
		if !strings.Contains(gone, `"status":false`) || find(y, "Ticket", expoTicket) == nil {
			t.Errorf("deleting the other event's tickets: %s", gone)
		}
	})

	t.Run("grants are the tenant administrators' to give", func(t *testing.T) {
		grant := datatype.DataMap{"userId": manager, "model": "Event", "entryId": expo, "actions": []string{"update"}}

		if outcome := as(manager, authEntryPermissionModelName).Create(grant); !refused(outcome) {
			t.Errorf("a manager granting themselves the other event: %v, want a refusal", outcome)
		}
		if got := names(as(manager, "Event").Find(nil)); !same(got, "Gala") {
			t.Errorf("the manager now sees %v", got)
		}

		// Everyone sees their own grants; the owner sees them all.
		own := as(manager, authEntryPermissionModelName).Find(nil)
		if own == nil || len(*own) != 1 || idString((*own)[0]["userId"]) != manager {
			t.Errorf("the manager sees grants %v, want their own one", own)
		}
		if all := as(owner, authEntryPermissionModelName).Find(nil); all == nil || len(*all) != 2 {
			t.Errorf("the owner sees grants %v, want both", all)
		}
		if got := as("", authEntryPermissionModelName).Find(nil); got != nil && len(*got) != 0 {
			t.Errorf("a guest sees grants %v", got)
		}
	})

	t.Run("changes apply at once", func(t *testing.T) {
		// Served from the cache until something changes...
		if got := names(as(manager, "Event").Find(nil)); !same(got, "Gala") {
			t.Fatalf("the manager sees %v", got)
		}

		// ... then a grant, a new code and a revocation each drop it.
		if err := y.GrantEntry(agency, "", manager, "Event", expo, []string{PermissionView}); err != nil {
			t.Fatal(err)
		}
		if got := names(as(manager, "Event").Find(nil)); !same(got, "Expo", "Gala") {
			t.Errorf("after a grant on the expo the manager sees %v", got)
		}

		if err := y.RevokeEntry(agency, "", manager, "Event", expo); err != nil {
			t.Fatal(err)
		}
		if got := names(as(manager, "Event").Find(nil)); !same(got, "Gala") {
			t.Errorf("after revoking the expo the manager sees %v", got)
		}

		give(stranger, datatype.DataMap{"code": "events:venue:view"})
		if got := names(as(stranger, "Venue").Find(nil)); !same(got, "Hall") {
			t.Errorf("after being given the code, the user sees venues %v", got)
		}

		// A grant in another tenant, or on another profile, isn't one here.
		if err := y.GrantEntry(other, "", stranger, "Event", expo, []string{PermissionUpdate}); err != nil {
			t.Fatal(err)
		}
		if err := y.GrantEntry(agency, brandB, stranger, "Event", gala, []string{PermissionUpdate}); err != nil {
			t.Fatal(err)
		}
		if got := names(as(stranger, "Event").Find(nil)); len(got) != 0 {
			t.Errorf("a grant in another tenant or on another profile let the user read %v", got)
		}
	})

	t.Run("an app's own grants", func(t *testing.T) {
		y.PermissionResolver(func(rc *RequestContext, permissions *UserPermissions) {
			if rc.Request.Auth() != nil && rc.Request.Auth().ID == stranger {
				permissions.AddEntry("Event", expo, PermissionUpdate)
			}
		})

		if got := names(as(stranger, "Ticket").Find(nil)); !same(got, "Expo VIP") {
			t.Errorf("with the resolver's grant on the expo the user sees tickets %v", got)
		}
		if got := names(as(manager, "Ticket").Find(nil)); strings.Contains(strings.Join(got, ","), "Expo") {
			t.Errorf("the resolver's grant was for someone else, but the manager sees %v", got)
		}
	})

	t.Run("not enforced", func(t *testing.T) {
		y.Config.Permissions.Enforce = false
		defer func() { y.Config.Permissions.Enforce = true }()

		if got := names(as(viewer, "Ticket").Find(nil)); len(got) < 2 {
			t.Errorf("with permissions.enforce off a client sees tickets %v, want all of them", got)
		}
		// The grants stay guarded all the same.
		if outcome := as(viewer, authEntryPermissionModelName).Create(datatype.DataMap{"userId": viewer, "model": "Event", "entryId": expo}); !refused(outcome) {
			t.Errorf("a user granting themselves a record with enforcement off: %v, want a refusal", outcome)
		}
	})
}
