package yekonga

import (
	"sort"
	"strings"

	"github.com/robertkonga/yekonga-server-go/v3/helper"
)

// PermissionEntry is one permission a service offers: a row of the
// authorization server's AuthPermission model.
type PermissionEntry struct {
	ModuleName  string `json:"moduleName"`
	Group       string `json:"group"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	IsVisible   bool   `json:"isVisible"`
}

// PermissionCatalog lists every permission code this server knows of, for
// module (the first segment of its codes, see Config.Permissions.ModuleName):
//
//   - "access:<module>", which lets a user open the service;
//   - "<module>:<model>:view|create|update|delete" for each of the app's own
//     models: the codes a model action is checked against (see
//     permissionCodesFor);
//   - "<module>:<model>:<action>" for each custom action registered with
//     Action. The framework doesn't check these itself; an action does with
//     Request.Can. Actions whose name starts with "public" are for guests and
//     are listed hidden.
//
// The framework's own models (users, tenants, payments, ...) aren't listed:
// they are never checked. Call it once the app's actions are registered,
// e.g. in WhenReady.
func (y *YekongaData) PermissionCatalog(module string) []PermissionEntry {
	module = strings.TrimSpace(module)
	if module == "" {
		return nil
	}

	list := []PermissionEntry{{
		ModuleName: module,
		Group:      accessModuleName,
		Code:       accessModuleName + ":" + module,
		Name:       "Access " + module + " module",
		IsVisible:  true,
	}}
	seen := map[string]bool{list[0].Code: true}

	add := func(entry PermissionEntry) {
		if entry.Code == "" || seen[entry.Code] {
			return
		}

		seen[entry.Code] = true
		list = append(list, entry)
	}

	models := make([]*DataModel, 0, len(y.models))
	for _, model := range y.models {
		if model != nil && model.VariableSingle != "" && !isBuiltInCollection(model.Collection) {
			models = append(models, model)
		}
	}

	sort.Slice(models, func(i, j int) bool { return models[i].VariableSingle < models[j].VariableSingle })

	for _, model := range models {
		title := helper.ToTitle(model.VariableSingle)

		for _, action := range []string{PermissionView, PermissionCreate, PermissionUpdate, PermissionDelete} {
			add(PermissionEntry{
				ModuleName: module,
				Group:      model.VariableSingle,
				Code:       module + ":" + model.VariableSingle + ":" + action,
				Name:       helper.ToTitle(action) + " " + title,
				IsVisible:  true,
			})
		}
	}

	y.mut.RLock()
	actions := make([][2]string, 0)
	for model, names := range y.graphqlActionFunctions {
		for name := range names {
			actions = append(actions, [2]string{model, name})
		}
	}
	y.mut.RUnlock()

	sort.Slice(actions, func(i, j int) bool {
		if actions[i][0] != actions[j][0] {
			return actions[i][0] < actions[j][0]
		}

		return actions[i][1] < actions[j][1]
	})

	for _, action := range actions {
		group := helper.ToVariable(helper.Singularize(action[0]))
		name := strings.TrimSpace(action[1])
		if group == "" || name == "" {
			continue
		}

		add(PermissionEntry{
			ModuleName:  module,
			Group:       group,
			Code:        module + ":" + group + ":" + name,
			Name:        helper.ToTitle(name) + " (" + helper.ToTitle(group) + ")",
			Description: "Custom action " + action[0] + "." + name,
			IsVisible:   !strings.HasPrefix(name, "public"),
		})
	}

	return list
}
