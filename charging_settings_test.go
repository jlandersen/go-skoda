package skoda

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

type capturedRequest struct {
	method      string
	path        string
	apiKey      string
	contentType string
	body        map[string]any
}

func newWriteTestClient(t *testing.T, status int) (*Client, *capturedRequest, func()) {
	t.Helper()
	captured := &capturedRequest{}
	client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		captured.method = r.Method
		captured.path = r.URL.Path
		captured.apiKey = r.Header.Get("X-API-Key")
		captured.contentType = r.Header.Get("Content-Type")
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("reading request body: %v", err)
		}
		if err := json.Unmarshal(data, &captured.body); err != nil {
			t.Errorf("request body %q is not a JSON object: %v", data, err)
		}
		w.Header().Set("RateLimit-Remaining", "17")
		w.WriteHeader(status)
	})
	return client, captured, server.Close
}

func TestWrites(t *testing.T) {
	ampere := int32(10)
	level := ChargingCurrentReduced
	profile := ChargingProfile{
		Id:   123456,
		Name: "Home",
		Settings: ChargingProfileSettings{
			TargetStateOfChargeInPercent: &[]int32{90}[0],
		},
	}

	tests := []struct {
		name     string
		call     func(*Client) (ResponseMetadata, error)
		wantPath string
		wantBody string
	}{
		{
			name: "charge mode",
			call: func(c *Client) (ResponseMetadata, error) {
				return c.SetChargeMode(context.Background(), testVIN, ChargeModeManual)
			},
			wantPath: "/charging/mode",
			wantBody: `{"chargeMode":"MANUAL"}`,
		},
		{
			name: "charging limit",
			call: func(c *Client) (ResponseMetadata, error) {
				return c.SetChargingLimit(context.Background(), testVIN, 80)
			},
			wantPath: "/charging/limit",
			wantBody: `{"targetStateOfChargeInPercent":80}`,
		},
		{
			name: "charging current level",
			call: func(c *Client) (ResponseMetadata, error) {
				return c.SetChargingCurrent(context.Background(), testVIN, ChargingCurrent{ChargingCurrent: &level})
			},
			wantPath: "/charging/current",
			wantBody: `{"chargingCurrent":"REDUCED"}`,
		},
		{
			name: "charging current ampere",
			call: func(c *Client) (ResponseMetadata, error) {
				return c.SetChargingCurrent(context.Background(), testVIN, ChargingCurrent{MaxChargingCurrentAmpere: &ampere})
			},
			wantPath: "/charging/current",
			wantBody: `{"maxChargingCurrentAmpere":10}`,
		},
		{
			name: "charging profile",
			call: func(c *Client) (ResponseMetadata, error) {
				return c.UpdateChargingProfile(context.Background(), testVIN, profile)
			},
			wantPath: "/charging-profiles/123456",
			wantBody: `{"id":123456,"name":"Home","preferredChargingTimes":[],"settings":{"targetStateOfChargeInPercent":90},"timers":[]}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, captured, closeServer := newWriteTestClient(t, http.StatusAccepted)
			defer closeServer()

			metadata, err := tt.call(client)
			if err != nil {
				t.Fatalf("error = %v", err)
			}
			if metadata.RateLimitRemaining != "17" {
				t.Errorf("rate limit remaining = %q", metadata.RateLimitRemaining)
			}
			if captured.method != http.MethodPut {
				t.Errorf("method = %s, want PUT", captured.method)
			}
			if want := "/api/v1/vehicles/" + testVIN + tt.wantPath; captured.path != want {
				t.Errorf("path = %s, want %s", captured.path, want)
			}
			if captured.apiKey != "test-api-key" {
				t.Errorf("X-API-Key = %q", captured.apiKey)
			}
			if captured.contentType != "application/json" {
				t.Errorf("Content-Type = %q", captured.contentType)
			}
			var wantBody map[string]any
			if err := json.Unmarshal([]byte(tt.wantBody), &wantBody); err != nil {
				t.Fatal(err)
			}
			got, _ := json.Marshal(captured.body)
			want, _ := json.Marshal(wantBody)
			if string(got) != string(want) {
				t.Errorf("body = %s, want %s", got, want)
			}
		})
	}
}

func TestWriteRejectedByVehicle(t *testing.T) {
	client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"type":"https://public.api.connect.skoda-auto.cz/problems/operation-not-supported","title":"Unprocessable Entity","status":422,"detail":"The vehicle does not support the operation."}`))
	})
	defer server.Close()

	_, err := client.SetChargingLimit(context.Background(), testVIN, 80)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want *APIError", err)
	}
	if apiErr.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("status = %d", apiErr.StatusCode)
	}
	if !strings.Contains(err.Error(), "does not support the operation") {
		t.Errorf("error = %q", err)
	}
}

func TestWritesValidateRequest(t *testing.T) {
	var requests atomic.Int32
	client, server := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusAccepted)
	})
	defer server.Close()

	level := ChargingCurrentMaximum
	ampere := int32(32)
	tests := []struct {
		name string
		call func() error
		want string
	}{
		{"short VIN", func() error {
			_, err := client.SetChargeMode(context.Background(), "123", ChargeModeManual)
			return err
		}, "17 characters"},
		{"empty mode", func() error { _, err := client.SetChargeMode(context.Background(), testVIN, ""); return err }, "charge mode is required"},
		{"limit too low", func() error { _, err := client.SetChargingLimit(context.Background(), testVIN, 0); return err }, "between 1 and 100"},
		{"limit too high", func() error { _, err := client.SetChargingLimit(context.Background(), testVIN, 101); return err }, "between 1 and 100"},
		{"no current", func() error {
			_, err := client.SetChargingCurrent(context.Background(), testVIN, ChargingCurrent{})
			return err
		}, "exactly one"},
		{"both currents", func() error {
			_, err := client.SetChargingCurrent(context.Background(), testVIN, ChargingCurrent{ChargingCurrent: &level, MaxChargingCurrentAmpere: &ampere})
			return err
		}, "exactly one"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.call(); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want containing %q", err, tt.want)
			}
		})
	}
	if got := requests.Load(); got != 0 {
		t.Errorf("requests = %d, want 0", got)
	}
}
