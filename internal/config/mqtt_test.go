package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadMQTTFromFile(t *testing.T) {
	tmp := t.TempDir()
	pwFile := filepath.Join(tmp, "mqtt.pw")
	require.NoError(t, os.WriteFile(pwFile, []byte("secret-pass\r\n"), 0o600))

	cfgFile := filepath.Join(tmp, "config.toml")
	body := "[mqtt]\n" +
		"broker = \"tcp://127.0.0.1:1883\"\n" +
		"username = \"mazda\"\n" +
		"password_file = \"" + filepath.ToSlash(pwFile) + "\"\n" +
		"prefix = \"mazda/cx90\"\n" +
		"discovery = \"homeassistant\"\n" +
		"device_name = \"CX-90\"\n" +
		"home = \"49.28,-123.12\"\n" +
		"home_radius_m = 250\n" +
		"poll = \"6m\"\n" +
		"health = \"45m\"\n" +
		"stale = \"35m\"\n" +
		"command_interval = \"2m\"\n" +
		"engine_interval = \"15m\"\n" +
		"refresh_interval = \"40m\"\n" +
		"controls = [\"lock\", \"climate\"]\n" +
		"wait_on_auth_loss = true\n"
	require.NoError(t, os.WriteFile(cfgFile, []byte(body), 0o600))
	t.Setenv("MCS_MQTT_PASSWORD", "")

	m, err := LoadMQTT(cfgFile)
	require.NoError(t, err)
	assert.Equal(t, "tcp://127.0.0.1:1883", m.Broker)
	assert.Equal(t, "mazda", m.Username)
	assert.Equal(t, "secret-pass", m.Password)
	assert.Equal(t, "mazda/cx90", m.Prefix)
	assert.Equal(t, "CX-90", m.DeviceName)
	assert.Equal(t, "49.28,-123.12", m.Home)
	assert.InDelta(t, 250.0, m.HomeRadiusM, 0.001)
	assert.Equal(t, 6*time.Minute, m.Poll)
	assert.Equal(t, 45*time.Minute, m.Health)
	assert.Equal(t, 35*time.Minute, m.Stale)
	assert.Equal(t, 2*time.Minute, m.CommandInterval)
	assert.Equal(t, 15*time.Minute, m.EngineInterval)
	assert.Equal(t, 40*time.Minute, m.RefreshInterval)
	assert.Equal(t, []string{"lock", "climate"}, m.Controls)
	assert.True(t, m.WaitOnAuthLoss)
}

func TestLoadMQTTEnvOverridesAndErrors(t *testing.T) {
	tmp := t.TempDir()
	cfgFile := filepath.Join(tmp, "config.toml")
	require.NoError(t, os.WriteFile(cfgFile, []byte("[mqtt]\nbroker = \"tcp://old:1883\"\n"), 0o600))

	t.Setenv("MCS_MQTT_BROKER", "ssl://new:8883")
	t.Setenv("MCS_MQTT_PASSWORD", "from-env")
	t.Setenv("MCS_MQTT_CONTROLS", "lock,refresh")
	t.Setenv("MCS_MQTT_POLL", "10m")

	m, err := LoadMQTT(cfgFile)
	require.NoError(t, err)
	assert.Equal(t, "ssl://new:8883", m.Broker)
	assert.Equal(t, "from-env", m.Password)
	assert.Equal(t, []string{"lock", "refresh"}, m.Controls)
	assert.Equal(t, 10*time.Minute, m.Poll)

	t.Setenv("MCS_MQTT_POLL", "not-a-duration")
	_, err = LoadMQTT(cfgFile)
	require.ErrorContains(t, err, "mqtt.poll")
}

func TestLoadMQTTMissingPasswordFile(t *testing.T) {
	tmp := t.TempDir()
	cfgFile := filepath.Join(tmp, "config.toml")
	require.NoError(t, os.WriteFile(cfgFile, []byte("[mqtt]\npassword_file = \"/nonexistent/pw\"\n"), 0o600))
	t.Setenv("MCS_MQTT_PASSWORD", "")

	_, err := LoadMQTT(cfgFile)
	require.ErrorContains(t, err, "mqtt.password_file")
}
