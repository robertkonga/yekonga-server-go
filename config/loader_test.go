package config

import "testing"

func TestGlobalPasswordFromEnvironment(t *testing.T) {
	previous := Config
	t.Cleanup(func() { Config = previous })

	t.Run("the config's value without the variable", func(t *testing.T) {
		t.Setenv(GlobalPasswordEnv, "")

		c := &YekongaConfig{GlobalPassword: "from-config"}
		SetYekongaConfig(c)

		if Config.GlobalPassword != "from-config" {
			t.Errorf("global password %q, want the config's", Config.GlobalPassword)
		}
	})

	t.Run("the variable's value when it is set", func(t *testing.T) {
		t.Setenv(GlobalPasswordEnv, "from-environment")

		c := &YekongaConfig{GlobalPassword: "from-config"}
		SetYekongaConfig(c)

		if Config.GlobalPassword != "from-environment" {
			t.Errorf("global password %q, want the environment's", Config.GlobalPassword)
		}
	})

	t.Run("the variable alone", func(t *testing.T) {
		t.Setenv(GlobalPasswordEnv, "from-environment")

		SetYekongaConfig(&YekongaConfig{})

		if Config.GlobalPassword != "from-environment" {
			t.Errorf("global password %q, want the environment's", Config.GlobalPassword)
		}
	})
}
