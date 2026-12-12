package studioapp

func validProjectCameraMode(mode string) bool {
	switch mode {
	case "follow", "firstPerson", "topDown", "fixed":
		return true
	default:
		return false
	}
}
