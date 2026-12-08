package clitest_test

import (
	"strings"
	"testing"

	"gotest.tools/v3/assert"

	"github.com/circleci-functions/setup-java/internal/testing/fakejdk"
	"github.com/circleci-functions/setup-java/javadist"
)

func TestCLI_Install_SetsOutputs(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		version string
		jdkDir  string
	}{
		{name: "major", args: []string{"--java-version", "21"}, version: "21.0.6+7", jdkDir: "temurin-jdk-21.0.6_7-"},
		{name: "exact build", args: []string{"--java-version", "21.0.5+11"}, version: "21.0.5+11", jdkDir: "temurin-jdk-21.0.5_11-"},
		{name: "range", args: []string{"--java-version", ">=17 <25"}, version: "21.0.6+7", jdkDir: "temurin-jdk-21.0.6_7-"},
		{name: "several, the last is the default", args: []string{"--java-version", "17,21"}, version: "21.0.6+7", jdkDir: "temurin-jdk-21.0.6_7-"},
		{name: "not the default, the last installed", args: []string{"--java-version", "17,21", "--make-default-jdk=false"}, version: "21.0.6+7", jdkDir: "temurin-jdk-21.0.6_7-"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			out, err := f.install(t, append(tc.args, "--distribution", "temurin")...)
			assert.NilError(t, err, "output: %s", out)

			got := f.s.Cache.Outputs()
			assert.Equal(t, got["version"], tc.version)
			assert.Equal(t, got["distribution"], "temurin")
			home, _ := got["java-home"].(string)
			assert.Assert(t, strings.HasPrefix(home, f.s.InstallDir), "java-home %q", home)
			assert.Assert(t, strings.Contains(home, tc.jdkDir), "java-home %q", home)
			if !strings.Contains(strings.Join(tc.args, " "), "--make-default-jdk=false") {
				assert.Equal(t, home, f.exported(t, "JAVA_HOME"))
			}
			assert.Equal(t, len(got), 3)
		})
	}
}

func TestCLI_Install_SetsOutputsForJdkFile(t *testing.T) {
	host, err := javadist.Host("")
	assert.NilError(t, err)
	archive := writeFile(t, "jdk.tar.gz", string(fakejdk.Archive(fakejdk.Build{
		Version: ver(21, 5, 11), Package: "jdk", Platform: host,
	})))

	f := newFixture(t)
	out, err := f.install(t, "--distribution", "jdkfile", "--jdk-file", archive, "--java-version", "21")
	assert.NilError(t, err, "output: %s", out)

	got := f.s.Cache.Outputs()
	assert.Equal(t, got["version"], "21.0.5+11", "the build the archive holds, not the 21 asked for")
	assert.Equal(t, got["distribution"], "jdkfile")
	assert.Equal(t, got["java-home"], f.exported(t, "JAVA_HOME"))
}

func TestCLI_Install_SetsNoOutputsOnFailure(t *testing.T) {
	f := newFixture(t)
	f.srv.Corrupt()
	_, err := f.install(t, "--distribution", "temurin", "--java-version", "21")
	assert.Assert(t, err != nil)
	assert.Equal(t, len(f.s.Cache.Outputs()), 0)
}
