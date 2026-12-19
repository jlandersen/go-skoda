package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	skoda "github.com/jlandersen/go-skoda"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]
	args := os.Args[2:]

	switch command {
	case "vehicle", "info":
		cmdVehicle(args)
	case "charging":
		cmdCharging(args)
	case "ac":
		cmdAirConditioning(args)
	case "operations":
		cmdOperations(args)
	case "set-charge-mode":
		cmdSetChargeMode(args)
	case "set-charge-limit":
		cmdSetChargeLimit(args)
	case "set-charging-current":
		cmdSetChargingCurrent(args)
	case "update-charging-profile":
		cmdUpdateChargingProfile(args)
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", command)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprint(os.Stderr, `Usage: go-skoda <command> [arguments]

Commands:
  vehicle -vin=VIN             Show all available vehicle data
  charging -vin=VIN            Show charging status
  ac -vin=VIN                  Show air-conditioning status
  operations -vin=VIN          Show remote operations the vehicle supports

Commands that change settings (they wake the vehicle):
  set-charge-mode -vin=VIN -mode=MODE
                               Set the charge mode, e.g. MANUAL or TIMER
  set-charge-limit -vin=VIN -percent=N
                               Set the target state of charge
  set-charging-current -vin=VIN (-current=REDUCED|MAXIMUM | -ampere=N)
                               Set the charging current
  update-charging-profile -vin=VIN -file=PATH
                               Replace a charging profile with the JSON in PATH
                               (use - for stdin)

Environment variables:
  SKODA_API_KEY                API key created in the MySkoda app
  SKODA_VIN                    Default VIN (used when -vin is not provided)
`)
}

func cmdVehicle(args []string) {
	client, vin := clientAndVIN(args)
	vehicle, err := client.Vehicle(context.Background(), vin)
	if err != nil {
		fatal("vehicle: %v", err)
	}
	printJSON(vehicle)
}

func cmdCharging(args []string) {
	client, vin := clientAndVIN(args)
	charging, err := client.Charging(context.Background(), vin)
	if err != nil {
		fatal("charging: %v", err)
	}
	printJSON(charging)
}

func cmdAirConditioning(args []string) {
	client, vin := clientAndVIN(args)
	airConditioning, err := client.AirConditioning(context.Background(), vin)
	if err != nil {
		fatal("air conditioning: %v", err)
	}
	printJSON(airConditioning)
}

func cmdOperations(args []string) {
	client, vin := clientAndVIN(args)
	operations, err := client.Operations(context.Background(), vin)
	if err != nil {
		fatal("operations: %v", err)
	}
	printJSON(operations)
}

func cmdSetChargeMode(args []string) {
	client, vin := clientAndVIN(args)
	mode := flagValue(args, "mode")
	if mode == "" {
		fatal("-mode is required")
	}
	metadata, err := client.SetChargeMode(context.Background(), vin, mode)
	if err != nil {
		fatal("set charge mode: %v", err)
	}
	printAccepted(metadata)
}

func cmdSetChargeLimit(args []string) {
	client, vin := clientAndVIN(args)
	percent, err := strconv.Atoi(flagValue(args, "percent"))
	if err != nil {
		fatal("-percent must be a number")
	}
	metadata, err := client.SetChargingLimit(context.Background(), vin, percent)
	if err != nil {
		fatal("set charge limit: %v", err)
	}
	printAccepted(metadata)
}

func cmdSetChargingCurrent(args []string) {
	client, vin := clientAndVIN(args)
	var current skoda.ChargingCurrent
	if level := flagValue(args, "current"); level != "" {
		current.ChargingCurrent = &level
	}
	if ampere := flagValue(args, "ampere"); ampere != "" {
		value, err := strconv.ParseInt(ampere, 10, 32)
		if err != nil {
			fatal("-ampere must be a number")
		}
		value32 := int32(value)
		current.MaxChargingCurrentAmpere = &value32
	}
	metadata, err := client.SetChargingCurrent(context.Background(), vin, current)
	if err != nil {
		fatal("set charging current: %v", err)
	}
	printAccepted(metadata)
}

func cmdUpdateChargingProfile(args []string) {
	client, vin := clientAndVIN(args)
	path := flagValue(args, "file")
	if path == "" {
		fatal("-file is required")
	}
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(os.Stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		fatal("reading profile: %v", err)
	}
	var profile skoda.ChargingProfile
	if err := json.Unmarshal(data, &profile); err != nil {
		fatal("decoding profile: %v", err)
	}
	metadata, err := client.UpdateChargingProfile(context.Background(), vin, profile)
	if err != nil {
		fatal("update charging profile: %v", err)
	}
	printAccepted(metadata)
}

func printAccepted(metadata skoda.ResponseMetadata) {
	fmt.Println("Request accepted. Read the vehicle again later to confirm the change.")
	if metadata.RateLimitRemaining != "" {
		fmt.Printf("Requests remaining: %s\n", metadata.RateLimitRemaining)
	}
}

func clientAndVIN(args []string) (*skoda.Client, string) {
	apiKey := strings.TrimSpace(os.Getenv("SKODA_API_KEY"))
	if apiKey == "" {
		fatal("SKODA_API_KEY is required; create a key in the MySkoda app")
	}

	vin := envOrFlag(args, "vin", "SKODA_VIN")
	if vin == "" {
		fatal("VIN required (use -vin or SKODA_VIN)")
	}
	client, err := skoda.NewClient(apiKey)
	if err != nil {
		fatal("client: %v", err)
	}
	return client, vin
}

func flagValue(args []string, flagName string) string {
	return envOrFlag(args, flagName, "")
}

func envOrFlag(args []string, flagName, envName string) string {
	prefix := "-" + flagName + "="
	for _, arg := range args {
		if strings.HasPrefix(arg, prefix) {
			return strings.TrimPrefix(arg, prefix)
		}
	}
	return os.Getenv(envName)
}

func printJSON(value any) {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		fatal("encoding output: %v", err)
	}
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
