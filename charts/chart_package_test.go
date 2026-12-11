package charts_test

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
)

const packageScript = "hack/package-chart.sh"

// TestChartPackage verifies what the CI publishes: the versions and image it is asked for and the
// source repository, without touching the tracked chart.
func TestChartPackage(t *testing.T) {
	requireHelm(t)
	tracked := func() (files []string) {
		for _, name := range []string{"Chart.yaml", "values.yaml"} {
			content, err := os.ReadFile(filepath.Join("noe", name))
			require.NoError(t, err)
			files = append(files, string(content))
		}
		return files
	}
	before := tracked()

	dir := t.TempDir()
	image := "ghcr.io/runetes/noe:1.2.3"
	out, err := exec.Command("../"+packageScript, "1.2.3", "1.2.3", image, dir).CombinedOutput()
	require.NoError(t, err, string(out))
	assert.Equal(t, before, tracked())
	pkg := filepath.Join(dir, "noe-1.2.3.tgz")

	var metadata struct {
		Version    string   `json:"version"`
		AppVersion string   `json:"appVersion"`
		Sources    []string `json:"sources"`
	}
	require.NoError(t, utilyaml.Unmarshal(helmOutput(t, "show", "chart", pkg), &metadata))
	assert.Equal(t, "1.2.3", metadata.Version)
	assert.Equal(t, "1.2.3", metadata.AppVersion)
	assert.Equal(t, []string{"https://github.com/runetes/noe"}, metadata.Sources)

	assert.Equal(t, image, deploymentImage(t, helmOutput(t, "template", "test", pkg)))
}

// A commit SHA made of digits only must stay a string.
func TestChartPackageKeepsNumericTag(t *testing.T) {
	requireHelm(t)
	dir := t.TempDir()
	image := "registry.example.com:5000/team/noe:0123456"
	out, err := exec.Command("../"+packageScript, "0.0.0-latest", "0123456", image, dir).CombinedOutput()
	require.NoError(t, err, string(out))

	assert.Equal(t, image, deploymentImage(t, helmOutput(t, "template", "test", filepath.Join(dir, "noe-0.0.0-latest.tgz"))))
}

// A chart whose default image can't be set must not be published with another commit's image.
func TestChartPackageFailsWithoutImageRegistry(t *testing.T) {
	assertPackageFails(t, "image:\n  repository: runetes/noe\n  tag: latest\n", "image.registry")
}

func TestChartPackageFailsWithoutImageRepository(t *testing.T) {
	assertPackageFails(t, "image:\n  registry: ghcr.io\n  tag: latest\n", "image.repository")
}

// A tag key of another block is not the image's.
func TestChartPackageFailsWithoutImageTag(t *testing.T) {
	assertPackageFails(t, "image:\n  registry: ghcr.io\n  repository: runetes/noe\nother:\n  tag: latest\n", "image.tag")
}

func assertPackageFails(t *testing.T, values, missing string) {
	t.Helper()
	root := t.TempDir()
	script, err := os.ReadFile("../" + packageScript)
	require.NoError(t, err)
	chart := filepath.Join(root, "charts", "noe")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "hack"), 0o750))
	require.NoError(t, os.MkdirAll(chart, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, packageScript), script, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(chart, "values.yaml"), []byte(values), 0o600))

	out, err := exec.Command(filepath.Join(root, packageScript), "1.2.3", "1.2.3", "ghcr.io/runetes/noe:1.2.3", t.TempDir()).CombinedOutput()
	require.Error(t, err)
	assert.Contains(t, string(out), missing+" not found")
}

func requireHelm(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("helm"); err != nil {
		t.Skip("helm not installed")
	}
}

func deploymentImage(t *testing.T, manifests []byte) string {
	t.Helper()
	decoder := utilyaml.NewYAMLOrJSONDecoder(bytes.NewReader(manifests), 4096)
	for {
		var deployment appsv1.Deployment
		err := decoder.Decode(&deployment)
		require.NotEqual(t, io.EOF, err, "no Deployment rendered")
		require.NoError(t, err)
		if deployment.Kind == "Deployment" {
			return deployment.Spec.Template.Spec.Containers[0].Image
		}
	}
}

func helmOutput(t *testing.T, args ...string) []byte {
	t.Helper()
	out, err := exec.Command("helm", args...).Output()
	require.NoError(t, err)
	return out
}
