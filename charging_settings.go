package skoda

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jlandersen/go-skoda/internal/api"
)

// Values for SetChargeMode.
const (
	ChargeModeManual                         = "MANUAL"
	ChargeModeTimer                          = "TIMER"
	ChargeModeTimerChargingWithClimatisation = "TIMER_CHARGING_WITH_CLIMATISATION"
	ChargeModePreferredChargingTimes         = "PREFERRED_CHARGING_TIMES"
	ChargeModeOnlyOwnCurrent                 = "ONLY_OWN_CURRENT"
	ChargeModeImmediateDischarging           = "IMMEDIATE_DISCHARGING"
	ChargeModeHomeStorageCharging            = "HOME_STORAGE_CHARGING"
)

// Values of ChargingCurrent.ChargingCurrent and ChargingProfileSettings.MaxChargingCurrent.
const (
	ChargingCurrentReduced = "REDUCED"
	ChargingCurrentMaximum = "MAXIMUM"
)

// ChargingCurrent is the request body for SetChargingCurrent. Set exactly one
// field: the one the vehicle's OperationSetChargingCurrent operation lists in
// its VehicleDependentParameters.
type ChargingCurrent = api.ChargingCurrent

// The write methods below send a command to the vehicle and wake it, which
// drains the 12V battery. Each call also counts against the API key's rate
// limit. They return when the API has accepted the request (202), not when the
// vehicle has applied it: read the vehicle again later to confirm.

// SetChargeMode changes the vehicle's charge mode, for example ChargeModeManual.
func (c *Client) SetChargeMode(ctx context.Context, vin, mode string) (ResponseMetadata, error) {
	if err := validateVIN(vin); err != nil {
		return ResponseMetadata{}, err
	}
	if mode == "" {
		return ResponseMetadata{}, fmt.Errorf("charge mode is required")
	}
	metadata, err := c.doPut(ctx, c.vehicleURL(vin, "charging", "mode"), api.ChargeMode{ChargeMode: mode})
	if err != nil {
		return metadata, fmt.Errorf("setting charge mode: %w", err)
	}
	return metadata, nil
}

// SetChargingLimit sets the target state of charge. Vehicles typically accept
// 50 to 100 in steps of 10 and reject other values.
func (c *Client) SetChargingLimit(ctx context.Context, vin string, targetStateOfChargeInPercent int) (ResponseMetadata, error) {
	if err := validateVIN(vin); err != nil {
		return ResponseMetadata{}, err
	}
	if targetStateOfChargeInPercent < 1 || targetStateOfChargeInPercent > 100 {
		return ResponseMetadata{}, fmt.Errorf("charging limit must be between 1 and 100 percent")
	}
	body := api.ChargingLimit{TargetStateOfChargeInPercent: int32(targetStateOfChargeInPercent)}
	metadata, err := c.doPut(ctx, c.vehicleURL(vin, "charging", "limit"), body)
	if err != nil {
		return metadata, fmt.Errorf("setting charging limit: %w", err)
	}
	return metadata, nil
}

// SetChargingCurrent sets the charging current, either as a level
// (ChargingCurrentReduced or ChargingCurrentMaximum) or as a maximum in amperes
// (5, 10, 13, or 32), depending on what the vehicle supports.
func (c *Client) SetChargingCurrent(ctx context.Context, vin string, current ChargingCurrent) (ResponseMetadata, error) {
	if err := validateVIN(vin); err != nil {
		return ResponseMetadata{}, err
	}
	if (current.ChargingCurrent == nil) == (current.MaxChargingCurrentAmpere == nil) {
		return ResponseMetadata{}, fmt.Errorf("set exactly one of ChargingCurrent and MaxChargingCurrentAmpere")
	}
	metadata, err := c.doPut(ctx, c.vehicleURL(vin, "charging", "current"), current)
	if err != nil {
		return metadata, fmt.Errorf("setting charging current: %w", err)
	}
	return metadata, nil
}

// UpdateChargingProfile replaces a saved charging profile. The vehicle applies
// the profile as a whole, so pass the complete profile as returned by Vehicle
// with IncludeChargingProfiles, with the desired fields changed. The profile's
// Id selects which profile is updated.
func (c *Client) UpdateChargingProfile(ctx context.Context, vin string, profile ChargingProfile) (ResponseMetadata, error) {
	if err := validateVIN(vin); err != nil {
		return ResponseMetadata{}, err
	}
	if profile.PreferredChargingTimes == nil {
		profile.PreferredChargingTimes = []ChargingTime{}
	}
	if profile.Timers == nil {
		profile.Timers = []ChargingTimer{}
	}
	requestURL := c.vehicleURL(vin, "charging-profiles", strconv.FormatInt(profile.Id, 10))
	metadata, err := c.doPut(ctx, requestURL, profile)
	if err != nil {
		return metadata, fmt.Errorf("updating charging profile: %w", err)
	}
	return metadata, nil
}
