package yekonga

import (
	"github.com/robertkonga/yekonga-server-go/v3/config"
	"github.com/robertkonga/yekonga-server-go/v3/datatype"
	"github.com/robertkonga/yekonga-server-go/v3/helper"
)

func (y *YekongaData) GetTenantConfig(req *Request) *config.TenantConfig {
	client := req.Client()
	host := client.OriginDomain()

	var tenant *datatype.DataMap
	var tenantConfig *datatype.DataMap
	var profile *datatype.DataMap
	var profileConfig *datatype.DataMap

	if req.App.Config.HasTenant {
		records := req.App.resolveHost(host)
		tenant, tenantConfig, profile = records.tenant, records.tenantConfig, records.profile
		profileConfig = records.profileConfig
	}

	if tenant != nil {
		tenantId := helper.GetValueOf(tenant, "id")
		// console.Log("tenantConfig", tenantId, tenantConfig)

		if tenantConfig == nil {
			tenantConfig = &datatype.DataMap{
				"tenantId": tenantId,
			}
		}

		// On a profile's domain, the settings the profile has of its own go
		// over the tenant's.
		if profileConfig != nil {
			merged := profileSettings(*tenantConfig, *profileConfig)
			tenantConfig = &merged
		}

		if helper.IsNotEmpty(tenantConfig) {
			port := client.Port

			if helper.IsEmpty(port) || port == "80" || port == "443" {
				port = ""
			} else {
				port = ":" + port
			}

			defaultTheme := helper.GetValueOf(tenantConfig, "defaultTheme")
			lightTheme := helper.GetValueOfMap(tenantConfig, "lightTheme")
			darkTheme := helper.GetValueOfMap(tenantConfig, "darkTheme")
			baseUrl := client.Proto + "://" + host + port
			logoStr := helper.GetValueOfString(lightTheme, "logo")
			logoUrl := helper.GetBaseUrl(logoStr, host)
			faviconStr := helper.GetValueOfString(lightTheme, "favicon")
			faviconUrl := helper.GetBaseUrl(faviconStr, host)
			tenantName := helper.GetValueOfString(tenant, "name")
			description := helper.GetValueOf(tenant, "description")

			if helper.IsEmpty(description) {
				description = "This is " + tenantName + " main website"
			}

			// The tenant's language is on the Tenant record; a profile's
			// override comes with its settings.
			language := helper.GetValueOf(tenant, "language")
			if profileConfig != nil && helper.IsNotEmpty(helper.GetValueOf(profileConfig, "language")) {
				language = helper.GetValueOf(profileConfig, "language")
			}

			if defaultTheme == "lightTheme" {
				defaultTheme = "light"
			} else if defaultTheme == "darkTheme" {
				defaultTheme = "dark"
			}

			data := datatype.DataMap{
				"domain":            host,
				"tenantId":          tenantId,
				"appName":           y.Config.AppName,
				"baseUrl":           baseUrl,
				"userId":            helper.GetValueOf(tenant, "userId"),
				"tenantName":        tenantName,
				"description":       description,
				"language":          language,
				"type":              helper.GetValueOf(tenant, "type"),
				"address":           helper.GetValueOf(tenant, "address"),
				"email":             helper.GetValueOf(tenant, "email"),
				"phone":             helper.GetValueOf(tenant, "phone"),
				"logoUrl":           logoUrl,
				"faviconUrl":        faviconUrl,
				"smtp":              helper.GetValueOf(tenantConfig, "smtp"),
				"sms":               helper.GetValueOf(tenantConfig, "sms"),
				"whatsapp":          helper.GetValueOf(tenantConfig, "whatsapp"),
				"primaryColor":      helper.GetValueOfString(lightTheme, "semantic.primary"),
				"lightBackground":   helper.GetValueOfString(lightTheme, "background.body"),
				"darkBackground":    helper.GetValueOfString(darkTheme, "background.body"),
				"defaultTheme":      defaultTheme,
				"lightTheme":        lightTheme,
				"darkTheme":         darkTheme,
				"hasMembership":     helper.GetValueOf(tenantConfig, "hasMembership"),
				"publicCanRegister": helper.GetValueOf(tenantConfig, "publicCanRegister"),
				"websiteConfig":     helper.GetValueOf(tenantConfig, "websiteConfig"),
			}

			if profile != nil {
				data["profileId"] = syncRecordId(*profile)
				data["profileName"] = helper.GetValueOfString(profile, "name")
			}
			// console.Log("TenantConfig.data", data)
			// console.Log("TenantConfig.tenantConfig", tenantConfig)

			config, err := helper.ConvertTo[config.TenantConfig](data)
			if err != nil {
				return nil
			}
			config.ApplyDefaults()
			return &config
		}
	}

	return nil
}

// GetTenantByProfileId returns the id of the tenant the profile belongs to.
// It is "" when there's no such profile or the profile has no tenant (every
// user has such a personal profile).
func (y *YekongaData) GetTenantByProfileId(id string) string {
	if id == "" {
		return ""
	}

	if _, ok := y.models[profileModelName]; !ok {
		return ""
	}

	profile := y.ModelQuery(profileModelName).SkipTenant().SkipBeforeCommit().Where("id", id).FindOne(nil)
	if helper.IsEmpty(profile) {
		return ""
	}

	return helper.GetValueOfString(profile, TenantIDKey)
}
