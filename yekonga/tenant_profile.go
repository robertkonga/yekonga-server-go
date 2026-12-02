package yekonga

import (
	"fmt"
	"strings"
	"sync"

	"github.com/robertkonga/yekonga-server-go/datatype"
	"github.com/robertkonga/yekonga-server-go/helper"
	"github.com/robertkonga/yekonga-server-go/plugins/mongo-driver/bson"
)

// Tenant profiles (Config.HasTenantProfile): a tenant's profiles each on
// their own domain. Host resolution is in lookup_cache.go; this file has the
// two rules that follow from it:
//
//   - on a profile's domain, the app's own models that have a profileId field
//     are scoped to that profile, as models with a tenantId are to the tenant;
//   - a host belongs to one tenant or one profile, and only a tenant's
//     administrators can change which hosts its profiles have.

const ProfileIDKey = "profileId"

// hostFields are the fields of Tenant and Profile that hold a host name.
var hostFields = [...]string{"domain", "subdomain", "customDomain", "customSubdomain"}

var (
	builtInCollections     map[string]bool
	builtInCollectionsOnce sync.Once
)

// isBuiltInCollection reports whether collection is one of the framework's
// own (users, payments, ...) rather than one from the app's database.json.
// Many of those have a profileId too, but it records who or what a row is
// about; scoping them by the request's profile would hide permissions,
// sessions and payments from the code that needs them.
func isBuiltInCollection(collection string) bool {
	builtInCollectionsOnce.Do(func() {
		builtInCollections = map[string]bool{}

		for _, structure := range []DatabaseStructure{
			DefaultTenantDatabaseStructure,
			DefaultTenantProfileDatabaseStructure,
			DefaultTenantCatchDatabaseStructure,
			DefaultAuthDatabaseStructure,
			DefaultBillingDatabaseStructure,
			DefaultPaymentDatabaseStructure,
			DefaultExtraDatabaseStructure,
			DefaultSyncDatabaseStructure,
		} {
			for name := range structure {
				builtInCollections[helper.ToCamelCase(helper.Pluralize(name))] = true
			}
		}
	})

	return builtInCollections[helper.ToCamelCase(helper.Pluralize(collection))]
}

// SkipProfile stops the query being scoped to the profile of the request's
// host: it reads and writes every profile's records of the tenant.
// SkipTenant implies it.
func (m *DataModelQuery) SkipProfile() *DataModelQuery {
	m.skipProfile = true

	return m
}

// ClearProfileId is SkipProfile for a query the profile filter was already
// added to (in a before-find trigger, say): it removes that filter as well.
func (m *DataModelQuery) ClearProfileId() *DataModelQuery {
	m.skipProfile = true
	delete(m.where, ProfileIDKey)

	return m
}

// getProfileId is the profile this query is scoped to: the one the request's
// host belongs to, for a model that is per profile. "" means no scoping,
// which is the case on the tenant's own domains, so the tenant sees all of
// its profiles' records there.
//
// The profile comes from the host, never from the access token: a token's
// profile is the user's own on any other host.
func (m *DataModelQuery) getProfileId() string {
	if m.skipTenant || m.skipProfile || !m.Model.HasProfile || m.Model.App == nil {
		return ""
	}

	if m.RequestContext == nil || m.RequestContext.Request == nil {
		return ""
	}

	if cfg := m.Model.App.Config; !cfg.HasTenant || !cfg.HasTenantProfile {
		return ""
	}

	return m.RequestContext.Request.ProfileId()
}

// addProfileId narrows the query to the request's profile. It replaces a
// profileId filter the client sent, so one profile's domain can't be used to
// read another's records.
func (m *DataModelQuery) addProfileId() {
	if profileId := m.getProfileId(); profileId != "" {
		m.Where(ProfileIDKey, helper.ObjectID(profileId))
	}
}

// stampProfileId puts the request's profile on a record being created.
func (m *DataModelQuery) stampProfileId(data datatype.DataMap) {
	if profileId := m.getProfileId(); profileId != "" {
		data[ProfileIDKey] = helper.ObjectID(profileId)
	}
}

// keepProfileId stops an update moving a record to another profile.
func (m *DataModelQuery) keepProfileId(data datatype.DataMap) {
	if _, moves := data[ProfileIDKey]; moves {
		m.stampProfileId(data)
	}
}

// hostWriteAllowed checks a write to a Profile or Tenant that changes its
// hosts. It returns nil for any other write, and with tenant profiles off.
//
// For a profile: a host can't be the server's own, a tenant's or another
// profile's, and a client can only change a profile's hosts (or move a
// profile that has hosts to another tenant) as an administrator of the
// tenants involved. Code running without a request isn't restricted in who,
// only in which hosts.
//
// For a tenant: it can't take a host a profile has. Tenants are matched
// first, so that would silently take the profile's visitors.
func (m *DataModelQuery) hostWriteAllowed(data datatype.DataMap, action InputAction, many bool) error {
	app := m.Model.App
	if app == nil || !app.Config.HasTenant || !app.Config.HasTenantProfile {
		return nil
	}

	isProfile := m.Model.Name == profileModelName
	if !isProfile && m.Model.Name != tenantModelName {
		return nil
	}

	if _, ok := app.models[profileModelName]; !ok {
		return nil
	}

	// The records being updated, as they are now.
	var targets []datatype.DataMap
	if action == UpdateInputAction {
		targets = m.writeTargets(many)

		if len(targets) == 0 {
			return nil
		}
	}

	if isProfile {
		normalizeHosts(data)
	}

	hosts := changedHosts(data, targets)

	if !isProfile {
		for _, host := range hosts {
			if app.hostTaken(profileModelName, host, nil) {
				return fmt.Errorf("%s is already used by a profile", host)
			}
		}

		return nil
	}

	tenantIds, movesHosts := profileTenants(data, targets, len(hosts) > 0)
	if len(hosts) == 0 && !movesHosts {
		return nil
	}

	if !m.canManageHostsOf(tenantIds) {
		return fmt.Errorf("only an administrator of the tenant can change a profile's domains")
	}

	if len(hosts) > 0 && len(targets) > 1 {
		return fmt.Errorf("the same domain can't be given to several profiles")
	}

	own := make(map[string]bool, len(targets))
	for _, target := range targets {
		own[syncRecordId(target)] = true
	}

	for _, host := range hosts {
		switch {
		case app.isServerHost(host):
			return fmt.Errorf("%s is this server's own domain", host)
		case app.hostTaken(tenantModelName, host, nil):
			return fmt.Errorf("%s is already used by a tenant", host)
		case app.hostTaken(profileModelName, host, own):
			return fmt.Errorf("%s is already used by another profile", host)
		}
	}

	return nil
}

// importHostsAllowed is hostWriteAllowed for the rows of an import, each
// taken as a new record. A row may also update a record, which this can't
// tell from here, so a profile's hosts can't be imported at all.
func (m *DataModelQuery) importHostsAllowed(rows []interface{}) error {
	app := m.Model.App
	if app == nil || !app.Config.HasTenant || !app.Config.HasTenantProfile {
		return nil
	}

	isProfile := m.Model.Name == profileModelName
	if !isProfile && m.Model.Name != tenantModelName {
		return nil
	}

	for _, row := range rows {
		data := helper.ToDataMap(row)

		if isProfile {
			if len(changedHosts(data, nil)) > 0 {
				return fmt.Errorf("a profile's domains can't be imported: set them with a create or an update")
			}
			continue
		}

		if err := m.hostWriteAllowed(data, CreateInputAction, false); err != nil {
			return err
		}
	}

	return nil
}

// writeTargets returns the records an update is about to change: the one a
// single update picks, or all the matches of an update-many.
func (m *DataModelQuery) writeTargets(many bool) []datatype.DataMap {
	where := make(datatype.DataMap, len(m.where))
	for k, v := range m.where {
		where[k] = v
	}

	// Straight to the collection: the where is already prepared, and find
	// triggers aren't meant for this.
	query := &DataModelQuery{Model: m.Model, RequestContext: m.RequestContext, where: where}

	if many {
		if rows := query.collection().find(); rows != nil {
			return *rows
		}

		return nil
	}

	if row := query.collection().findOne(); helper.IsNotEmpty(row) {
		return []datatype.DataMap{*row}
	}

	return nil
}

// normalizeHosts lower-cases and trims the host fields of data in place:
// request hosts are matched exactly, in lower case.
func normalizeHosts(data datatype.DataMap) {
	for _, field := range hostFields {
		if host, ok := data[field].(string); ok {
			data[field] = normalHost(host)
		}
	}
}

func normalHost(value interface{}) string {
	host, _ := value.(string)

	return strings.ToLower(strings.TrimSpace(host))
}

// changedHosts returns the hosts data gives a record that it doesn't have
// yet: every host in data for a new record (no targets), and for an update
// the ones that differ from a target's current value. A form saved again
// with its domain untouched changes nothing.
func changedHosts(data datatype.DataMap, targets []datatype.DataMap) []string {
	hosts := make([]string, 0, len(hostFields))

	for _, field := range hostFields {
		value, ok := data[field]
		host := normalHost(value)

		if !ok || host == "" {
			continue
		}

		changed := len(targets) == 0
		for _, target := range targets {
			if normalHost(target[field]) != host {
				changed = true
			}
		}

		if changed && !helper.Contains(hosts, host) {
			hosts = append(hosts, host)
		}
	}

	return hosts
}

// profileTenants returns the tenants a write to profiles involves (the ones
// the profiles are in, and the one data moves them to), and whether it moves
// or clears hosts the profiles already have: moving a profile with hosts to
// another tenant, or emptying a host field. addsHosts is whether data gives
// them new hosts.
func profileTenants(data datatype.DataMap, targets []datatype.DataMap, addsHosts bool) (tenantIds []string, movesHosts bool) {
	newTenant, setsTenant := data[TenantIDKey]
	newTenantId := idString(newTenant)

	add := func(tenantId string) {
		if !helper.Contains(tenantIds, tenantId) {
			tenantIds = append(tenantIds, tenantId)
		}
	}

	if len(targets) == 0 {
		add(newTenantId)
		return tenantIds, false
	}

	for _, target := range targets {
		tenantId := idString(target[TenantIDKey])
		add(tenantId)

		hasHosts := false
		for _, field := range hostFields {
			current := normalHost(target[field])
			if current == "" {
				continue
			}

			hasHosts = true

			// Emptying a field the profile has a host in.
			if value, ok := data[field]; ok && normalHost(value) == "" {
				movesHosts = true
			}
		}

		if setsTenant && newTenantId != tenantId {
			add(newTenantId)

			if hasHosts || addsHosts {
				movesHosts = true
			}
		}
	}

	return tenantIds, movesHosts
}

// canManageHostsOf reports whether the caller may change the hosts of
// profiles in tenantIds: code running without a request, a request with the
// master key, a system administrator, or someone who owns or administers
// every one of those tenants. Profiles outside any tenant ("") are left to
// the first three.
func (m *DataModelQuery) canManageHostsOf(tenantIds []string) bool {
	if m.RequestContext == nil || m.RequestContext.Request == nil {
		return true
	}

	req := m.RequestContext.Request

	// MasterKeyMiddleware has already refused a wrong key.
	if helper.IsNotEmpty(req.GetContext(string(MasterKey))) {
		return true
	}

	if payload := req.TokenPayload(); payload != nil && payload.AdminId != "" {
		return true
	}

	auth := req.Auth()
	if auth == nil {
		return false
	}

	userId := auth.ID
	if userId == "" {
		userId = auth.UserId
	}

	if userId == "" {
		return false
	}

	app := m.Model.App

	for _, tenantId := range tenantIds {
		if tenantId == "" {
			return false
		}

		owner := app.ModelQuery(tenantModelName).SkipTenant().SkipBeforeCommit().Exist(datatype.DataMap{
			"_id":    tenantId,
			"userId": userId,
		})

		if owner {
			continue
		}

		if _, ok := app.models[tenantUserModelName]; !ok {
			return false
		}

		admin := app.ModelQuery(tenantUserModelName).SkipTenant().SkipBeforeCommit().Exist(datatype.DataMap{
			"tenantId": tenantId,
			"userId":   userId,
			"role":     "admin",
			"status":   "active",
		})

		if !admin {
			return false
		}
	}

	return true
}

// hostTaken reports whether a record of modelName other than those in except
// has host as one of its hosts.
func (y *YekongaData) hostTaken(modelName string, host string, except map[string]bool) bool {
	rows := y.ModelQuery(modelName).SkipTenant().SkipBeforeCommit().Take(len(except) + 1).Find(hostFilter(host))
	if rows == nil {
		return false
	}

	for _, row := range *rows {
		if !except[syncRecordId(row)] {
			return true
		}
	}

	return false
}

// Settings a profile can have of its own (ProfileConfig), laid over its
// tenant's (TenantConfig) on the profile's domains. Maps are merged key by
// key, however deep, so a profile that only sets its primary colour keeps
// the rest of the tenant's theme. The gateway settings are taken whole
// instead: half of one account's credentials and half of another's is no
// account at all.
var (
	profileMergedSettings   = [...]string{"lightTheme", "darkTheme", "websiteConfig"}
	profileReplacedSettings = [...]string{"defaultTheme", "smtp", "sms", "whatsapp", "publicCanRegister", "hasMembership"}
)

// profileSettings returns tenantConfig with every setting profileConfig sets
// in place of the tenant's. A setting that is nil, "" or an empty map isn't
// set: a form saved with a field left blank doesn't blank the tenant's. false
// is a set value. Neither argument is changed (both are shared, cached
// records).
//
// The language is the exception: the tenant's is on the Tenant record, so
// GetTenantConfig applies the profile's itself.
func profileSettings(tenantConfig, profileConfig datatype.DataMap) datatype.DataMap {
	settings := make(datatype.DataMap, len(tenantConfig))
	for k, v := range tenantConfig {
		settings[k] = v
	}

	for _, key := range profileMergedSettings {
		if value := profileConfig[key]; settingIsSet(value) {
			settings[key] = mergeSettings(settings[key], value)
		}
	}

	for _, key := range profileReplacedSettings {
		if value := profileConfig[key]; settingIsSet(value) {
			settings[key] = value
		}
	}

	return settings
}

// settingIsSet reports whether a profile's value should replace the tenant's.
func settingIsSet(value interface{}) bool {
	if _, isBool := value.(bool); isBool {
		return true
	}

	return helper.IsNotEmpty(value)
}

// mergeSettings returns base with the set values of override over it, maps
// merged recursively. It builds new maps and leaves both arguments alone.
func mergeSettings(base, override interface{}) interface{} {
	overrideMap, ok := settingsMap(override)
	if !ok {
		return override
	}

	baseMap, _ := settingsMap(base)

	merged := make(map[string]interface{}, len(baseMap)+len(overrideMap))
	for key, value := range baseMap {
		merged[key] = value
	}

	for key, value := range overrideMap {
		if settingIsSet(value) {
			merged[key] = mergeSettings(merged[key], value)
		}
	}

	return merged
}

// settingsMap reads a setting that is a set of keyed values, in any of the
// forms it arrives in: a Go map, or the ordered bson.D that MongoDB decodes
// nested documents to.
func settingsMap(value interface{}) (map[string]interface{}, bool) {
	if document, ok := value.(bson.D); ok {
		result := make(map[string]interface{}, len(document))
		for _, element := range document {
			result[element.Key] = element.Value
		}

		return result, true
	}

	if helper.IsMap(value) {
		return helper.ToDataMap(value), true
	}

	return nil, false
}
