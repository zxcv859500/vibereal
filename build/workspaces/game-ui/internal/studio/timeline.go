package studioapp

import "slices"

const (
	logicMaxWaitSeconds = 600
	logicMaxTasks       = 128
	logicMaxTweens      = 128
)

func timelineAction(kind string) bool {
	return slices.Contains([]string{"wait", "startTask", "cancelTask", "tweenMove", "tweenRotate"}, kind)
}

// Tweening writes authored local transforms. Controllers and dynamic bodies
// have independent ownership; static and kinematic colliders follow this channel.
func (o Object) tweenable() bool {
	profile, ok := actorProfileFor(o.Type)
	return ok && profile.CanTween &&
		!o.controlled() && (o.Body == nil || o.Body.Kind == "static") &&
		(o.Components == nil || o.Components.Collider == nil || o.Components.Collider.Kind == "static" || o.Components.Collider.Kind == "kinematic")
}

// Shared definitions have no stored logic version. Detect their minimum outer
// project format without promoting the lower-version levels that call them.
func functionsUseTimeline(functions []LogicFunction) bool {
	for _, f := range functions {
		for _, p := range f.Parameters {
			if slices.Contains(p.Requires, "tween") {
				return true
			}
		}
	}
	found := false
	_ = walkLogicActions(&GameplayLogic{Functions: functions}, func(a LogicAction) error {
		found = found || timelineAction(a.Type)
		return nil
	})
	return found
}
