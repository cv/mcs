package cli

import (
	"cmp"
	"encoding/json"
	"fmt"

	"github.com/cv/mcs/internal/api"
)

// appendFormattedSection appends a formatted section to the output string with a newline.
// It calls the provided formatter function and handles errors.
func appendFormattedSection(output *string, formatter func() (string, error)) error {
	result, err := formatter()
	if err != nil {
		return err
	}
	*output += result + "\n"

	return nil
}

// displayAllStatusJSON formats all status as JSON.
//

func displayAllStatusJSON(vehicleStatus *api.VehicleStatusResponse, evStatus *api.EVVehicleStatusResponse, vehicleInfo VehicleInfo) (string, error) {
	hazardsOn, _ := vehicleStatus.GetHazardInfo()
	doorsDate, vehicleDate := vehicleReportDates(vehicleStatus)
	reportedAt := map[string]string{"doors": doorsDate, vehicleField: vehicleDate}
	data := map[string]any{
		"reported_at": reportedAt,
		vehicleField:  extractVehicleInfoData(vehicleInfo),
		"fuel":        extractFuelData(vehicleStatus),
		"location":    extractLocationData(vehicleStatus),
		"tires":       extractTiresData(vehicleStatus),
		"doors":       extractDoorsData(vehicleStatus),
		"windows":     extractWindowsData(vehicleStatus),
		"hazards":     hazardsOn,
		"odometer":    extractOdometerData(vehicleStatus),
	}
	if evStatus != nil {
		reportedAt["ev"], _ = evStatus.GetOccurrenceDate()
		data["battery"] = extractBatteryData(evStatus)
		data["climate"] = extractHvacData(evStatus)
	}
	jsonBytes, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to marshal JSON: %w", err)
	}

	return string(jsonBytes), nil
}

// displayAllStatusText formats all status as human-readable text.
func displayAllStatusText(vehicleStatus *api.VehicleStatusResponse, evStatus *api.EVVehicleStatusResponse, vehicleInfo VehicleInfo) (string, error) {
	// Extract all other info
	odometerInfo, _ := vehicleStatus.GetOdometerInfo()
	windowsInfo, _ := vehicleStatus.GetWindowsInfo()
	hazardsOn, _ := vehicleStatus.GetHazardInfo()
	fuelInfo, _ := vehicleStatus.GetFuelInfo()
	doorStatus, _ := vehicleStatus.GetDoorsInfo()
	tireInfo, _ := vehicleStatus.GetTiresInfo()
	locationInfo, _ := vehicleStatus.GetLocationInfo()

	// Build vehicle header
	output := formatVehicleHeader(vehicleInfo) + "\n"
	if evStatus == nil {
		output += formatStatusAsOf(vehicleStatus) + formatFuelStatusCompact(fuelInfo) + "\n"
	} else {
		evSections, err := formatEVStatusSections(evStatus, fuelInfo)
		if err != nil {
			return "", err
		}
		output += evSections
	}

	if err := appendFormattedSection(&output, func() (string, error) {
		return formatDoorsStatus(doorStatus, false)
	}); err != nil {
		return "", err
	}

	if err := appendFormattedSection(&output, func() (string, error) {
		return formatWindowsStatus(windowsInfo, false)
	}); err != nil {
		return "", err
	}

	// Only show hazards if they're on
	if hazardsOn {
		output += "HAZARDS: On\n"
	}

	if err := appendFormattedSection(&output, func() (string, error) {
		return formatTiresStatus(tireInfo, false)
	}); err != nil {
		return "", err
	}

	if err := appendFormattedSection(&output, func() (string, error) {
		return formatLocationStatus(locationInfo, false)
	}); err != nil {
		return "", err
	}

	// Note: odometer is the last section, so no trailing newline
	odometerOutput, err := formatOdometerStatus(odometerInfo, false)
	if err != nil {
		return "", err
	}
	output += odometerOutput

	return output, nil
}

func vehicleReportDates(vehicleStatus *api.VehicleStatusResponse) (doorsDate, vehicleDate string) {
	if len(vehicleStatus.AlertInfos) > 0 {
		doorsDate = vehicleStatus.AlertInfos[0].OccurrenceDate
	}
	if len(vehicleStatus.RemoteInfos) > 0 {
		vehicleDate = vehicleStatus.RemoteInfos[0].OccurrenceDate
	}

	return doorsDate, vehicleDate
}

func formatStatusAsOf(vehicleStatus *api.VehicleStatusResponse) string {
	doorsDate, vehicleDate := vehicleReportDates(vehicleStatus)
	date := cmp.Or(vehicleDate, doorsDate)
	if date == "" {
		return "\n"
	}

	return fmt.Sprintf("Status as of %s\n\n", formatTimestamp(date))
}

func formatEVStatusSections(evStatus *api.EVVehicleStatusResponse, fuelInfo api.FuelInfo) (string, error) {
	// Get timestamp from EV status
	occurrenceDate, err := evStatus.GetOccurrenceDate()
	if err != nil {
		return "", fmt.Errorf("failed to get occurrence date: %w", err)
	}
	timestamp := formatTimestamp(occurrenceDate)

	// Extract HVAC info
	hvacInfo, err := evStatus.GetHvacInfo()
	if err != nil {
		return "", fmt.Errorf("failed to get HVAC info: %w", err)
	}

	batteryInfo, _ := evStatus.GetBatteryInfo()

	output := fmt.Sprintf("Status as of %s\n\n", timestamp)
	output += formatBatteryStatusCompact(batteryInfo) + "\n"
	output += formatFuelStatusWithRange(fuelInfo, batteryInfo) + "\n"

	if err := appendFormattedSection(&output, func() (string, error) {
		return formatHvacStatus(hvacInfo, false)
	}); err != nil {
		return "", err
	}

	return output, nil
}

// displayAllStatus displays all status information.
func displayAllStatus(vehicleStatus *api.VehicleStatusResponse, evStatus *api.EVVehicleStatusResponse, vehicleInfo VehicleInfo, jsonOutput bool) (string, error) {
	if jsonOutput {
		return displayAllStatusJSON(vehicleStatus, evStatus, vehicleInfo)
	}

	return displayAllStatusText(vehicleStatus, evStatus, vehicleInfo)
}
