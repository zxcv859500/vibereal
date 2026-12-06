package enginewire

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"vibereal.studio/editor/internal/gameuipng"
)

type GameUIViewport struct {
	Width    float64 `json:"width"`
	Height   float64 `json:"height"`
	Revision uint64  `json:"revision"`
}

// GameUIStart is immutable for one visit/resource generation. PNG carriers and
// compiled actions each have exactly one owner: UI and lifecycle.behavior.
type GameUIStart struct {
	Version    int                        `json:"version"`
	UI         json.RawMessage            `json:"ui"`
	ImageSizes map[string]GameUIImageSize `json:"imageSizes"`
	Phase      string                     `json:"phase"`
	Viewport   GameUIViewport             `json:"viewport"`
	GameState  map[string]json.RawMessage `json:"gameState"`
}
type UICommand struct {
	Version int             `json:"version"`
	Type    string          `json:"type"`
	Command json.RawMessage `json:"command"`
}
type UIViewport struct {
	Version          int     `json:"version"`
	Type             string  `json:"type"`
	VisitEpoch       string  `json:"visitEpoch"`
	ResourceRevision uint64  `json:"resourceRevision"`
	ViewportRevision uint64  `json:"viewportRevision"`
	Width            float64 `json:"width"`
	Height           float64 `json:"height"`
}
type uiCommandValue struct {
	Seq                                       int64
	VisitEpoch                                string
	ResourceRevision, Frame, ViewportRevision uint64
	Kind, ScreenID, NodeID, Intent            string
	X, Y                                      float64
}
type uiScreen struct {
	ID, Name, Role, Root string
	Modal                bool
	Levels               []string
	Nodes                []json.RawMessage
}
type uiRuntimeState struct {
	start                   GameUIStart
	screens                 []uiScreen
	levelID                 string
	phase                   string
	failure                 string
	transition              json.RawMessage
	frame, viewportRevision uint64
	processed, registered   int64
	commands, receipts      map[int64]json.RawMessage
	viewports               map[uint64]GameUIViewport
	latestViewport          uint64
	restoredPhasePending    bool
}

func uiRuntimeError() error {
	return errors.New("게임 UI 통신의 자료·순서·방문·표시 계약을 확인하세요.")
}
func uiPhase(s string) bool { return slices.Contains([]string{"title", "playing", "paused"}, s) }
func uiIntent(s string) bool {
	return slices.Contains([]string{"newGame", "pause", "resume", "restart", "returnToTitle"}, s)
}
func uiViewportValid(v GameUIViewport) bool {
	return uiFinite(v.Width, 1, 16384) && uiFinite(v.Height, 1, 16384) && v.Revision > 0 && v.Revision <= MaxSequence
}
func uiStrict(raw []byte, allowed, required string) (map[string]json.RawMessage, error) {
	if _, err := PayloadJSON(raw); err != nil {
		return nil, err
	}
	return Object(raw, allowed, required)
}

func ParseUICommand(raw []byte) (UICommand, error) {
	var value UICommand
	if len(raw) > MaxInputBytes {
		return value, uiRuntimeError()
	}
	if _, err := uiStrict(raw, "version type command", "version type command"); err != nil {
		return value, err
	}
	if json.Unmarshal(raw, &value) != nil || value.Version != Version || value.Type != "uiCommand" {
		return value, uiRuntimeError()
	}
	_, err := parseUICommandValue(value.Command)
	return value, err
}
func parseUICommandValue(raw []byte) (uiCommandValue, error) {
	var value uiCommandValue
	if len(raw) > MaxInputBytes {
		return value, uiRuntimeError()
	}
	f, err := uiStrict(raw, "seq visitEpoch resourceRevision frame viewportRevision kind screenId nodeId x y intent", "seq visitEpoch resourceRevision frame viewportRevision kind")
	if err != nil {
		return value, err
	}
	if json.Unmarshal(raw, &value) != nil || value.Seq < 1 || value.Seq > MaxSequence || !ValidID(value.VisitEpoch) || value.ResourceRevision < 1 || value.ResourceRevision > MaxSequence || value.Frame < 1 || value.Frame > MaxSequence || value.ViewportRevision < 1 || value.ViewportRevision > MaxSequence {
		return value, uiRuntimeError()
	}
	if value.Kind == "activate" {
		if len(f) != 10 || !ValidID(value.ScreenID) || !ValidID(value.NodeID) {
			return value, uiRuntimeError()
		}
		for _, key := range []string{"x", "y"} {
			var n *float64
			if json.Unmarshal(f[key], &n) != nil || n == nil || !uiFinite(*n, -math.MaxFloat64, math.MaxFloat64) {
				return value, uiRuntimeError()
			}
		}
	} else if value.Kind != "intent" || len(f) != 7 || !uiIntent(value.Intent) {
		return value, uiRuntimeError()
	}
	return value, nil
}
func ParseUIViewport(raw []byte) (UIViewport, error) {
	var value UIViewport
	if len(raw) > MaxInputBytes {
		return value, uiRuntimeError()
	}
	if _, err := uiStrict(raw, "version type visitEpoch resourceRevision viewportRevision width height", "version type visitEpoch resourceRevision viewportRevision width height"); err != nil {
		return value, err
	}
	if json.Unmarshal(raw, &value) != nil || value.Version != Version || value.Type != "uiViewport" || !ValidID(value.VisitEpoch) || value.ResourceRevision < 1 || value.ResourceRevision > MaxSequence || !uiViewportValid(GameUIViewport{value.Width, value.Height, value.ViewportRevision}) {
		return value, uiRuntimeError()
	}
	return value, nil
}

func parseGameUIStart(raw json.RawMessage, start Start, lifecycle *lifecycleStart) (*uiRuntimeState, error) {
	if len(raw) == 0 {
		if lifecycle != nil && lifecycle.programs != nil && lifecycle.programs.version == CompiledBehaviorVersion {
			return nil, uiRuntimeError()
		}
		return nil, nil
	}
	if start.ResourceRevision > MaxSequence || len(raw) > MaxUIStartBytes || lifecycle == nil || lifecycle.programs == nil || lifecycle.programs.version != CompiledBehaviorVersion {
		return nil, uiRuntimeError()
	}
	f, err := uiStrict(raw, "version ui imageSizes phase viewport gameState", "version ui imageSizes phase viewport gameState")
	if err != nil {
		return nil, err
	}
	var value GameUIStart
	if json.Unmarshal(raw, &value) != nil || value.Version != RuntimeUIVersion || !uiPhase(value.Phase) || !uiViewportValid(value.Viewport) {
		return nil, uiRuntimeError()
	}
	if _, err := Object(f["viewport"], "width height revision", "width height revision"); err != nil {
		return nil, err
	}
	if err := ValidateGameUIProjectionVariables(value.GameState); err != nil {
		return nil, err
	}
	for key := range value.GameState {
		if !strings.HasPrefix(key, "game:") {
			return nil, uiRuntimeError()
		}
	}
	// The common projection parser owns the UI header and image metadata shape.
	job := GameUIProjectionJob{Kind: "gameUIProjection", UI: value.UI, ScreenID: "wire_catalog", Width: value.Viewport.Width, Height: value.Viewport.Height, Variables: map[string]json.RawMessage{}, ImageSizes: value.ImageSizes}
	encoded, _ := json.Marshal(job)
	if _, err := ParseGameUIProjectionJob(encoded); err != nil {
		return nil, err
	}
	var catalog struct {
		Version int
		Images  []struct{ ID, PNG string }
		Screens []json.RawMessage
	}
	_ = json.Unmarshal(value.UI, &catalog)
	for _, image := range catalog.Images {
		info, err := gameuipng.Inspect(image.PNG)
		size := value.ImageSizes[image.ID]
		if err != nil || info.Width != size.Width || info.Height != size.Height || info.FileBytes != size.FileBytes || info.RGBABytes != size.RGBABytes {
			return nil, uiRuntimeError()
		}
	}
	u := &uiRuntimeState{start: value, levelID: lifecycle.context.levelID, phase: value.Phase, transition: json.RawMessage("null"), commands: map[int64]json.RawMessage{}, receipts: map[int64]json.RawMessage{}, viewports: map[uint64]GameUIViewport{value.Viewport.Revision: value.Viewport}, latestViewport: value.Viewport.Revision, restoredPhasePending: start.RestoreCandidate != nil}
	seen, expected := map[string]bool{}, map[string]bool{}
	totalNodes, title := 0, false
	for _, rawScreen := range catalog.Screens {
		if _, err := Object(rawScreen, "id name role modal levels root nodes", "id name role modal levels root nodes"); err != nil {
			return nil, err
		}
		var screen uiScreen
		if json.Unmarshal(rawScreen, &screen) != nil || !ValidID(screen.ID) || !ValidID(screen.Root) || seen[screen.ID] || strings.TrimSpace(screen.Name) == "" || utf8.RuneCountInString(screen.Name) > 80 || !slices.Contains([]string{"title", "hud", "pause", "overlay"}, screen.Role) || screen.Levels == nil || !idList(mustUIField(rawScreen, "levels"), nil, 256) || len(screen.Nodes) < 1 || len(screen.Nodes) > 256 {
			return nil, uiRuntimeError()
		}
		seen[screen.ID] = true
		totalNodes += len(screen.Nodes)
		if totalNodes > 512 {
			return nil, uiRuntimeError()
		}
		applies := len(screen.Levels) == 0 || slices.Contains(screen.Levels, u.levelID)
		if applies && screen.Role == "title" {
			title = true
		}
		nodes := map[string]bool{}
		for _, rawNode := range screen.Nodes {
			n, err := Object(rawNode, "", "id type parent")
			if err != nil {
				return nil, err
			}
			var id, kind string
			_ = json.Unmarshal(n["id"], &id)
			_ = json.Unmarshal(n["type"], &kind)
			if !ValidID(id) || nodes[id] {
				return nil, uiRuntimeError()
			}
			nodes[id] = true
			if click, exists := n["onClick"]; exists {
				if catalog.Version != 2 || kind != "button" {
					return nil, uiRuntimeError()
				}
				c, err := Object(click, "kind intent actions", "kind")
				if err != nil {
					return nil, err
				}
				var tag, intent string
				_ = json.Unmarshal(c["kind"], &tag)
				_ = json.Unmarshal(c["intent"], &intent)
				if tag == "intent" {
					if len(c) != 2 || !uiIntent(intent) {
						return nil, uiRuntimeError()
					}
				} else if tag == "actions" {
					a, err := lifecycleArray(c["actions"], 16)
					if err != nil || len(c) != 2 || len(a) == 0 {
						return nil, uiRuntimeError()
					}
					if applies {
						expected[screen.ID+"/"+id] = true
					}
				} else {
					return nil, uiRuntimeError()
				}
			}
		}
		u.screens = append(u.screens, screen)
	}
	if value.Phase == "title" && !title {
		return nil, uiRuntimeError()
	}
	if len(expected) != len(lifecycle.programs.uiActions) {
		return nil, uiRuntimeError()
	}
	for key := range expected {
		if !lifecycle.programs.uiActions[key] {
			return nil, uiRuntimeError()
		}
	}
	return u, nil
}
func mustUIField(raw json.RawMessage, key string) json.RawMessage {
	var f map[string]json.RawMessage
	_ = json.Unmarshal(raw, &f)
	return f[key]
}

// Registration and validation are a single serialized protocol state machine.
// The host calls these under its session mutex; the child uses its VM goroutine.
func (v *FrameValidator) RegisterUICommand(raw json.RawMessage) error {
	if v == nil || v.ui == nil {
		return uiRuntimeError()
	}
	command, err := parseUICommandValue(raw)
	if err != nil {
		return err
	}
	u := v.ui
	if command.Seq <= u.registered {
		if old := u.commands[command.Seq]; old == nil || !uiJSONEqual(old, raw) {
			return uiRuntimeError()
		}
		return nil
	}
	if command.Seq != u.registered+1 || u.registered-u.processed >= 64 {
		return uiRuntimeError()
	}
	canonical, err := PayloadJSON(raw)
	if err != nil {
		return err
	}
	u.commands[command.Seq] = canonical
	u.registered = command.Seq
	return nil
}
func (v *FrameValidator) RegisterUIViewport(value UIViewport) error {
	if v == nil || v.ui == nil {
		return uiRuntimeError()
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if _, err := ParseUIViewport(raw); err != nil {
		return err
	}
	u := v.ui
	if value.VisitEpoch != v.visitEpoch || value.ResourceRevision != v.resourceRevision {
		return uiRuntimeError()
	}
	viewport := GameUIViewport{value.Width, value.Height, value.ViewportRevision}
	if old, exists := u.viewports[viewport.Revision]; exists {
		if old != viewport {
			return uiRuntimeError()
		}
		return nil
	}
	if viewport.Revision <= u.latestViewport || len(u.viewports) >= 65 {
		return uiRuntimeError()
	}
	u.viewports[viewport.Revision] = viewport
	u.latestViewport = viewport.Revision
	return nil
}

func parseUITransition(raw json.RawMessage, seq int64) error {
	f, err := Object(raw, "intent seq portal", "intent seq")
	if err != nil {
		return err
	}
	var value struct {
		Intent string
		Seq    int64
	}
	if json.Unmarshal(raw, &value) != nil || value.Seq != seq {
		return uiRuntimeError()
	}
	if value.Intent == "portal" {
		if len(f) != 3 {
			return uiRuntimeError()
		}
		p, err := Object(f["portal"], "levelId actorId", "levelId")
		if err != nil {
			return err
		}
		for _, rawID := range p {
			if _, err := registryID(rawID); err != nil {
				return err
			}
		}
	} else if len(f) != 2 || !slices.Contains([]string{"newGame", "restart", "returnToTitle"}, value.Intent) {
		return uiRuntimeError()
	}
	return nil
}
func parseUIAck(raw json.RawMessage) (map[string]json.RawMessage, error) {
	if len(raw) > MaxUIAckBytes {
		return nil, uiRuntimeError()
	}
	f, err := uiStrict(raw, "seq visitEpoch status phase reason message transition", "seq visitEpoch status phase")
	if err != nil {
		return nil, err
	}
	var value struct {
		Seq                                        int64
		VisitEpoch, Status, Phase, Reason, Message string
	}
	if json.Unmarshal(raw, &value) != nil || value.Seq < 1 || value.Seq > MaxSequence || !ValidID(value.VisitEpoch) || !uiPhase(value.Phase) {
		return nil, uiRuntimeError()
	}
	switch value.Status {
	case "applied":
		if len(f) != 4 {
			return nil, uiRuntimeError()
		}
	case "rejected":
		if len(f) != 5 || !slices.Contains([]string{"staleVisit", "failedVisit", "transitionPending", "staleDisplay", "notAnActiveButton", "noAction", "notPlaying", "notPaused", "notTitle", "alreadyTitle"}, value.Reason) {
			return nil, uiRuntimeError()
		}
	case "failed":
		if len(f) != 5 || value.Message == "" || utf8.RuneCountInString(value.Message) > 1024 {
			return nil, uiRuntimeError()
		}
	case "transition":
		if len(f) != 5 {
			return nil, uiRuntimeError()
		}
		if err := parseUITransition(f["transition"], value.Seq); err != nil {
			return nil, err
		}
	default:
		return nil, uiRuntimeError()
	}
	return f, nil
}

func (v *FrameValidator) ValidateUIAck(raw json.RawMessage) error {
	if v == nil || v.ui == nil {
		return uiRuntimeError()
	}
	f, err := parseUIAck(raw)
	if err != nil {
		return err
	}
	var value struct {
		Seq                                        int64
		VisitEpoch, Status, Phase, Reason, Message string
	}
	_ = json.Unmarshal(raw, &value)
	u := v.ui
	if value.VisitEpoch != v.visitEpoch {
		return uiRuntimeError()
	}
	if value.Seq <= u.processed {
		if old := u.receipts[value.Seq]; old == nil || !uiJSONEqual(old, raw) {
			return uiRuntimeError()
		}
		return nil
	}
	commandRaw := u.commands[value.Seq]
	if value.Seq != u.processed+1 || commandRaw == nil {
		return uiRuntimeError()
	}
	command, _ := parseUICommandValue(commandRaw)
	stale := command.VisitEpoch != v.visitEpoch || command.ResourceRevision != v.resourceRevision
	if stale && (value.Status != "rejected" || value.Reason != "staleVisit") || !stale && value.Status == "rejected" && value.Reason == "staleVisit" {
		return uiRuntimeError()
	}
	if !stale && u.failure != "" && (value.Status != "rejected" || value.Reason != "failedVisit") {
		return uiRuntimeError()
	}
	if !stale && u.failure == "" && !bytes.Equal(u.transition, []byte("null")) && (value.Status != "rejected" || value.Reason != "transitionPending") {
		return uiRuntimeError()
	}
	if value.Status == "rejected" && value.Phase != u.phase {
		return uiRuntimeError()
	}
	intent, actions := u.commandAction(command)
	expectedPhase := u.phase
	if intent == "pause" && u.phase == "playing" {
		expectedPhase = "paused"
	}
	if intent == "resume" && u.phase == "paused" {
		expectedPhase = "playing"
	}
	if value.Status == "applied" {
		if !actions && intent != "pause" && intent != "resume" || intent == "pause" && u.phase != "playing" || intent == "resume" && u.phase != "paused" || value.Phase != expectedPhase {
			return uiRuntimeError()
		}
	}
	if value.Status == "failed" && ((!actions && intent == "") || value.Phase != expectedPhase) {
		return uiRuntimeError()
	}
	if value.Status == "transition" {
		var transition struct{ Intent string }
		_ = json.Unmarshal(f["transition"], &transition)
		if value.Phase != u.phase || transition.Intent == "portal" && !actions || transition.Intent != "portal" && transition.Intent != intent || intent == "newGame" && u.phase != "title" || (intent == "restart" || intent == "returnToTitle") && u.phase == "title" {
			return uiRuntimeError()
		}
	}
	canonical, err := PayloadJSON(raw)
	if err != nil {
		return err
	}
	// Only the validated receipt advances command state; frame state is separate.
	u.processed = value.Seq
	u.phase = value.Phase
	u.receipts[value.Seq] = canonical
	if value.Status == "failed" {
		u.failure = value.Message
	}
	if value.Status == "transition" {
		u.transition = bytes.Clone(f["transition"])
	}
	if value.Seq > 64 {
		delete(u.receipts, value.Seq-64)
		delete(u.commands, value.Seq-64)
	}
	return nil
}

func (u *uiRuntimeState) commandAction(command uiCommandValue) (string, bool) {
	if command.Kind == "intent" {
		return command.Intent, false
	}
	for _, screen := range u.screens {
		if screen.ID != command.ScreenID || len(screen.Levels) > 0 && !slices.Contains(screen.Levels, u.levelID) {
			continue
		}
		for _, raw := range screen.Nodes {
			var node struct {
				ID, Type string
				OnClick  *struct{ Kind, Intent string }
			}
			_ = json.Unmarshal(raw, &node)
			if node.ID == command.NodeID && node.Type == "button" && node.OnClick != nil {
				return node.OnClick.Intent, node.OnClick.Kind == "actions"
			}
		}
	}
	return "", false
}

func (u *uiRuntimeState) validateFrame(raw json.RawMessage, epoch string, resource uint64) error {
	if len(raw) > MaxUIFrameBytes {
		return uiRuntimeError()
	}
	f, err := uiStrict(raw, "version visitEpoch resourceRevision frame viewportRevision phase processedSeq transition failure blocksGameplay projections", "version visitEpoch resourceRevision frame viewportRevision phase processedSeq blocksGameplay projections")
	if err != nil {
		return err
	}
	if len(f) != 11 {
		return uiRuntimeError()
	}
	var value struct {
		Version                                   int
		VisitEpoch                                string
		ResourceRevision, Frame, ViewportRevision uint64
		Phase                                     string
		ProcessedSeq                              int64
		BlocksGameplay                            bool
		Projections                               []json.RawMessage
	}
	if json.Unmarshal(raw, &value) != nil {
		return uiRuntimeError()
	}
	if u.restoredPhasePending {
		if !uiPhase(value.Phase) {
			return uiRuntimeError()
		}
		u.phase = value.Phase
		u.restoredPhasePending = false
	}
	if value.Version != RuntimeUIVersion || value.VisitEpoch != epoch || value.ResourceRevision != resource || value.Frame <= u.frame || value.Frame > MaxSequence || value.ViewportRevision < u.viewportRevision || value.Phase != u.phase || value.ProcessedSeq != u.processed || value.Projections == nil {
		return uiRuntimeError()
	}
	viewport, ok := u.viewports[value.ViewportRevision]
	if !ok {
		return uiRuntimeError()
	}
	if !uiJSONEqual(f["transition"], u.transition) {
		return uiRuntimeError()
	}
	if u.failure == "" {
		if !bytes.Equal(bytes.TrimSpace(f["failure"]), []byte("null")) {
			return uiRuntimeError()
		}
	} else {
		var failure string
		if json.Unmarshal(f["failure"], &failure) != nil || failure != u.failure {
			return uiRuntimeError()
		}
	}
	roles := []string{"hud", "overlay"}
	if u.phase == "title" {
		roles = []string{"title", "overlay"}
	} else if u.phase == "paused" {
		roles = []string{"hud", "pause", "overlay"}
	}
	active := []uiScreen{}
	blocked := u.phase != "playing" || u.failure != "" || !bytes.Equal(u.transition, []byte("null"))
	for _, role := range roles {
		for _, s := range u.screens {
			if s.Role == role && (len(s.Levels) == 0 || slices.Contains(s.Levels, u.levelID)) {
				active = append(active, s)
				blocked = blocked || s.Modal
			}
		}
	}
	if value.BlocksGameplay != blocked || len(value.Projections) != len(active) {
		return uiRuntimeError()
	}
	for i, s := range active {
		job := GameUIProjectionJob{Kind: "gameUIProjection", UI: u.start.UI, ScreenID: s.ID, Width: viewport.Width, Height: viewport.Height, Variables: map[string]json.RawMessage{}, ImageSizes: u.start.ImageSizes}
		if _, err := ParseGameUIProjection(value.Projections[i], job); err != nil {
			return err
		}
	}
	u.frame = value.Frame
	u.viewportRevision = value.ViewportRevision
	// Prune only after full validation. The state is a trial copy owned by Validate.
	u.viewports = cloneUIMap(u.viewports)
	for revision := range u.viewports {
		if revision < value.ViewportRevision {
			delete(u.viewports, revision)
		}
	}
	return nil
}
func cloneUIMap[K comparable, V any](old map[K]V) map[K]V {
	next := make(map[K]V, len(old))
	for k, v := range old {
		next[k] = v
	}
	return next
}
