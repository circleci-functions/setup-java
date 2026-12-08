package main

import (
	"context"
	"testing"

	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"

	"github.com/circleci-functions/toolkit/functionyaml"
	"github.com/circleci-functions/toolkit/sdk/sdktest"
)

func TestSetOutputs(t *testing.T) {
	srv := sdktest.NewServer(t)
	j := jdk{version: "21.0.5+11", home: "/home/circleci/.cache/setup-java/temurin-jdk-21.0.5_11-linux-x64-glibc"}

	assert.NilError(t, setOutputs(context.Background(), srv.Client(), "temurin", j))

	assert.Check(t, cmp.DeepEqual(srv.Outputs(), map[string]any{
		"version":      "21.0.5+11",
		"java-home":    "/home/circleci/.cache/setup-java/temurin-jdk-21.0.5_11-linux-x64-glibc",
		"distribution": "temurin",
	}))
}

func TestOutputsAreValid(t *testing.T) {
	err := functionyaml.Validate(functionyaml.Descriptor{Name: "setup-java", Outputs: outputs})
	assert.NilError(t, err)
}

func TestSetOutputsAreDeclared(t *testing.T) {
	srv := sdktest.NewServer(t)
	assert.NilError(t, setOutputs(context.Background(), srv.Client(), "temurin", jdk{version: "21", home: "/jdk"}))

	declared := map[string]bool{}
	for _, o := range outputs {
		declared[o.Name] = true
	}
	for name := range srv.Outputs() {
		assert.Check(t, declared[name], "output %q is set but not declared", name)
	}
}

func TestSetOutput_OutputsUnavailable(t *testing.T) {
	srv := sdktest.NewServer(t)
	srv.RefuseOutputs()

	err := setOutput(context.Background(), srv.Client(), outputs[0].Name, "value")
	assert.NilError(t, err)
	assert.Check(t, cmp.Len(srv.Outputs(), 0))
}
