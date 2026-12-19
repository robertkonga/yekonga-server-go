package yekonga

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strings"
	"time"

	"github.com/robertkonga/yekonga-server-go/v3/config"
	"github.com/robertkonga/yekonga-server-go/v3/datatype"
	"github.com/robertkonga/yekonga-server-go/v3/helper"
	"github.com/robertkonga/yekonga-server-go/v3/helper/logger"
)

// Permission checks on model actions (Config.Permissions.Enforce).
//
// A client's request for a model action (through the generated GraphQL, the
// REST API or the socket) is checked against the caller's permissions in the
// request's tenant and on the session's profile, before the action runs.
// Queries the server's own code makes aren't checked, unless it asks for it
// with Authorize.
//
// A permission is a code, "<module>:<group>:<action>": the service's module
// name, the model (its singular variable name, "fieldOfficer") and "view",
// "create", "update" or "delete". Someone who holds the code for an action
// can do it to every record their tenant and profile let them see.
//
// Someone who doesn't can still be granted single records (an event, a
// project, an order): see AuthEntryPermission and entryScope. Such a grant
// also reaches the records of other models that belong to that one.
//
// What a user may do is resolved once and kept in permissionCache.

const (
	authPermissionModelName      = "AuthPermission"
	authUserPermissionModelName  = "AuthUserPermission"
	authGroupModelName           = "AuthGroup"
	authGroupPermissionModelName = "AuthGroupPermission"
	authEntryPermissionModelName = "AuthEntryPermission"

	// The actions of a permission code, and of a grant on a record.
	PermissionView   = "view"
	PermissionCreate = "create"
	PermissionUpdate = "update"
	PermissionDelete = "delete"

	// accessAllPermission is the code of someone who may do anything in the
	// tenant. accessModuleName is the module of the codes that say which
	// services a user can open; every service reads them.
	accessAllPermission = "access:all"
	accessModuleName    = "access"

	defaultPermissionCacheTTL  = 10 * time.Second
	permissionCacheMaxEntries  = 50000
	defaultRelationDepth       = 2
	defaultRelationLookupLimit = 5000
)

// permissionDeniedLog: a client without a permission asks again on every page
// load; one line per model, action and reason is enough.
var permissionDeniedLog = newOnceLogger(1000)

// UserPermissions is what one user may do in one tenant, on one profile.
//
// The value a PermissionResolver gets is its own to add to. Anywhere else it
// is a copy, or shared and read-only.
type UserPermissions struct {
	// All: the user may do anything in the tenant (its owner, one of its
	// administrators, or a holder of "access:all").
	All bool
	// Codes are the permission codes the user holds.
	Codes map[string]bool
	// Entries are the single records the user was granted: model name ->
	// record id -> actions.
	Entries map[string]map[string][]string

	// patterns are the codes with a "*" segment.
	patterns []string
}

func newUserPermissions() *UserPermissions {
	return &UserPermissions{
		Codes:   map[string]bool{},
		Entries: map[string]map[string][]string{},
	}
}

// AddCode gives the user a permission code. A segment may be "*".
func (p *UserPermissions) AddCode(code string) {
	code = strings.TrimSpace(code)
	if code == "" {
		return
	}

	if p.Codes == nil {
		p.Codes = map[string]bool{}
	}

	p.Codes[code] = true
}

// AddEntry grants the user actions on one record of model. Without actions
// the grant is to view it. See GrantEntry for what a grant allows.
func (p *UserPermissions) AddEntry(model string, entryId string, actions ...string) {
	model = permissionModelName(model)
	if model == "" || emptyId(entryId) {
		return
	}

	if len(actions) == 0 {
		actions = []string{PermissionView}
	}

	if p.Entries == nil {
		p.Entries = map[string]map[string][]string{}
	}

	if p.Entries[model] == nil {
		p.Entries[model] = map[string][]string{}
	}

	for _, action := range actions {
		if action = strings.TrimSpace(action); action != "" && !helper.Contains(p.Entries[model][entryId], action) {
			p.Entries[model][entryId] = append(p.Entries[model][entryId], action)
		}
	}
}

// Has reports whether the user holds code.
func (p *UserPermissions) Has(code string) bool {
	if p == nil {
		return false
	}

	if p.All || p.Codes[code] {
		return true
	}

	for _, pattern := range p.patterns {
		if matchPermissionCode(pattern, code) {
			return true
		}
	}

	return false
}

// EntryAllows reports whether the user's grant on one record of model allows
// action on that record.
func (p *UserPermissions) EntryAllows(model string, entryId string, action string) bool {
	if p == nil {
		return false
	}

	if p.All {
		return true
	}

	return entryAllows(p.Entries[permissionModelName(model)][entryId], action)
}

// tokenPermissions is the list of permission codes an access token carries.
// Someone holding "access:all" (a tenant's owner gets every code of the
// module besides) carries only that: it already allows everything wherever a
// token is checked, and the whole list (370 codes for events) made the token
// about 15 KB. Browsers drop a cookie over 4 KB, and nginx refuses the
// response (502, "upstream sent too big header"). The client still gets the
// whole list with the signed-in user (/me, login).
func tokenPermissions(codes []string) []string {
	for _, code := range codes {
		if code == accessAllPermission {
			return []string{accessAllPermission}
		}
	}

	return codes
}

// seal is called once the permissions are complete.
func (p *UserPermissions) seal() {
	p.patterns = p.patterns[:0]

	for code := range p.Codes {
		if strings.Contains(code, "*") {
			p.patterns = append(p.patterns, code)
		}
	}

	sort.Strings(p.patterns)

	if p.Codes[accessAllPermission] {
		p.All = true
	}
}

func (p *UserPermissions) copy() *UserPermissions {
	if p == nil {
		return nil
	}

	out := newUserPermissions()
	out.All = p.All
	out.patterns = append(out.patterns, p.patterns...)

	for code := range p.Codes {
		out.Codes[code] = true
	}

	for model, entries := range p.Entries {
		out.Entries[model] = make(map[string][]string, len(entries))
		for id, actions := range entries {
			out.Entries[model][id] = append([]string{}, actions...)
		}
	}

	return out
}

// entryIds returns, sorted, the records of model whose grant passes allows.
func (p *UserPermissions) entryIds(model string, allows func(actions []string) bool) []string {
	entries := p.Entries[model]
	if len(entries) == 0 {
		return nil
	}

	ids := make([]string, 0, len(entries))
	for id, actions := range entries {
		if allows(actions) {
			ids = append(ids, id)
		}
	}

	sort.Strings(ids)

	return ids
}

// matchPermissionCode reports whether code is pattern, segment by segment,
// where a "*" segment of pattern is any segment.
func matchPermissionCode(pattern string, code string) bool {
	if pattern == code {
		return true
	}

	want, got := strings.Split(pattern, ":"), strings.Split(code, ":")
	if len(want) != len(got) {
		return false
	}

	for i := range want {
		if want[i] != "*" && want[i] != got[i] {
			return false
		}
	}

	return true
}

// permissionModelName is the name of the model a grant names, however it was
// written ("Event", "events").
func permissionModelName(model string) string {
	model = strings.TrimSpace(model)
	if model == "" {
		return ""
	}

	return helper.ToCamelCase(helper.Singularize(model))
}

func hasAnyAction(actions []string) bool {
	return len(actions) > 0
}

func hasEveryAction(actions []string) bool {
	return helper.Contains(actions, "all") || helper.Contains(actions, "*")
}

// entryAllows: what a grant allows on the record it names. Any grant lets the
// record be seen; a new record is never made under a grant.
func entryAllows(actions []string, action string) bool {
	switch action {
	case PermissionView:
		return hasAnyAction(actions)
	case PermissionCreate:
		return false
	}

	return hasEveryAction(actions) || helper.Contains(actions, action)
}

// relatedAllows: what a grant allows on the records of other models that
// belong to the record it names. They are part of it: whoever may update an
// order may add, change and remove its lines. Deleting the order itself is
// the one thing "delete" adds.
func relatedAllows(actions []string, action string) bool {
	if action == PermissionView {
		return hasAnyAction(actions)
	}

	return hasEveryAction(actions) || helper.Contains(actions, PermissionUpdate)
}

// PermissionResolverFunc adds to a user's permissions from the app's own
// records: codes (AddCode), single records (AddEntry) or All.
//
// The result is cached for the user in that tenant and on that profile, so
// it may depend on nothing else about the request.
type PermissionResolverFunc func(rc *RequestContext, permissions *UserPermissions)

// PermissionResolver registers fn to add to every user's permissions when
// they are resolved. sourceModels are the models fn reads: a write to one of
// them drops the cached permissions.
func (y *YekongaData) PermissionResolver(fn PermissionResolverFunc, sourceModels ...string) {
	if fn == nil {
		return
	}

	y.mut.Lock()
	y.permissionResolvers = append(y.permissionResolvers, fn)

	if y.permissionSourceModels == nil {
		y.permissionSourceModels = map[string]bool{}
	}

	for _, model := range sourceModels {
		y.permissionSourceModels[permissionModelName(model)] = true
	}
	y.mut.Unlock()

	y.ClearPermissionCache()
}

// ClearPermissionCache drops every user's cached permissions. Writes through
// the framework to the records they are built from do it already; call it
// after changing something else a PermissionResolver reads.
func (y *YekongaData) ClearPermissionCache() {
	y.permissionCache.clear()
	y.permissionCodeCache.clear()
}

func (y *YekongaData) isPermissionSource(modelName string) bool {
	y.mut.RLock()
	defer y.mut.RUnlock()

	return y.permissionSourceModels[modelName]
}

// permissionSubject is whose permissions a request runs with.
type permissionSubject struct {
	tenantId  string
	profileId string
	userId    string
	module    string
	// tokenCodes are the codes in the access token. The authorization server
	// reads the user's from its own records instead.
	tokenCodes []string
}

func (s permissionSubject) cacheKey() string {
	key := s.tenantId + "|" + s.profileId + "|" + s.userId + "|" + s.module

	if len(s.tokenCodes) > 0 {
		// Two tokens of one user can carry different codes (one issued before
		// a change): each is resolved on its own.
		hash := fnv.New64a()
		for _, code := range s.tokenCodes {
			hash.Write([]byte(code))
			hash.Write([]byte{0})
		}

		key += fmt.Sprintf("|%x", hash.Sum64())
	}

	return key
}

// readsPermissionRecords reports whether this server has the users'
// permission records, rather than only the codes in their tokens.
func (y *YekongaData) readsPermissionRecords() bool {
	if y.Config == nil || !y.Config.IsAuthorizationServer {
		return false
	}

	_, ok := y.models[authUserPermissionModelName]

	return ok
}

// permissionModule is the first segment of this service's permission codes.
func (y *YekongaData) permissionModule(req *Request) string {
	if y.Config != nil && y.Config.Permissions.ModuleName != "" {
		return y.Config.Permissions.ModuleName
	}

	if req != nil {
		if payload := req.TokenPayload(); payload != nil {
			return payload.ModuleName
		}
	}

	return ""
}

// permissionSubjectOf works out whose permissions req runs with. trusted
// means there is nothing to check: code running without a request, a request
// with the master key, or a system administrator's.
func (y *YekongaData) permissionSubjectOf(req *Request) (subject permissionSubject, trusted bool) {
	if req == nil {
		return subject, true
	}

	// MasterKeyMiddleware refuses a wrong key over HTTP; checked again here
	// for requests that don't go through it.
	if key := helper.ToString(req.GetContext(string(MasterKey))); key != "" && y.Config != nil && key == y.Config.MasterKey {
		return subject, true
	}

	payload := req.TokenPayload()
	if payload != nil && payload.AdminId != "" {
		return subject, true
	}

	if payload != nil {
		subject.tenantId = idString(payload.TenantId)
		subject.profileId = payload.ProfileId
	}

	if emptyId(subject.tenantId) {
		subject.tenantId = idString(req.TenantId())
	}

	if emptyId(subject.tenantId) {
		subject.tenantId = ""
	}

	// The session's profile; on a profile's own domain that is always the
	// host's. A request without a session is on the host's.
	if emptyId(subject.profileId) {
		subject.profileId = req.ProfileId()
	}

	if auth := req.Auth(); auth != nil {
		subject.userId = auth.ID
		if subject.userId == "" {
			subject.userId = auth.UserId
		}

		if emptyId(subject.profileId) {
			subject.profileId = auth.ProfileID
		}

		if !y.readsPermissionRecords() {
			subject.tokenCodes = auth.Permissions
		}
	}

	if emptyId(subject.userId) {
		subject.userId = ""
	}

	if emptyId(subject.profileId) {
		subject.profileId = ""
	}

	subject.module = y.permissionModule(req)

	return subject, false
}

// requestPermissions returns the permissions req runs with, shared and
// read-only. trusted means there is nothing to check (see
// permissionSubjectOf); the permissions are then nil.
func (y *YekongaData) requestPermissions(rc *RequestContext) (permissions *UserPermissions, trusted bool) {
	if rc == nil || rc.Request == nil {
		return nil, true
	}

	subject, trusted := y.permissionSubjectOf(rc.Request)
	if trusted {
		return nil, true
	}

	key := subject.cacheKey()
	if cached, ok := y.permissionCache.get(key); ok {
		return cached, false
	}

	permissions = y.resolvePermissions(rc, subject)
	y.permissionCache.set(key, permissions)

	return permissions, false
}

// resolvePermissions builds a user's permissions from, in order: the codes
// the config gives everyone, the user's own codes, whether they administer
// the tenant, the records they were granted, and the app's resolvers.
func (y *YekongaData) resolvePermissions(rc *RequestContext, subject permissionSubject) *UserPermissions {
	permissions := newUserPermissions()

	if subject.userId == "" {
		for _, code := range y.Config.Permissions.GuestActions {
			permissions.AddCode(code)
		}
	} else {
		for _, code := range y.Config.Permissions.AuthActions {
			permissions.AddCode(code)
		}

		codes := subject.tokenCodes
		if y.readsPermissionRecords() {
			codes = y.permissionCodes(subject.tenantId, subject.profileId, subject.userId, subject.module, false)
		}

		for _, code := range codes {
			permissions.AddCode(code)
		}

		if y.isTenantAdmin(subject.tenantId, subject.userId) {
			permissions.All = true
		}

		y.addEntryGrants(permissions, subject)
	}

	y.mut.RLock()
	resolvers := append([]PermissionResolverFunc{}, y.permissionResolvers...)
	y.mut.RUnlock()

	// Run without the lock: resolvers query the database.
	for _, resolve := range resolvers {
		resolve(rc, permissions)
	}

	permissions.seal()

	return permissions
}

// permissionCodes returns the codes userId holds in tenantId for moduleName
// (and the "access" codes): every code there is for the tenant's owner, else
// the user's AuthUserPermission records and the codes of the groups those
// records put the user in.
//
// A record without a profile counts on every profile of the tenant; one with
// a profile only on that profile. anyProfile counts them all, for callers
// that don't know the session's profile.
//
// The result is cached and shared: don't change it.
func (y *YekongaData) permissionCodes(tenantId string, profileId string, userId string, moduleName string, anyProfile bool) []string {
	codes := []string{}

	if moduleName == "" || emptyId(userId) {
		return codes
	}

	if _, ok := y.models[authUserPermissionModelName]; !ok {
		return codes
	}

	key := tenantId + "|" + profileId + "|" + userId + "|" + moduleName
	if anyProfile {
		key += "|*"
	}

	if cached, ok := y.permissionCodeCache.get(key); ok {
		return cached
	}

	modules := datatype.DataMap{"in": []string{accessModuleName, moduleName}}
	seen := map[string]bool{}
	add := func(code string) {
		if code != "" && !seen[code] {
			seen[code] = true
			codes = append(codes, code)
		}
	}

	owner := false
	if _, ok := y.models[tenantModelName]; ok && !emptyId(tenantId) {
		owner = y.ModelQuery(tenantModelName).SkipTenant().SkipBeforeCommit().Exist(datatype.DataMap{
			"_id":    tenantId,
			"userId": userId,
		})
	}

	if _, ok := y.models[authPermissionModelName]; ok && owner {
		rows := y.ModelQuery(authPermissionModelName).SkipTenant().SkipBeforeCommit().Find(datatype.DataMap{"moduleName": modules})
		if rows != nil {
			for _, row := range *rows {
				add(helper.GetValueOfString(row, "code"))
			}
		}
	} else if !owner {
		rows := y.ModelQuery(authUserPermissionModelName).SkipTenant().SkipBeforeCommit().Find(datatype.DataMap{
			TenantIDKey:  tenantId,
			"userId":     userId,
			"moduleName": modules,
		})

		groupIds := []string{}
		if rows != nil {
			for _, row := range *rows {
				if rowProfile := idString(row[ProfileIDKey]); !anyProfile && !emptyId(rowProfile) && rowProfile != profileId {
					continue
				}

				code := helper.GetValueOfString(row, "code")
				add(code)

				// A record with a group and no code puts the user in the
				// group; one with both is a single code picked from it.
				if groupId := idString(row["authGroupId"]); code == "" && !emptyId(groupId) && !helper.Contains(groupIds, groupId) {
					groupIds = append(groupIds, groupId)
				}
			}
		}

		for _, code := range y.groupPermissionCodes(groupIds, modules) {
			add(code)
		}
	}

	y.permissionCodeCache.set(key, codes)

	return codes
}

// groupPermissionCodes returns the codes of the permissions in groupIds.
func (y *YekongaData) groupPermissionCodes(groupIds []string, modules datatype.DataMap) []string {
	codes := []string{}

	if len(groupIds) == 0 {
		return codes
	}

	if _, ok := y.models[authGroupPermissionModelName]; !ok {
		return codes
	}

	if _, ok := y.models[authPermissionModelName]; !ok {
		return codes
	}

	links := y.ModelQuery(authGroupPermissionModelName).SkipTenant().SkipBeforeCommit().Find(datatype.DataMap{
		"authGroupId": datatype.DataMap{"in": groupIds},
	})
	if links == nil {
		return codes
	}

	permissionIds := []string{}
	for _, link := range *links {
		if id := idString(link["authPermissionId"]); !emptyId(id) && !helper.Contains(permissionIds, id) {
			permissionIds = append(permissionIds, id)
		}
	}

	if len(permissionIds) == 0 {
		return codes
	}

	rows := y.ModelQuery(authPermissionModelName).SkipTenant().SkipBeforeCommit().Find(datatype.DataMap{
		"_id":        datatype.DataMap{"in": permissionIds},
		"moduleName": modules,
	})
	if rows == nil {
		return codes
	}

	for _, row := range *rows {
		if code := helper.GetValueOfString(row, "code"); code != "" {
			codes = append(codes, code)
		}
	}

	return codes
}

// addEntryGrants adds the single records the user was granted: their active
// AuthEntryPermission records of this tenant, for this profile or for none.
func (y *YekongaData) addEntryGrants(permissions *UserPermissions, subject permissionSubject) {
	if _, ok := y.models[authEntryPermissionModelName]; !ok {
		return
	}

	rows := y.ModelQuery(authEntryPermissionModelName).SkipTenant().SkipBeforeCommit().Find(datatype.DataMap{
		"userId": subject.userId,
		"status": "active",
	})
	if rows == nil {
		return
	}

	now := time.Now()

	for _, row := range *rows {
		if rowTenant := idString(row[TenantIDKey]); !emptyId(rowTenant) && rowTenant != subject.tenantId {
			continue
		}

		if rowProfile := idString(row[ProfileIDKey]); !emptyId(rowProfile) && rowProfile != subject.profileId {
			continue
		}

		if helper.IsNotEmpty(row["expiresAt"]) {
			if expiresAt := helper.GetValueOfDate(row, "expiresAt"); !expiresAt.IsZero() && expiresAt.Before(now) {
				continue
			}
		}

		permissions.AddEntry(helper.GetValueOfString(row, "model"), idString(row["entryId"]), stringList(row["actions"])...)
	}
}

// stringList reads a list of strings as it comes back from a database.
func stringList(value interface{}) []string {
	switch list := value.(type) {
	case nil:
		return nil
	case []string:
		return list
	case string:
		if list == "" {
			return nil
		}

		return []string{list}
	}

	if !helper.IsArray(value) {
		return nil
	}

	out := []string{}
	for _, item := range helper.ToList[interface{}](value) {
		if text, ok := item.(string); ok && text != "" {
			out = append(out, text)
		}
	}

	return out
}

// GetUserPermissionFor returns the permission codes userId holds in tenantId
// on profileId, for moduleName and the "access" module. See permissionCodes.
func (y *YekongaData) GetUserPermissionFor(tenantId interface{}, profileId string, userId string, moduleName string) []string {
	if emptyId(profileId) {
		profileId = ""
	}

	return append([]string{}, y.permissionCodes(idString(tenantId), profileId, userId, moduleName, false)...)
}

// GrantEntry lets userId act on one record of model, and on the records of
// other models that belong to it (see entryScope), without holding the
// model's permission codes. actions are "view", "update" and "delete"; with
// none the grant is to view.
//
//   - Any grant lets the record and what belongs to it be seen.
//   - "update" lets the record be changed, and what belongs to it be added,
//     changed and removed.
//   - "delete" lets the record itself be deleted.
//   - No grant lets a new record of model be made.
//
// profileId "" grants it on every profile of the tenant. Granting again
// replaces the actions.
func (y *YekongaData) GrantEntry(tenantId string, profileId string, userId string, model string, entryId string, actions []string) error {
	model = permissionModelName(model)

	if emptyId(userId) || model == "" || emptyId(entryId) {
		return fmt.Errorf("a grant needs a user, a model and a record")
	}

	if _, ok := y.models[authEntryPermissionModelName]; !ok {
		return fmt.Errorf("%s model is not available", authEntryPermissionModelName)
	}

	if len(actions) == 0 {
		actions = []string{PermissionView}
	}

	where := entryGrantFilter(tenantId, profileId, userId, model, entryId)
	data := datatype.DataMap{"actions": actions, "status": "active"}

	var outcome interface{}
	if y.ModelQuery(authEntryPermissionModelName).SkipTenant().SkipBeforeCommit().Exist(where) {
		outcome = y.ModelQuery(authEntryPermissionModelName).SkipTenant().SkipBeforeCommit().UpdateMany(data, where)
	} else {
		for key, value := range where {
			data[key] = value
		}

		outcome = y.ModelQuery(authEntryPermissionModelName).SkipTenant().SkipBeforeCommit().Create(data)
	}

	if err, ok := outcome.(error); ok && err != nil {
		return err
	}

	return nil
}

// RevokeEntry removes the grant GrantEntry made with the same arguments.
func (y *YekongaData) RevokeEntry(tenantId string, profileId string, userId string, model string, entryId string) error {
	if _, ok := y.models[authEntryPermissionModelName]; !ok {
		return fmt.Errorf("%s model is not available", authEntryPermissionModelName)
	}

	outcome := y.ModelQuery(authEntryPermissionModelName).SkipTenant().SkipBeforeCommit().
		Delete(entryGrantFilter(tenantId, profileId, userId, permissionModelName(model), entryId))

	if err, ok := outcome.(error); ok && err != nil {
		return err
	}

	return nil
}

func entryGrantFilter(tenantId string, profileId string, userId string, model string, entryId string) datatype.DataMap {
	where := datatype.DataMap{
		"userId":  userId,
		"model":   model,
		"entryId": entryId,
	}

	// An empty id is stored as none, and matched as none.
	where[TenantIDKey] = nil
	if !emptyId(tenantId) {
		where[TenantIDKey] = tenantId
	}

	where[ProfileIDKey] = nil
	if !emptyId(profileId) {
		where[ProfileIDKey] = profileId
	}

	return where
}

// permissions returns what the request of rc may do (see
// requestPermissions), worked out once for the context: a GraphQL request
// resolves many fields with one.
func (c *RequestContext) permissions() (permissions *UserPermissions, trusted bool) {
	if c == nil || c.Request == nil {
		return nil, true
	}

	c.mut.RLock()
	if c.permissionsLoaded {
		permissions, trusted = c.userPermissions, c.permissionsTrusted
		c.mut.RUnlock()

		return permissions, trusted
	}
	c.mut.RUnlock()

	app := c.App
	if app == nil {
		app = c.Request.App
	}

	if app == nil {
		return nil, true
	}

	permissions, trusted = app.requestPermissions(c)

	c.mut.Lock()
	c.userPermissions, c.permissionsTrusted, c.permissionsLoaded = permissions, trusted, true
	c.mut.Unlock()

	return permissions, trusted
}

// requestContext is a context for req, for the checks made from a request
// rather than from a query.
func (r *Request) requestContext() *RequestContext {
	return &RequestContext{
		Auth:         r.Auth(),
		App:          r.App,
		Client:       r.Client(),
		TokenPayload: r.TokenPayload(),
		Request:      r,
	}
}

// Permissions returns what the request's user may do in its tenant, on the
// session's profile. It is nil for a request that isn't checked at all: one
// with the master key, or a system administrator's. The value is the
// caller's own copy.
func (r *Request) Permissions() *UserPermissions {
	if r == nil || r.App == nil {
		return nil
	}

	permissions, trusted := r.App.requestPermissions(r.requestContext())
	if trusted {
		return nil
	}

	return permissions.copy()
}

// Can reports whether the request's user holds the permission code
// ("events:event:update"). It's for what the framework doesn't check by
// itself: custom actions, cloud functions and routes.
func (r *Request) Can(code string) bool {
	if r == nil || r.App == nil {
		return false
	}

	permissions, trusted := r.App.requestPermissions(r.requestContext())

	return trusted || permissions.Has(code)
}

// CanEntry reports whether the request's user may do action ("view",
// "update", "delete") to one record of model: by holding the model's
// permission code, or by a grant on that record.
func (r *Request) CanEntry(model string, entryId string, action string) bool {
	if r == nil || r.App == nil {
		return false
	}

	permissions, trusted := r.App.requestPermissions(r.requestContext())
	if trusted || permissions.All {
		return true
	}

	model = permissionModelName(model)

	if dataModel, ok := r.App.models[model]; ok {
		for _, code := range r.App.permissionCodesFor(r, dataModel, action) {
			if permissions.Has(code) {
				return true
			}
		}
	}

	return permissions.EntryAllows(model, entryId, action)
}

// permissionCodesFor returns the codes that allow action on model: the
// action's own, or the ones Config.Permissions.ActionCodes names for it.
func (y *YekongaData) permissionCodesFor(req *Request, model *DataModel, action string) []string {
	prefix := model.VariableSingle + ":"
	if module := y.permissionModule(req); module != "" {
		prefix = module + ":" + prefix
	}

	actions := y.Config.Permissions.ActionCodes[action]
	if len(actions) == 0 {
		actions = []string{action}
	}

	codes := make([]string, 0, len(actions))
	for _, name := range actions {
		codes = append(codes, prefix+name)
	}

	return codes
}

// Authorize has this query checked against the permissions of the request's
// user, as a client's own requests are (Config.Permissions.Enforce). Server
// code isn't checked without it.
func (m *DataModelQuery) Authorize() *DataModelQuery {
	m.authorize = true

	return m
}

// permitDecision is whether the request's user may do an action on a model.
type permitDecision struct {
	// err is why not; nil when allowed.
	err error
	// scope, when set, is all the user may do it to: the records they were
	// granted and what belongs to those. nil is every record.
	scope []entryScopeItem
}

// entryScopeItem is one way a record can be within a user's grants: its
// field holds one of ids.
type entryScopeItem struct {
	field string // "_id" for the granted records themselves
	ids   []string
	set   map[string]bool
}

func (d permitDecision) scoped() bool {
	return d.err == nil && d.scope != nil
}

// allowsRecord reports whether record is one the decision covers.
func (d permitDecision) allowsRecord(record datatype.DataMap) bool {
	if d.err != nil {
		return false
	}

	if d.scope == nil {
		return true
	}

	for _, item := range d.scope {
		value := record[item.field]
		if item.field == "_id" && value == nil {
			value = record["id"]
		}

		if item.set[idString(value)] {
			return true
		}
	}

	return false
}

// allowsNew reports whether record may be made: it has to belong to one of
// the granted records, and can't itself be one.
func (d permitDecision) allowsNew(record datatype.DataMap) bool {
	if d.err != nil {
		return false
	}

	if d.scope == nil {
		return true
	}

	for _, item := range d.scope {
		if item.field != "_id" && item.set[idString(record[item.field])] {
			return true
		}
	}

	return false
}

// allowsChange reports whether data may be written to a record the decision
// covers: it can't hand the record to something outside the grants.
func (d permitDecision) allowsChange(data datatype.DataMap) bool {
	if d.err != nil {
		return false
	}

	for _, item := range d.scope {
		if item.field == "_id" {
			continue
		}

		if value, moves := data[item.field]; moves && !item.set[idString(value)] {
			return false
		}
	}

	return true
}

// filter is the where that keeps a query within the decision's scope.
func (d permitDecision) filters() []datatype.DataMap {
	filters := make([]datatype.DataMap, 0, len(d.scope))
	for _, item := range d.scope {
		filters = append(filters, datatype.DataMap{item.field: datatype.DataMap{"in": objectIds(item.ids)}})
	}

	return filters
}

func objectIds(ids []string) []interface{} {
	out := make([]interface{}, 0, len(ids))
	for _, id := range ids {
		out = append(out, helper.ObjectID(id))
	}

	return out
}

// permissionChecked reports whether this query is one that is checked: a
// client's (or one that asked with Authorize), within a request.
func (m *DataModelQuery) permissionChecked() bool {
	return m.authorize && m.Model != nil && m.Model.App != nil &&
		m.RequestContext != nil && m.RequestContext.Request != nil
}

// decide works out whether the request's user may do action on this model,
// and to which records.
func (m *DataModelQuery) decide(action string) permitDecision {
	if !m.permissionChecked() {
		return permitDecision{}
	}

	app := m.Model.App

	if m.Model.Name == authEntryPermissionModelName {
		return m.decideEntryPermissionModel(action)
	}

	// The framework's own models keep the protection they have (the default
	// cloud functions, the apps' adminControl triggers).
	if !app.Config.Permissions.Enforce || isBuiltInCollection(m.Model.Collection) {
		return permitDecision{}
	}

	permissions, trusted := m.RequestContext.permissions()
	if trusted || permissions.All {
		return permitDecision{}
	}

	codes := app.permissionCodesFor(m.RequestContext.Request, m.Model, action)
	for _, code := range codes {
		if permissions.Has(code) {
			return permitDecision{}
		}
	}

	if scope := m.RequestContext.entryScope(m, permissions, action); len(scope) > 0 {
		return permitDecision{scope: scope}
	}

	return permitDecision{err: m.deny(codes[0])}
}

// decideEntryPermissionModel guards the grants themselves, whether or not
// permissions are enforced: only someone who may do anything in the tenant
// changes them, and everyone else sees their own.
func (m *DataModelQuery) decideEntryPermissionModel(action string) permitDecision {
	permissions, trusted := m.RequestContext.permissions()
	if trusted || permissions.All {
		return permitDecision{}
	}

	if action != PermissionView {
		return permitDecision{err: m.deny("only an administrator of the tenant grants access to single records")}
	}

	subject, _ := m.Model.App.permissionSubjectOf(m.RequestContext.Request)
	if subject.userId == "" {
		return permitDecision{err: m.deny("sign in to see your access to single records")}
	}

	return permitDecision{scope: []entryScopeItem{{
		field: "userId",
		ids:   []string{subject.userId},
		set:   map[string]bool{subject.userId: true},
	}}}
}

// deny records why the query was refused, for the client (VetoReason), and
// returns it.
func (m *DataModelQuery) deny(reason string) error {
	err := fmt.Errorf("Permission denied: %s", reason)
	m.vetoReason = err

	if permissionDeniedLog.first(m.Model.Name + "|" + reason) {
		logger.Warn("Permission denied", m.Model.Name, reason)
	}

	return err
}

// permit checks a read, an update or a delete, before it runs. A refusal is
// returned. An action allowed only on the user's granted records is narrowed
// to them by applyPermitScope, once the before-triggers have run.
//
// data is what an update writes.
func (m *DataModelQuery) permit(action string, data datatype.DataMap) error {
	m.permitScope = nil

	decision := m.decide(action)
	if decision.err != nil {
		return decision.err
	}

	if decision.scoped() {
		if action == PermissionUpdate && !decision.allowsChange(data) {
			return m.deny("the record can't be moved out of what you have access to")
		}

		m.permitScope = decision.filters()
	}

	return nil
}

// permitCreate checks the making of record.
func (m *DataModelQuery) permitCreate(record datatype.DataMap) error {
	decision := m.decide(PermissionCreate)
	if decision.err != nil {
		return decision.err
	}

	if !decision.allowsNew(record) {
		return m.deny("you can only add to the records you have access to")
	}

	return nil
}

// importPermit checks the rows of an import one by one: a row that makes a
// record needs "create", one that changes a record needs "update".
type importPermit struct {
	query          *DataModelQuery
	create, update *permitDecision
}

func (m *DataModelQuery) newImportPermit() *importPermit {
	return &importPermit{query: m}
}

func (p *importPermit) decision(action string) permitDecision {
	slot := &p.create
	if action == PermissionUpdate {
		slot = &p.update
	}

	if *slot == nil {
		decision := p.query.decide(action)
		*slot = &decision
	}

	return **slot
}

// refusedOutright reports the refusal of an import that could do nothing:
// its user may neither make nor change records of the model.
func (p *importPermit) refusedOutright() error {
	if !p.query.permissionChecked() {
		return nil
	}

	create, update := p.decision(PermissionCreate), p.decision(PermissionUpdate)
	if create.err != nil && update.err != nil {
		return create.err
	}

	return nil
}

func (p *importPermit) allowsNew(row datatype.DataMap) error {
	if !p.query.permissionChecked() {
		return nil
	}

	decision := p.decision(PermissionCreate)
	if decision.err != nil {
		return decision.err
	}

	if !decision.allowsNew(row) {
		return p.query.deny("you can only add to the records you have access to")
	}

	return nil
}

func (p *importPermit) allowsUpdate(existing datatype.DataMap, row datatype.DataMap) error {
	if !p.query.permissionChecked() {
		return nil
	}

	decision := p.decision(PermissionUpdate)
	if decision.err != nil {
		return decision.err
	}

	if !decision.allowsRecord(existing) {
		return p.query.deny("you can only change the records you have access to")
	}

	if !decision.allowsChange(row) {
		return p.query.deny("the record can't be moved out of what you have access to")
	}

	return nil
}

// applyPermitScope narrows the query to the records permit allowed it. It
// runs after the before-triggers, so that a where they return is narrowed
// too, and is added under AND so that it holds whatever else the where says.
func (m *DataModelQuery) applyPermitScope() {
	// The local store has neither AND nor OR.
	m.narrowToPermitScope(m.Model.DatabaseType == config.DBTypeLocal)
}

// applyFlatPermitScope is applyPermitScope for a query whose where is read
// field by field (Graph): the scope becomes a filter on one field.
func (m *DataModelQuery) applyFlatPermitScope() {
	m.narrowToPermitScope(true)
}

func (m *DataModelQuery) narrowToPermitScope(flat bool) {
	filters := m.permitScope
	if len(filters) == 0 {
		return
	}

	m.permitScope = nil

	if m.where == nil {
		m.where = make(datatype.DataMap)
	}

	if !flat {
		clause := filters[0]
		if len(filters) > 1 {
			clause = datatype.DataMap{"OR": filters}
		}

		list := []datatype.DataMap{}
		if existing, ok := m.where["AND"]; ok && helper.IsArray(existing) {
			list = append(list, helper.ToDataMapList(existing)...)
		}

		m.where["AND"] = append(list, clause)

		return
	}

	clause := filters[0]
	if len(filters) > 1 {
		// Several ways in, and no OR to say so: name the records instead.
		clause = datatype.DataMap{"_id": datatype.DataMap{"in": objectIds(m.scopeRecordIds(filters))}}
	}

	for field, value := range clause {
		// Kept next to what the where already asks of the field, so that
		// asking for a record outside the scope finds nothing.
		if existing, ok := m.where[field]; ok && existing != nil && !helper.IsMap(existing) {
			// A plain map: that is what Where merges into.
			m.where[field] = map[string]interface{}{string(FilterEqualTo): existing}
		}

		m.Where(field, value)
	}
}

// scopeRecordIds returns the ids of this model's records that match any of
// filters, up to the relation lookup limit.
func (m *DataModelQuery) scopeRecordIds(filters []datatype.DataMap) []string {
	ids := []string{}
	seen := map[string]bool{}
	limit := m.Model.App.relationLookupLimit()

	for _, filter := range filters {
		query := m.Model.Query().SkipBeforeCommit()
		query.RequestContext = m.RequestContext

		rows := query.Take(limit).Find(filter)
		if rows == nil {
			continue
		}

		for _, row := range *rows {
			if id := syncRecordId(row); id != "" && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}

	sort.Strings(ids)

	return ids
}

func (y *YekongaData) relationDepth() int {
	if depth := y.Config.Permissions.RelationDepth; depth > 0 {
		return depth
	}

	return defaultRelationDepth
}

func (y *YekongaData) relationLookupLimit() int {
	if limit := y.Config.Permissions.RelationLookupLimit; limit > 0 {
		return limit
	}

	return defaultRelationLookupLimit
}

// entryHop is one foreign key on the way from a record to the record it
// belongs to.
type entryHop struct {
	field string     // the field that holds the parent's id
	model *DataModel // the parent
}

// entryPath leads from a model to another it belongs to (root), over the
// foreign keys in hops: Ticket.eventId -> Event, or TicketScan.ticketId ->
// Ticket, Ticket.eventId -> Event.
type entryPath struct {
	root string
	hops []entryHop
}

// entryPathsOf returns the paths from model to the models its records belong
// to, as far as Config.Permissions.RelationDepth foreign keys away. They're
// worked out from the schema once per model.
func (y *YekongaData) entryPathsOf(model *DataModel) []entryPath {
	y.entryPathsMu.RLock()
	paths, ok := y.entryPaths[model.Name]
	y.entryPathsMu.RUnlock()

	if ok {
		return paths
	}

	paths = y.buildEntryPaths(model, y.relationDepth())

	y.entryPathsMu.Lock()
	if y.entryPaths == nil {
		y.entryPaths = map[string][]entryPath{}
	}
	y.entryPaths[model.Name] = paths
	y.entryPathsMu.Unlock()

	return paths
}

// buildEntryPaths walks the foreign keys of model outwards, depth of them at
// most. Only the app's own models are followed: every record points at its
// tenant and its user, and those aren't what a grant is about. A model
// reached over a shorter path isn't reached again over a longer one.
func (y *YekongaData) buildEntryPaths(model *DataModel, depth int) []entryPath {
	type partial struct {
		model *DataModel
		hops  []entryHop
	}

	paths := []entryPath{}
	reachedAt := map[string]int{model.Name: 0}
	level := []partial{{model: model}}

	for distance := 1; distance <= depth && len(level) > 0; distance++ {
		next := []partial{}

		for _, from := range level {
			keys := append([]string{}, from.model.ParentKeys...)
			sort.Strings(keys)

			for _, key := range keys {
				foreign := from.model.Fields[key].ForeignKey
				parent, ok := y.models[foreign.ModelName]

				if !ok || foreign.Many || isBuiltInCollection(parent.Collection) {
					continue
				}

				if foreign.PrimaryKey != "_id" && foreign.PrimaryKey != "id" {
					continue // grants name records by id
				}

				if at, reached := reachedAt[parent.Name]; reached && at < distance {
					continue
				}

				reachedAt[parent.Name] = distance

				hops := append(append([]entryHop{}, from.hops...), entryHop{field: key, model: parent})
				paths = append(paths, entryPath{root: parent.Name, hops: hops})
				next = append(next, partial{model: parent, hops: hops})
			}
		}

		level = next
	}

	return paths
}

// entryScope returns the ways a record of the query's model can be within
// the user's grants for action: being a granted record, or belonging to one
// over an entryPath. Empty means the grants give nothing here.
//
// It is worked out once per model and action for the context.
func (c *RequestContext) entryScope(m *DataModelQuery, permissions *UserPermissions, action string) []entryScopeItem {
	if len(permissions.Entries) == 0 {
		return nil
	}

	key := m.Model.Name + "|" + action

	c.mut.RLock()
	scope, ok := c.entryScopes[key]
	c.mut.RUnlock()

	if ok {
		return scope
	}

	scope = m.buildEntryScope(permissions, action)

	c.mut.Lock()
	if c.entryScopes == nil {
		c.entryScopes = map[string][]entryScopeItem{}
	}
	c.entryScopes[key] = scope
	c.mut.Unlock()

	return scope
}

func (m *DataModelQuery) buildEntryScope(permissions *UserPermissions, action string) []entryScopeItem {
	app := m.Model.App
	byField := map[string]map[string]bool{}

	add := func(field string, ids []string) {
		if len(ids) == 0 {
			return
		}

		if byField[field] == nil {
			byField[field] = map[string]bool{}
		}

		for _, id := range ids {
			byField[field][id] = true
		}
	}

	add("_id", permissions.entryIds(m.Model.Name, func(actions []string) bool { return entryAllows(actions, action) }))

	for _, path := range app.entryPathsOf(m.Model) {
		ids := permissions.entryIds(path.root, func(actions []string) bool { return relatedAllows(actions, action) })

		// From the granted records down to the ones this model points at.
		for i := len(path.hops) - 1; i >= 1 && len(ids) > 0; i-- {
			ids = m.relatedIds(path.hops[i-1].model, path.hops[i].field, ids)
		}

		add(path.hops[0].field, ids)
	}

	fields := make([]string, 0, len(byField))
	for field := range byField {
		fields = append(fields, field)
	}
	sort.Strings(fields)

	scope := make([]entryScopeItem, 0, len(fields))
	for _, field := range fields {
		ids := make([]string, 0, len(byField[field]))
		for id := range byField[field] {
			ids = append(ids, id)
		}
		sort.Strings(ids)

		scope = append(scope, entryScopeItem{field: field, ids: ids, set: byField[field]})
	}

	return scope
}

// relatedIds returns the ids of model's records whose field is one of ids,
// within the request's tenant and profile. Past the relation lookup limit
// the path is given up (nil): better to refuse than to let through part of
// what a grant covers and silently drop the rest.
func (m *DataModelQuery) relatedIds(model *DataModel, field string, ids []string) []string {
	limit := m.Model.App.relationLookupLimit()

	query := model.Query().SkipBeforeCommit()
	query.RequestContext = m.RequestContext

	rows := query.Where(field, datatype.DataMap{"in": ids}).Take(limit + 1).Find(nil)
	if rows == nil {
		return nil
	}

	if len(*rows) > limit {
		if permissionDeniedLog.first("lookup|" + model.Name + "|" + field) {
			logger.Warn("Permission scope", "more than", limit, model.Name, "records belong to a user's granted records; raise permissions.relationLookupLimit or give the related model the record's id")
		}

		return nil
	}

	found := make([]string, 0, len(*rows))
	for _, row := range *rows {
		if id := syncRecordId(row); id != "" {
			found = append(found, id)
		}
	}

	sort.Strings(found)

	return found
}
