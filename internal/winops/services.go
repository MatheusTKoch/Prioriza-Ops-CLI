package winops

import (
	"context"
	"fmt"
	"strings"
	"time"
)

const (
	StateRunning = "RUNNING"
	StateStopped = "STOPPED"
	StateUnknown = "UNKNOWN"
)

// QueryService returns the STATE of a Windows service. exists is false when sc query fails.
func QueryService(ctx context.Context, cmd Commander, name string) (state string, exists bool, err error) {
	res, runErr := cmd.Run(ctx, "sc", []string{"query", name}, Options{})
	if runErr != nil {
		return "", false, nil
	}
	return parseServiceState(Combined(res)), true, nil
}

func parseServiceState(output string) string {
	upper := strings.ToUpper(output)
	switch {
	case strings.Contains(upper, "RUNNING"):
		return StateRunning
	case strings.Contains(upper, "STOPPED"):
		return StateStopped
	case strings.Contains(upper, "STOP_PENDING"):
		return "STOP_PENDING"
	case strings.Contains(upper, "START_PENDING"):
		return "START_PENDING"
	default:
		return StateUnknown
	}
}

// ServiceRunning reports whether the named service exists and is RUNNING.
func ServiceRunning(ctx context.Context, cmd Commander, name string) (bool, error) {
	state, exists, err := QueryService(ctx, cmd, name)
	if err != nil {
		return false, err
	}
	return exists && state == StateRunning, nil
}

// StopService stops a service with net stop. The caller decides whether failure is fatal.
func StopService(ctx context.Context, cmd Commander, name string) (Result, error) {
	return cmd.Run(ctx, "net", []string{"stop", name}, Options{})
}

// StartService starts a service with net start.
func StartService(ctx context.Context, cmd Commander, name string) (Result, error) {
	return cmd.Run(ctx, "net", []string{"start", name}, Options{})
}

// SCStop stops a service with sc stop.
func SCStop(ctx context.Context, cmd Commander, name string) (Result, error) {
	return cmd.Run(ctx, "sc", []string{"stop", name}, Options{})
}

// SCDelete deletes a service with sc delete.
func SCDelete(ctx context.Context, cmd Commander, name string) (Result, error) {
	return cmd.Run(ctx, "sc", []string{"delete", name}, Options{})
}

// SCConfigStart sets the service start type. startType is disabled or auto.
func SCConfigStart(ctx context.Context, cmd Commander, name, startType string) (Result, error) {
	return cmd.Run(ctx, "sc", []string{"config", name, "start=", startType}, Options{})
}

// WaitUntilStopped polls sc query until the service is stopped or missing.
func WaitUntilStopped(ctx context.Context, cmd Commander, name string, attempts int) error {
	if attempts <= 0 {
		attempts = 10
	}
	for i := 0; i < attempts; i++ {
		state, exists, err := QueryService(ctx, cmd, name)
		if err != nil {
			return err
		}
		if !exists || state == StateStopped {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
	state, exists, _ := QueryService(ctx, cmd, name)
	if !exists {
		return nil
	}
	return fmt.Errorf("serviço %s não parou (estado atual: %s)", name, state)
}
