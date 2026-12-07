package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cv/mcs/internal/mqttd"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMQTTConfigMergesFileEnvAndFlags(t *testing.T) {
	tmp := t.TempDir()
	cfgFile := filepath.Join(tmp, "config.toml")
	body := "[mqtt]\n" +
		"broker = \"tcp://from-file:1883\"\n" +
		"prefix = \"mazda/file\"\n" +
		"poll = \"7m\"\n" +
		"controls = [\"lock\"]\n"
	require.NoError(t, os.WriteFile(cfgFile, []byte(body), 0o600))

	t.Setenv("MCS_MQTT_BROKER", "tcp://from-env:1883")
	t.Setenv("MCS_MQTT_PASSWORD", "pw-env")

	cmd := NewMQTTCmd()
	cmd.SetContext(ContextWithConfig(t.Context(), &CLIConfig{ConfigFile: cfgFile}))
	require.NoError(t, cmd.Flags().Set("prefix", "mazda/flag"))
	require.NoError(t, cmd.Flags().Set("controls", "lock,refresh"))

	var f mqttFlags
	f.prefix = "mazda/flag"
	f.controls = []string{"lock", "refresh"}
	cfg, err := mqttConfig(cmd, &f)
	require.NoError(t, err)
	assert.Equal(t, "tcp://from-env:1883", cfg.Broker)
	assert.Equal(t, "mazda/flag", cfg.Prefix)
	assert.Equal(t, "pw-env", cfg.Password)
	assert.Equal(t, 7*time.Minute, cfg.Poll)
	assert.Equal(t, []string{"lock", "refresh"}, cfg.Controls)
}

func TestMQTTConfigDryRunDisablesControls(t *testing.T) {
	tmp := t.TempDir()
	cfgFile := filepath.Join(tmp, "config.toml")
	require.NoError(t, os.WriteFile(cfgFile, []byte("[mqtt]\nprefix = \"mazda/cx90\"\ncontrols = [\"all\"]\n"), 0o600))
	t.Setenv("MCS_MQTT_BROKER", "")

	cmd := NewMQTTCmd()
	cmd.SetContext(ContextWithConfig(t.Context(), &CLIConfig{ConfigFile: cfgFile}))
	f := mqttFlags{dryRun: true}
	cfg, err := mqttConfig(cmd, &f)
	require.NoError(t, err)
	assert.True(t, cfg.DryRun)
	assert.True(t, cfg.Once)
	assert.Empty(t, cfg.Controls)
}

func TestMQTTConfigInvalidReturnsErrConfig(t *testing.T) {
	tmp := t.TempDir()
	cfgFile := filepath.Join(tmp, "config.toml")
	require.NoError(t, os.WriteFile(cfgFile, []byte(""), 0o600))
	t.Setenv("MCS_MQTT_BROKER", "")
	t.Setenv("MCS_MQTT_PREFIX", "")

	cmd := NewMQTTCmd()
	cmd.SetContext(ContextWithConfig(t.Context(), &CLIConfig{ConfigFile: cfgFile}))
	_, err := mqttConfig(cmd, &mqttFlags{})
	require.ErrorIs(t, err, mqttd.ErrConfig)
}

func TestIsRefreshOnly(t *testing.T) {
	t.Setenv("MCS_REFRESH_ONLY", "")
	assert.False(t, isRefreshOnly(nil))
	assert.False(t, isRefreshOnly(&CLIConfig{}))
	assert.True(t, isRefreshOnly(&CLIConfig{RefreshOnly: true}))

	t.Setenv("MCS_REFRESH_ONLY", "1")
	assert.True(t, isRefreshOnly(nil))
}
