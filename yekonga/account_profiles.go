package yekonga

import (
	"errors"
	"sync"
	"time"

	"github.com/robertkonga/yekonga-server-go/v3/datatype"
	"github.com/robertkonga/yekonga-server-go/v3/helper"
)

// The profile a session is on, and switching it.
//
// A signed-in user works as one profile at a time. Its id is in the access
// token and on the refresh token, and apps read it as Auth().ProfileID. This
// file has the rules for which profiles a user can be on, and the switch from
// one to another (the switchAccount mutation), which issues new tokens.

const profileUserModelName = "ProfileUser"

// maxAccountProfiles bounds how many profiles are read for one user.
const maxAccountProfiles = 200

// Roles of a user in a profile, besides the role of a membership (ProfileUser).
const (
	profileRoleOwner = "owner" // the profile is the user's own
	profileRoleAdmin = "admin" // the user administers the tenant the profile is in
)

// accountProfile is a profile a user can be on, and what makes it theirs.
type accountProfile struct {
	record datatype.DataMap
	role   string
}

func (p accountProfile) id() string {
	return syncRecordId(p.record)
}

// sessionProfiles is the answer to "which profile is this session on?".
type sessionProfiles struct {
	// current is nil for a user without any profile.
	current *accountProfile
	// list is every profile the session could be on, current included.
	list []accountProfile
	// fixed is set on a profile's own domain: the session is on that profile
	// and can't be switched.
	fixed bool
}

// personalProfileLock makes personalProfile's look-then-create one step.
var personalProfileLock sync.Mutex

// personalProfile returns the profile userId owns, making their "Private
// Profile" when they have none: every user has a profile to sign in with.
//
// A new user's first requests arrive together (the page asks who is signed in
// from several places at once). Each used to find no profile and make one, so
// users ended up with two, and both show in the profile list.
func (y *YekongaData) personalProfile(userId, profileId, tenantId string) *datatype.DataMap {
	personalProfileLock.Lock()
	defer personalProfileLock.Unlock()

	profileWhere := datatype.DataMap{"userId": userId, "tenantId": tenantId}

	if helper.IsNotEmpty(profileId) {
		profileWhere["profileId"] = profileId
	}

	profile := y.ModelQuery(profileModelName).SkipBeforeCommit().WhereAll(profileWhere).FindOne(nil)

	if helper.IsNotEmpty(profile) {
		return profile
	}

	profileData := datatype.DataMap{
		"userId":    userId,
		"tenantId":  tenantId,
		"name":      "Personal Profile",
		"updatedAt": helper.GetTimestamp(nil),
		"createdAt": helper.GetTimestamp(nil),
	}

	result := y.ModelQuery(profileModelName).SkipBeforeCommit().Create(profileData)

	if helper.IsNotEmpty(result) {
		created := helper.ToDataMap(result)

		return &created
	}

	return nil
}

// emptyId reports whether id is no id at all: records of a server without
// tenants are stamped with a zero id.
func emptyId(id string) bool {
	return id == "" || id == "000000000000000000000000"
}

// isTenantOwner reports whether userId owns tenantId: the Tenant record's
// userId.
func (y *YekongaData) isTenantOwner(tenantId string, userId string) bool {
	if emptyId(tenantId) || emptyId(userId) {
		return false
	}

	if _, ok := y.models[tenantModelName]; !ok {
		return false
	}

	return y.ModelQuery(tenantModelName).SkipTenant().SkipBeforeCommit().Exist(datatype.DataMap{
		"_id":    tenantId,
		"userId": userId,
	})
}

// isProfileOwner reports whether profileId is userId's own profile: the
// Profile record's userId. A member or a tenant administrator on it isn't its
// owner.
func (y *YekongaData) isProfileOwner(profileId string, userId string) bool {
	if emptyId(profileId) || emptyId(userId) {
		return false
	}

	if _, ok := y.models[profileModelName]; !ok {
		return false
	}

	return y.ModelQuery(profileModelName).SkipTenant().SkipBeforeCommit().Exist(datatype.DataMap{
		"_id":    profileId,
		"userId": userId,
	})
}

// isTenantAdmin reports whether userId owns tenantId or is one of its active
// administrators.
func (y *YekongaData) isTenantAdmin(tenantId string, userId string) bool {
	if y.isTenantOwner(tenantId, userId) {
		return true
	}

	if emptyId(tenantId) || emptyId(userId) {
		return false
	}

	if _, ok := y.models[tenantUserModelName]; !ok {
		return false
	}

	return y.ModelQuery(tenantUserModelName).SkipTenant().SkipBeforeCommit().Exist(datatype.DataMap{
		"tenantId": tenantId,
		"userId":   userId,
		"role":     "admin",
		"status":   "active",
	})
}

// accountProfiles returns the profiles userId can be on within tenantId, in
// the order sign-in prefers them:
//
//   - the user's own profiles;
//   - the profiles the user is an active member of;
//   - every profile of the tenant, for one of its administrators.
//
// Within a tenant that is the tenant's profiles and the user's personal ones
// (those in no tenant). With tenantId "", on a server without tenants, it is
// all of the user's profiles. Inactive profiles are left out.
func (y *YekongaData) accountProfiles(userId string, tenantId string) []accountProfile {
	if emptyId(userId) {
		return nil
	}

	if _, ok := y.models[profileModelName]; !ok {
		return nil
	}

	if emptyId(tenantId) {
		tenantId = ""
	}

	list := []accountProfile{}
	seen := map[string]bool{}

	add := func(record datatype.DataMap, role string) {
		id := syncRecordId(record)
		if emptyId(id) || seen[id] {
			return
		}

		if helper.GetValueOfString(record, "status") == "inactive" {
			return
		}

		if profileTenant := idString(record[TenantIDKey]); tenantId != "" && !emptyId(profileTenant) && profileTenant != tenantId {
			return
		}

		seen[id] = true
		list = append(list, accountProfile{record: record, role: role})
	}

	owned := y.ModelQuery(profileModelName).SkipTenant().SkipBeforeCommit().Where("userId", userId).Take(maxAccountProfiles).Find(nil)
	if owned != nil {
		for _, record := range *owned {
			add(record, profileRoleOwner)
		}
	}

	if _, ok := y.models[profileUserModelName]; ok {
		memberships := y.ModelQuery(profileUserModelName).SkipTenant().SkipBeforeCommit().Where("userId", userId).Take(maxAccountProfiles).Find(nil)

		ids := []string{}
		roles := map[string]string{}

		if memberships != nil {
			for _, membership := range *memberships {
				id := idString(membership[ProfileIDKey])
				if emptyId(id) || helper.GetValueOfString(membership, "status") == "inactive" {
					continue
				}

				if _, listed := roles[id]; listed {
					continue
				}

				role := helper.GetValueOfString(membership, "role")
				if role == "" {
					role = "user"
				}

				ids = append(ids, id)
				roles[id] = role
			}
		}

		if len(ids) > 0 {
			records := y.ModelQuery(profileModelName).SkipTenant().SkipBeforeCommit().Take(len(ids)).Find(datatype.DataMap{
				"_id": datatype.DataMap{"in": ids},
			})

			byId := map[string]datatype.DataMap{}
			if records != nil {
				for _, record := range *records {
					byId[syncRecordId(record)] = record
				}
			}

			// In the order of the memberships, so the oldest comes first.
			for _, id := range ids {
				if record, ok := byId[id]; ok {
					add(record, roles[id])
				}
			}
		}
	}

	if tenantId != "" && y.isTenantAdmin(tenantId, userId) {
		records := y.ModelQuery(profileModelName).SkipTenant().SkipBeforeCommit().Where(TenantIDKey, tenantId).OrderBy("name", "asc").Take(maxAccountProfiles).Find(nil)
		if records != nil {
			for _, record := range *records {
				add(record, profileRoleAdmin)
			}
		}
	}

	return list
}

// sessionProfiles works out the profile a session of userId on req is on.
// wanted is the profile asked for: the one in the token, or the one being
// switched to. In order:
//
//   - on a profile's own domain, that profile, whoever signs in;
//   - wanted, when it is one of the user's profiles here (accountProfiles);
//   - the first of those profiles;
//   - failing all that, any profile of the user's: someone who only has a
//     profile in another tenant still gets a session.
func (y *YekongaData) sessionProfiles(req *Request, userId string, wanted string) sessionProfiles {
	result := sessionProfiles{}

	if _, ok := y.models[profileModelName]; !ok {
		return result
	}

	tenantId := ""
	if req != nil {
		tenantId = idString(req.TenantId())
	}

	result.list = y.accountProfiles(userId, tenantId)

	if req != nil {
		if hostProfile := req.Profile(); hostProfile != nil {
			current := accountProfile{record: hostProfile}

			for _, profile := range result.list {
				if profile.id() == current.id() {
					current.role = profile.role
				}
			}

			result.current = &current
			result.list = []accountProfile{current}
			result.fixed = true

			return result
		}
	}

	if !emptyId(wanted) {
		for i := range result.list {
			if result.list[i].id() == wanted {
				result.current = &result.list[i]

				return result
			}
		}
	}

	if len(result.list) > 0 {
		result.current = &result.list[0]

		return result
	}

	if emptyId(userId) {
		return result
	}

	profile := y.ModelQuery(profileModelName).SkipBeforeCommit().Where("userId", userId).FindOne(nil)
	role := profileRoleOwner

	if helper.IsEmpty(profile) {
		if _, ok := y.models[profileUserModelName]; ok {
			membership := y.ModelQuery(profileUserModelName).SkipBeforeCommit().Where("userId", userId).FindOne(nil)

			if id := helper.GetValueOfString(membership, ProfileIDKey); !emptyId(id) {
				profile = y.ModelQuery(profileModelName).SkipBeforeCommit().Where("id", id).FindOne(nil)
				role = helper.GetValueOfString(membership, "role")
			}
		}
	}

	if helper.IsNotEmpty(profile) {
		current := accountProfile{record: *profile, role: role}

		result.current = &current
		result.list = []accountProfile{current}
	}

	return result
}

// public is what a client is told about the session's profiles: enough to
// show them and pick one.
func (s sessionProfiles) public(domain string) []datatype.DataMap {
	list := make([]datatype.DataMap, 0, len(s.list))

	currentId := ""
	if s.current != nil {
		currentId = s.current.id()
	}

	for _, profile := range s.list {
		id := profile.id()

		profileUrl := helper.GetValueOfString(profile.record, "profileUrl")
		if profileUrl != "" {
			profileUrl = helper.GetBaseUrl(profileUrl, domain)
		}

		list = append(list, datatype.DataMap{
			"id":          id,
			"tenantId":    idString(profile.record[TenantIDKey]),
			"name":        helper.GetValueOfString(profile.record, "name"),
			"description": helper.GetValueOfString(profile.record, "description"),
			"type":        helper.GetValueOfString(profile.record, "type"),
			"profileUrl":  profileUrl,
			"role":        profile.role,
			"isCurrent":   id == currentId,
		})
	}

	return list
}

// keptProfileId is the profile a session that was on profileId stays on when
// its tokens are renewed: the same one, unless the user has lost it since
// (removed from the profile, or the profile was deactivated). Then it's the
// profile they'd sign in with.
func (y *YekongaData) keptProfileId(req *Request, userId string, profileId string) string {
	if emptyId(profileId) || emptyId(userId) {
		return profileId
	}

	if _, ok := y.models[profileModelName]; !ok {
		return profileId
	}

	session := y.sessionProfiles(req, userId, profileId)
	if session.current == nil {
		return ""
	}

	return session.current.id()
}

// SwitchProfile moves the session of the request's user to profileId, one of
// the profiles GetLoginData lists for them: it issues an access token and a
// refresh token for that profile, sets them as the auth cookies, and retires
// the session's current refresh token (the one sent with the request, or
// refreshToken for a client that keeps its tokens itself).
//
// It returns the user as a sign-in does, with "accessToken" and
// "refreshToken" (the tokens themselves only for a client without cookies).
func (y *YekongaData) SwitchProfile(ctx *RequestContext, profileId string, moduleName string, refreshToken string) (*datatype.DataMap, error) {
	if ctx == nil || ctx.Request == nil || ctx.Auth == nil {
		return nil, errors.New("Not authorized")
	}

	// The token is what's being replaced: a request authorised some other
	// way (the master key) has no session to move.
	payload := ctx.Request.TokenPayload()
	if payload == nil || emptyId(payload.UserId) {
		return nil, errors.New("Not authorized")
	}

	userId := payload.UserId

	client := ctx.Client
	if client == nil {
		client = ctx.Request.Client()
	}

	if client == nil {
		return nil, errors.New("Not authorized")
	}

	if emptyId(profileId) {
		return nil, errors.New("Choose a profile to switch to")
	}

	session := y.sessionProfiles(ctx.Request, userId, profileId)

	if session.current == nil || session.current.id() != profileId {
		if session.fixed {
			return nil, errors.New("This domain belongs to one profile: sign in on the profile's own domain to work as another")
		}

		return nil, errors.New("You have no access to this profile")
	}

	user := y.GetLoginData(ctx, &LoginData{
		UserID:     userId,
		ProfileID:  profileId,
		ModuleName: moduleName,
	})

	if helper.IsEmpty(user) {
		return nil, errors.New("Not authorized")
	}

	if helper.GetValueOfBoolean(user, "isBanned") {
		return nil, errors.New("You are banned from accessing " + y.Config.AppName)
	}

	accessToken := helper.GetValueOfString(user, "token")

	// GetLoginData puts the profile it settled on in the token; anything else
	// here would mean the two disagree about what the user can be on.
	if accessToken == "" || helper.GetValueOfString(user, ProfileIDKey) != profileId {
		return nil, errors.New("You have no access to this profile")
	}

	accessTokenExpireTime := y.Config.AccessTokenExpireTime
	if accessTokenExpireTime <= 0 {
		accessTokenExpireTime = 15 // default 15 minutes
	}

	newRefreshToken := y.getRefreshToken(*client, TokenPayload{
		Domain:       client.OriginDomain(),
		TenantId:     helper.GetValueOfString(user, "tenantId"),
		ProfileId:    profileId,
		UserId:       userId,
		AdminId:      payload.AdminId,
		Username:     helper.GetValueOfString(user, "username"),
		UsernameType: helper.GetValueOfString(user, "usernameType"),
		Phone:        helper.GetValueOfString(user, "phone"),
		Email:        helper.GetValueOfString(user, "email"),
		Whatsapp:     helper.GetValueOfString(user, "whatsapp"),
		ModuleName:   moduleName,
		Roles:        make([]string, 0),
		Permissions:  make([]string, 0),
		ExpiresAt:    helper.GetTimestamp(nil).Add(time.Minute * accessTokenExpireTime),
	}, false)

	// The old refresh token would bring the old profile back.
	if refreshToken == "" {
		refreshToken, _ = ctx.Request.GetContext(string(RefreshTokenKey)).(string)
	}

	if refreshToken != "" {
		y.ModelQuery("RefreshToken").SkipBeforeCommit().Where("tokenHash", helper.HashRefreshToken(refreshToken)).Where("userId", userId).Update(datatype.DataMap{
			"revoked": true,
		}, nil)
	}

	cookieEnabled := ""
	if cookie, err := ctx.Request.HttpRequest.Cookie(COOKIE_ENABLED_KEY); err == nil {
		cookieEnabled = cookie.Value
	}

	if helper.IsEmpty(cookieEnabled) {
		(*user)[helper.ToVariable(string(AccessTokenKey))] = accessToken
		(*user)[helper.ToVariable(string(RefreshTokenKey))] = newRefreshToken
	} else {
		(*user)[helper.ToVariable(string(TokenKey))] = "Cookie is set"
		(*user)[helper.ToVariable(string(AccessTokenKey))] = "Cookie is set"
		(*user)[helper.ToVariable(string(RefreshTokenKey))] = "Cookie is set"
	}

	if ctx.Response != nil && ctx.Response.httpResponseWriter != nil {
		y.setAuthCookies(&RequestContext{
			App:      y,
			Request:  ctx.Request,
			Response: ctx.Response,
			Client:   client,
		}, accessToken, newRefreshToken, moduleName)
	}

	return user, nil
}
