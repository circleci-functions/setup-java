package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/circleci-functions/toolkit/functionyaml"
	"github.com/circleci-functions/toolkit/sdk"
)

// outputs are the values the install command hands to later steps in the job,
// read with ${{ steps.<id>.outputs.<name> }}. They describe the last JDK
// installed.
var outputs = []functionyaml.Output{
	{Name: "version", Type: "string", Description: "The exact JDK version installed, such as 21.0.5+11, not the version asked for."},
	{Name: "java-home", Type: "string", Description: "The home directory of the last JDK installed."},
}

// setOutputs sets the outputs for j. A run
// outside a job is not an error.
func setOutputs(ctx context.Context, client *sdk.Client, j jdk) error {
	values := []struct {
		name  string
		value string
	}{
		{"version", j.version},
		{"java-home", j.home},
	}
	for _, v := range values {
		if err := setOutput(ctx, client, v.name, v.value); err != nil {
			return err
		}
	}
	return nil
}

func setOutput(ctx context.Context, client *sdk.Client, name string, value any) error {
	err := client.SetOutput(ctx, name, value)
	if err != nil && !errors.Is(err, sdk.ErrNoServer) && !errors.Is(err, sdk.ErrOutputsUnavailable) {
		return fmt.Errorf("set output %s: %w", name, err)
	}
	return nil
}
