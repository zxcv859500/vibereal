package studioapp

import "testing"

// Existing scene assertions must fail at the actual resolution error instead of
// silently comparing an incomplete authored scene after prefab support.
func mustProjectView(t testing.TB, project GameProject, levelID string) Scene {
	t.Helper()
	scene, err := project.view(levelID)
	if err != nil {
		t.Fatal(err)
	}
	return scene
}

func mustProjectFunctionUsage(t testing.TB, project GameProject) []projectFunctionUsage {
	t.Helper()
	usage, err := project.functionUsage()
	if err != nil {
		t.Fatal(err)
	}
	return usage
}
