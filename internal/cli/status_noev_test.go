package cli

import (
	"bytes"
	"context"
	"testing"

	"github.com/cv/mcs/internal/api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type statusMock struct {
	*mockClientForConfirm

	evCalls int
}

func newStatusMock(vehicleStatus *api.VehicleStatusResponse, evStatus *api.EVVehicleStatusResponse, evErr error) *statusMock {
	m := &statusMock{}
	m.mockClientForConfirm = &mockClientForConfirm{
		getVehicleStatusFunc: func(_ context.Context, _ api.InternalVIN) (*api.VehicleStatusResponse, error) {
			return vehicleStatus, nil
		},
		getEVVehicleStatusFunc: func(_ context.Context, _ api.InternalVIN) (*api.EVVehicleStatusResponse, error) {
			m.evCalls++

			return evStatus, evErr
		},
	}

	return m
}

func gasOnlyVehicleStatus() *api.VehicleStatusResponse {
	status := NewMockVehicleStatus().Build()
	status.AlertInfos[0].OccurrenceDate = "20261201101500"
	status.RemoteInfos[0] = api.RemoteInfo{
		OccurrenceDate: "20261201102000",
		ResidualFuel:   api.ResidualFuel{FuelSegmentDActl: 62, RemDrvDistDActlKm: 410},
	}

	return status
}

func gasOnlyStatusClient() *statusMock {
	return newStatusMock(gasOnlyVehicleStatus(), nil, api.NewAPIError("Request failed: Please check the input and try again. (400C04)"))
}

func runShowStatus(t *testing.T, client vehicleStatusGetter, opts statusOptions) (string, error) {
	t.Helper()
	cmd := NewStatusCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	err := showStatus(t.Context(), cmd, client, VehicleInfo{InternalVIN: "12345", VIN: "3MVDMBBL0NM000000", ModelName: "CX-30", ModelYear: "2022"}, opts)

	return out.String(), err
}

func TestShowStatus_NoEVText(t *testing.T) {
	t.Parallel()
	withColorsDisabled(t)
	client := gasOnlyStatusClient()

	out, err := runShowStatus(t, client, statusOptions{noEV: true})
	require.NoError(t, err)

	assert.Zero(t, client.evCalls)
	assert.Contains(t, out, "CX-30 (2022)")
	assert.Contains(t, out, "Status as of 2026-12-01 10:20:00")
	assert.Contains(t, out, "FUEL: ")
	assert.Contains(t, out, "(410.0 km range)")
	assert.Contains(t, out, "DOORS:")
	assert.NotContains(t, out, "BATTERY")
	assert.NotContains(t, out, "CLIMATE")
	assert.NotContains(t, out, "km EV")
}

func TestShowStatus_NoEVJSON(t *testing.T) {
	t.Parallel()
	client := gasOnlyStatusClient()

	out, err := runShowStatus(t, client, statusOptions{noEV: true, jsonOutput: true})
	require.NoError(t, err)

	assert.Zero(t, client.evCalls)
	data := parseJSONToMap(t, out)
	assert.NotContains(t, data, "battery")
	assert.NotContains(t, data, "climate")
	assert.Contains(t, data, "fuel")
	assert.Contains(t, data, "doors")
	assert.Contains(t, data, "odometer")
	assert.Equal(t, map[string]any{"doors": "20261201101500", "vehicle": "20261201102000"}, data["reported_at"])
	fuel, ok := data["fuel"].(map[string]any)
	require.True(t, ok)
	assert.InDelta(t, 410.0, fuel["range_km"], 0.001)
}

func TestShowStatus_DefaultFetchesEV(t *testing.T) {
	t.Parallel()
	withColorsDisabled(t)
	client := newStatusMock(gasOnlyVehicleStatus(), NewMockEVVehicleStatus().Build(), nil)

	out, err := runShowStatus(t, client, statusOptions{})
	require.NoError(t, err)

	assert.Equal(t, 1, client.evCalls)
	assert.Contains(t, out, "BATTERY:")
	assert.Contains(t, out, "CLIMATE:")
	assert.Contains(t, out, "FUEL:")
}

func TestShowStatus_DefaultFetchesEVJSON(t *testing.T) {
	t.Parallel()
	client := newStatusMock(gasOnlyVehicleStatus(), NewMockEVVehicleStatus().Build(), nil)

	out, err := runShowStatus(t, client, statusOptions{jsonOutput: true})
	require.NoError(t, err)

	assert.Equal(t, 1, client.evCalls)
	data := parseJSONToMap(t, out)
	battery, ok := data["battery"].(map[string]any)
	require.True(t, ok)
	assert.InDelta(t, 80.0, battery["battery_level"], 0.001)
	assert.Contains(t, data, "climate")
	reported, ok := data["reported_at"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "2025-01-15 12:00:00", reported["ev"])
}

func TestShowStatus_DefaultEVErrorIsFatal(t *testing.T) {
	t.Parallel()
	client := gasOnlyStatusClient()

	_, err := runShowStatus(t, client, statusOptions{})
	require.ErrorContains(t, err, "failed to get EV status")
	require.ErrorContains(t, err, "400C04")
	assert.Equal(t, 1, client.evCalls)
}

func TestStatusCommand_NoEVFlag(t *testing.T) {
	t.Parallel()
	cmd := NewStatusCmd()
	assertFlagExists(t, cmd, FlagAssertion{Name: "no-ev", DefaultValue: "false"})

	cmd.SetArgs([]string{"--no-ev", "--refresh"})
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	err := cmd.Execute()
	require.ErrorContains(t, err, "none of the others can be")
}
