package config

import "testing"

// PrimaryColor and the light theme's semantic primary are one colour.
func TestTenantConfigApplyDefaultsPrimaryColor(t *testing.T) {
	def := string(DefaultTheme().LightTheme.Semantic.Primary)

	cases := []struct {
		name         string
		primaryColor string
		themePrimary string
		want         string
	}{
		{"neither: the default", "", "", def},
		{"theme primary fills primaryColor", "", "#112233", "#112233"},
		{"primaryColor fills the theme primary", "#445566", "", "#445566"},
		{"both given: each kept", "#445566", "#112233", ""},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tc := TenantConfig{PrimaryColor: c.primaryColor}
			tc.LightTheme.Semantic.Primary = HexColor(c.themePrimary)
			tc.ApplyDefaults()

			if c.want == "" {
				if tc.PrimaryColor != c.primaryColor || string(tc.LightTheme.Semantic.Primary) != c.themePrimary {
					t.Fatalf("got primaryColor %q, theme primary %q; want both kept", tc.PrimaryColor, tc.LightTheme.Semantic.Primary)
				}
				return
			}

			if tc.PrimaryColor != c.want {
				t.Errorf("primaryColor = %q, want %q", tc.PrimaryColor, c.want)
			}
			if string(tc.LightTheme.Semantic.Primary) != c.want {
				t.Errorf("theme primary = %q, want %q", tc.LightTheme.Semantic.Primary, c.want)
			}
		})
	}
}

// LoadTheme parses primaryColor on its own and fills the theme from it.
func TestLoadThemeTenantConfigPrimaryColor(t *testing.T) {
	tc, err := LoadTheme[TenantConfig](`{"primaryColor": "#abcdef"}`)
	if err != nil {
		t.Fatal(err)
	}

	if tc.PrimaryColor != "#abcdef" || string(tc.LightTheme.Semantic.Primary) != "#abcdef" {
		t.Fatalf("got primaryColor %q, theme primary %q", tc.PrimaryColor, tc.LightTheme.Semantic.Primary)
	}
	if tc.LightTheme.Semantic.Brand == "" {
		t.Error("the other theme values were not filled from the default")
	}
}
