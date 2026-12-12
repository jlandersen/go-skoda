package skoda

import (
	"context"

	"github.com/jlandersen/go-skoda/internal/api"
)

// Values of VehicleOperation.Name. They match the operation IDs of the public
// API's command endpoints, which this package does not call.
const (
	OperationStartCharging          = "startCharging"
	OperationStopCharging           = "stopCharging"
	OperationSetChargingCurrent     = "setChargingCurrent"
	OperationSetChargingLimit       = "setChargingLimit"
	OperationSetChargeMode          = "setChargeMode"
	OperationUpdateChargingProfile  = "updateChargingProfile"
	OperationStartAirConditioning   = "startAirConditioning"
	OperationStopAirConditioning    = "stopAirConditioning"
	OperationStartAuxiliaryHeating  = "startAuxiliaryHeating"
	OperationStopAuxiliaryHeating   = "stopAuxiliaryHeating"
	OperationStartActiveVentilation = "startActiveVentilation"
	OperationStopActiveVentilation  = "stopActiveVentilation"
)

// Values of VehicleDependentParameter.Name.
const (
	VehicleDependentParameterTargetTemperature        = "targetTemperature"
	VehicleDependentParameterStartMode                = "startMode"
	VehicleDependentParameterChargingCurrent          = "chargingCurrent"
	VehicleDependentParameterMaxChargingCurrentAmpere = "maxChargingCurrentAmpere"
)

// VehicleOperation is a remote operation the vehicle supports. A listed
// operation may still be rejected, for example while the vehicle is in
// workshop mode.
type VehicleOperation = api.VehicleOperation

// VehicleDependentParameter is a request field of an operation that the
// vehicle supports.
type VehicleDependentParameter = api.VehicleDependentParameter

// Operations retrieves only the remote operations the vehicle supports.
func (c *Client) Operations(ctx context.Context, vin string) ([]VehicleOperation, error) {
	response, err := c.Vehicle(ctx, vin, IncludeOperations)
	if err != nil {
		return nil, err
	}
	if response.Vehicle.Operations == nil {
		return nil, &VehicleDataError{Include: IncludeOperations, Errors: vehicleErrors(response)}
	}
	return *response.Vehicle.Operations, nil
}
