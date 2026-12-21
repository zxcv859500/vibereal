package enginewire

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestStrictEnvelopesAndBoundaries(t *testing.T) {
	for _, raw := range []string{`{"version":2,"version":2}`, `{"version":2} {}`, `{"Version":2}`, `{"version":null}`, `{"version":2,"version type":1}`, `{"version":2,"nested":{"a":1,"a":2}}`} {
		if _, err := Object([]byte(raw), "version type nested", "version"); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	for _, test := range []struct {
		raw   string
		limit int
		ok    bool
	}{{"123\n", 4, true}, {"1234\n", 4, false}, {"123", 4, false}} {
		_, err := ReadLine(bufio.NewReaderSize(strings.NewReader(test.raw), 16), test.limit)
		if (err == nil) != test.ok {
			t.Fatalf("line %q: %v", test.raw, err)
		}
	}
	if _, err := ReadDocument(strings.NewReader("12345"), 4); err == nil {
		t.Fatal("oversize document")
	}
	var out bytes.Buffer
	if err := Write(&out, map[string]int{"a": 1}, 8); err != nil || out.String() != "{\"a\":1}\n" {
		t.Fatal(out.String(), err)
	}
	if err := Write(io.Discard, map[string]int{"a": 1}, 7); err == nil {
		t.Fatal("LF not counted")
	}
}

func TestHandshakeInputAndJobContracts(t *testing.T) {
	raw, _ := json.Marshal(ReadyMessage())
	if err := ValidateReady(raw); err != nil {
		t.Fatal(err)
	}
	old := ReadyMessage()
	old.ProjectVersion--
	bad, _ := json.Marshal(old)
	if ValidateReady(bad) == nil {
		t.Fatal("old project capability")
	}
	in := Input{Version: Version, Type: "input", InputState: InputState{Seq: 1, Keys: []string{"KeyE"}, Interact: 1}}
	raw, _ = json.Marshal(in)
	if _, err := ParseInput(raw, InputState{}); err != nil {
		t.Fatal(err)
	}
	for _, keys := range [][]string{{"KeyE", "KeyE"}, {"KeyW KeyA"}, {"unsupported"}} {
		v := in
		v.Keys = keys
		if ValidateInput(v.InputState, InputState{}) == nil {
			t.Fatal(keys)
		}
	}
	if ValidateInput(InputState{Seq: 2, Jump: 0}, InputState{Seq: 1, Jump: 1}) == nil {
		t.Fatal("counter reversal")
	}
	if ValidateInput(InputState{Seq: MaxSequence + 1}, InputState{}) == nil {
		t.Fatal("unsafe sequence")
	}
	command := &DebuggerCommand{Sequence: 1, Command: "step", Breakpoints: []string{"world/rule/openDoor#action:0"}}
	debugInput := InputState{Seq: 1, Debugger: command}
	if err := ValidateInput(debugInput, InputState{}); err != nil {
		t.Fatal("valid debugger command rejected", err)
	}
	if err := ValidateInput(InputState{Seq: 2, Debugger: command}, debugInput); err != nil {
		t.Fatal("identical command retry rejected", err)
	}
	changed := *command
	changed.Command = "resume"
	if err := ValidateInput(InputState{Seq: 2, Debugger: &changed}, debugInput); err == nil {
		t.Fatal("same debugger sequence changed command")
	}
	for _, bad := range []DebuggerCommand{
		{Sequence: 0, Command: "pause"},
		{Sequence: 1, Command: "execute"},
		{Sequence: 1, Command: "pause", Breakpoints: []string{"world/rule/bad key#action:0"}},
		{Sequence: 1, Command: "pause", Breakpoints: []string{"world/rule/r#0-then/action:0", "world/rule/r#0-then/action:0"}},
	} {
		if ValidateDebuggerCommand(bad) == nil {
			t.Fatalf("invalid debugger command accepted: %#v", bad)
		}
	}
	request := JobRequest{Version: Version, Type: "job", ID: "one", Request: json.RawMessage(`{"kind":"starter"}`)}
	raw, _ = json.Marshal(request)
	if _, err := ParseJob(raw); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseJob(append(raw, []byte(`{}`)...)); err == nil {
		t.Fatal("trailing job")
	}
	response, _ := json.Marshal(JobResult{Version: Version, Type: "jobResult", ID: "one", Result: json.RawMessage(`{"ok":true}`)})
	if _, err := ParseJobResult(response, "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseJobResult(response, "two"); err == nil {
		t.Fatal("wrong request ID")
	}
	if _, err := ParseJobResult([]byte(`{"version":2,"type":"jobResult","id":"one","result":{},"error":"bad"}`), "one"); err == nil {
		t.Fatal("result and error")
	}
	progress, _ := json.Marshal(JobProgress{Version: Version, Type: "jobProgress", ID: "one", Stage: "parse", Completed: 0, Total: 4})
	if _, err := ParseJobProgress(progress, "one"); err != nil {
		t.Fatal("valid progress", err)
	}
	for _, bad := range [][]byte{
		[]byte(`{"version":15,"type":"jobProgress","id":"two","stage":"parse","completed":0,"total":4}`),
		[]byte(`{"version":15,"type":"jobProgress","id":"one","stage":"unknown","completed":0,"total":4}`),
		[]byte(`{"version":15,"type":"jobProgress","id":"one","stage":"parse","completed":5,"total":4}`),
		[]byte(`{"version":15,"type":"jobProgress","id":"one","stage":"parse","completed":0,"total":4,"private":"secret"}`),
	} {
		if _, err := ParseJobProgress(bad, "one"); err == nil {
			t.Fatalf("accepted invalid progress: %s", bad)
		}
	}
}

func TestStartAndFrameValidation(t *testing.T) {
	start := Start{Version: Version, Type: "start", Scene: json.RawMessage(`{"objects":[{"id":"hero","body":{}}]}`), Colliders: []Collider{{ID: "hero", Half: []float64{1, 1, 1}, Offset: []float64{0, 0, 0}}}}
	raw, _ := json.Marshal(start)
	if _, err := ValidateStart(raw); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateStart(bytes.Replace(raw, []byte(`"half":[1,1,1]`), []byte(`"half":[null,1,1]`), 1)); err == nil {
		t.Fatal("null collider coordinate")
	}
	frame := `{"status":{"mode":"play","collected":0,"goal":0,"remaining":null,"message":""},"playTime":0,"poses":[{"id":"hero","p":[0,0,0],"q":[0,0,0,1],"matrix":[1,0,0,0,0,1,0,0,0,0,1,0,0,0,0,1]}],"hidden":[]}`
	ids := map[string]bool{"hero": true}
	if err := ValidateFrame([]byte(frame), ids); err != nil {
		t.Fatal(err)
	}
	trace := `{"version":1,"entries":[{"ruleId":"openDoor","event":{"type":"change","variable":"level:keyCount"},"result":"condition-fail","conditions":[{"variable":"level:keyCount","op":"gte","actual":"1","expected":"2","passed":false}],"truncated":false,"shortCircuited":true}]}`
	withTrace := strings.TrimSuffix(frame, "}") + `,"ruleTrace":` + trace + `}`
	if err := ValidateFrame([]byte(withTrace), ids); err != nil {
		t.Fatal("bounded rule trace rejected", err)
	}
	mismatchTrace := `{"version":2,"entries":[{"ruleId":"openDoor","event":{"type":"change","variable":"level:doorOpen"},"result":"event-mismatch","conditions":[],"truncated":false,"shortCircuited":false,"mismatch":{"reason":"variable","actual":"level:doorOpen","expected":"level:keyCount"}}]}`
	withMismatch := strings.TrimSuffix(frame, "}") + `,"ruleTrace":` + mismatchTrace + `}`
	if err := ValidateFrame([]byte(withMismatch), ids); err != nil {
		t.Fatal("versioned event filter mismatch rejected", err)
	}
	namedTrace := `{"version":3,"entries":[{"ruleId":"openDoor","name":"경비병 · 시야를 잃어 복귀","event":{"type":"update"},"result":"condition-fail","conditions":[],"truncated":false,"shortCircuited":false}]}`
	withName := strings.TrimSuffix(frame, "}") + `,"ruleTrace":` + namedTrace + `}`
	if err := ValidateFrame([]byte(withName), ids); err != nil {
		t.Fatal("version 3 named rule trace rejected", err)
	}
	longRuleName := strings.Repeat("😀", maxTraceRuleNameCodePoints)
	longRuleTrace := `{"version":3,"entries":[{"ruleId":"openDoor","name":"` + longRuleName + `","event":{"type":"update"},"result":"condition-pass","conditions":[],"truncated":false,"shortCircuited":false}]}`
	longRuleFrame := strings.TrimSuffix(frame, "}") + `,"ruleTrace":` + longRuleTrace + `}`
	if err := ValidateFrame([]byte(longRuleFrame), ids); err != nil {
		t.Fatal("maximum lowered Unicode rule name rejected", err)
	}
	for _, badNameTrace := range []string{
		`{"version":3,"entries":[{"ruleId":"openDoor","event":{"type":"update"},"result":"condition-pass","conditions":[],"truncated":false,"shortCircuited":false}]}`,
		strings.Replace(longRuleTrace, longRuleName, longRuleName+"😀", 1),
		strings.Replace(namedTrace, `"name":"경비병 · 시야를 잃어 복귀"`, `"name":"line\nbreak"`, 1),
	} {
		badNameFrame := strings.TrimSuffix(frame, "}") + `,"ruleTrace":` + badNameTrace + `}`
		if ValidateFrame([]byte(badNameFrame), ids) == nil {
			t.Fatal("invalid version 3 rule name accepted", badNameTrace)
		}
	}
	longKey := "entity:" + strings.Repeat("a", 64) + ":" + strings.Repeat("b", 64)
	longPreview := "entity:" + strings.Repeat("c", 64) + ":" + longKey
	longMismatchTrace := `{"version":2,"entries":[{"ruleId":"openDoor","event":{"type":"change","variable":"level:keyCount"},"result":"event-mismatch","conditions":[],"truncated":false,"shortCircuited":false,"mismatch":{"reason":"variable","actual":"` + longPreview + `","expected":"level:keyCount"}}]}`
	longMismatchFrame := strings.TrimSuffix(frame, "}") + `,"ruleTrace":` + longMismatchTrace + `}`
	if err := ValidateFrame([]byte(longMismatchFrame), ids); err != nil {
		t.Fatal("maximum instance-qualified variable preview rejected", err)
	}
	overlongMismatchTrace := strings.Replace(longMismatchTrace, longPreview, longPreview+"x", 1)
	overlongMismatchFrame := strings.TrimSuffix(frame, "}") + `,"ruleTrace":` + overlongMismatchTrace + `}`
	if ValidateFrame([]byte(overlongMismatchFrame), ids) == nil {
		t.Fatal("overlong instance-qualified variable preview accepted")
	}
	longSourcePreview := "액터 " + strings.Repeat("a", 64)
	longSourcePreview = string([]rune(longSourcePreview)[:40])
	longSourceTrace := `{"version":2,"entries":[{"ruleId":"openDoor","event":{"type":"enter"},"result":"event-mismatch","conditions":[],"truncated":false,"shortCircuited":false,"mismatch":{"reason":"source","actual":"` + longSourcePreview + `","expected":"액터 ready"}}]}`
	longSourceFrame := strings.TrimSuffix(frame, "}") + `,"ruleTrace":` + longSourceTrace + `}`
	if err := ValidateFrame([]byte(longSourceFrame), ids); err != nil {
		t.Fatal("maximum lifecycle source preview rejected", err)
	}
	overlongSourceTrace := strings.Replace(longSourceTrace, longSourcePreview, longSourcePreview+"a", 1)
	overlongSourceFrame := strings.TrimSuffix(frame, "}") + `,"ruleTrace":` + overlongSourceTrace + `}`
	if ValidateFrame([]byte(overlongSourceFrame), ids) == nil {
		t.Fatal("overlong lifecycle source preview accepted")
	}
	longUnicodeName := strings.Repeat("😀", 80)
	longUnicodePreview := "entity:" + strings.Repeat("e", 64) + ":" + longUnicodeName
	longUnicodeNameTrace := `{"version":2,"entries":[{"ruleId":"openDoor","event":{"type":"signal","name":"` + longUnicodeName + `"},"result":"event-mismatch","conditions":[],"truncated":false,"shortCircuited":false,"mismatch":{"reason":"name","actual":"` + longUnicodePreview + `","expected":"ready"}}]}`
	longUnicodeNameFrame := strings.TrimSuffix(frame, "}") + `,"ruleTrace":` + longUnicodeNameTrace + `}`
	if err := ValidateFrame([]byte(longUnicodeNameFrame), ids); err != nil {
		t.Fatal("maximum Unicode signal name and instance-qualified preview rejected", err)
	}
	overlongUnicodeNameTrace := strings.Replace(longUnicodeNameTrace, longUnicodePreview, longUnicodePreview+"x", 1)
	overlongUnicodeNameFrame := strings.TrimSuffix(frame, "}") + `,"ruleTrace":` + overlongUnicodeNameTrace + `}`
	if ValidateFrame([]byte(overlongUnicodeNameFrame), ids) == nil {
		t.Fatal("overlong instance-qualified Unicode signal preview accepted")
	}
	overlongEventName := strings.Repeat("😀", 80) + "x"
	overlongEventNameTrace := strings.Replace(longUnicodeNameTrace, longUnicodeName, overlongEventName, 2)
	overlongEventNameFrame := strings.TrimSuffix(frame, "}") + `,"ruleTrace":` + overlongEventNameTrace + `}`
	if ValidateFrame([]byte(overlongEventNameFrame), ids) == nil {
		t.Fatal("signal event name above 80 Unicode code points accepted")
	}
	emptyV2Trace := `{"version":2,"entries":[]}`
	emptyV2Frame := strings.TrimSuffix(frame, "}") + `,"ruleTrace":` + emptyV2Trace + `}`
	if err := ValidateFrame([]byte(emptyV2Frame), ids); err != nil {
		t.Fatal("empty version 2 diagnostic trace rejected", err)
	}
	longTrace := strings.ReplaceAll(trace, "level:keyCount", longKey)
	longFrame := strings.TrimSuffix(frame, "}") + `,"ruleTrace":` + longTrace + `}`
	if err := ValidateFrame([]byte(longFrame), ids); err != nil {
		t.Fatal("valid maximum-length entity variable trace rejected", err)
	}
	tooLongTrace := strings.ReplaceAll(trace, "level:keyCount", longKey+"x")
	tooLongFrame := strings.TrimSuffix(frame, "}") + `,"ruleTrace":` + tooLongTrace + `}`
	if ValidateFrame([]byte(tooLongFrame), ids) == nil {
		t.Fatal("overlong entity variable trace accepted")
	}
	for _, bad := range []string{strings.Replace(frame, `"hero"`, `"unknown"`, 1), strings.Replace(frame, `[0,0,0]`, `[0,null,0]`, 1), strings.Replace(frame, `"play"`, `"play won"`, 1), strings.Replace(frame, `"playTime":0`, `"playTime":-1`, 1), strings.Replace(frame, `"hidden":[]`, `"hidden":["missing"]`, 1)} {
		if ValidateFrame([]byte(bad), ids) == nil {
			t.Fatal("invalid frame accepted", bad)
		}
	}
	for _, badTrace := range []string{
		`{"version":1,"entries":[{"ruleId":"openDoor","event":{"type":"unknown"},"result":"condition-fail","conditions":[],"truncated":false,"shortCircuited":true}]}`,
		`{"version":1,"entries":[{"ruleId":"openDoor","event":{"type":"change"},"result":"condition-fail","conditions":[{"variable":"level:keyCount","op":"gte","actual":"1","expected":"2","passed":"false"}],"truncated":false,"shortCircuited":true}]}`,
		`{"version":1,"entries":[{"ruleId":"openDoor","event":{"type":"change"},"result":"event-mismatch","conditions":[],"truncated":false,"shortCircuited":false,"mismatch":{"reason":"variable","actual":"level:x","expected":"level:y"}}]}`,
		`{"version":2,"entries":[{"ruleId":"openDoor","event":{"type":"change"},"result":"event-mismatch","conditions":[],"truncated":false,"shortCircuited":false,"mismatch":{"reason":"unknown","actual":"a","expected":"b"}}]}`,
		`{"version":2,"entries":[{"ruleId":"openDoor","event":{"type":"change"},"result":"condition-fail","conditions":[],"truncated":false,"shortCircuited":false,"mismatch":{"reason":"variable","actual":"level:x","expected":"level:y"}}]}`,
		strings.Repeat(" ", 64*1024+1),
	} {
		bad := strings.TrimSuffix(frame, "}") + `,"ruleTrace":` + badTrace + `}`
		if ValidateFrame([]byte(bad), ids) == nil {
			t.Fatal("invalid rule trace accepted", badTrace)
		}
	}
}

func TestStartAcceptsCurrentAuthoringProjectVersions(t *testing.T) {
	for _, version := range []int{30, 31, 35, MaxAuthoringProjectVersion} {
		start := Start{Version: Version, Type: "start", AuthoringProjectVersion: version,
			Scene:     json.RawMessage(`{"objects":[{"id":"hero","body":{}}]}`),
			Colliders: []Collider{{ID: "hero", Half: []float64{1, 1, 1}, Offset: []float64{0, 0, 0}}}}
		raw, err := json.Marshal(start)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ValidateStart(raw); err != nil {
			t.Fatalf("format %d rejected by engine wire: %v", version, err)
		}
	}
	start := Start{Version: Version, Type: "start", AuthoringProjectVersion: MaxAuthoringProjectVersion + 1,
		Scene: json.RawMessage(`{"objects":[{"id":"hero","body":{}}]}`), Colliders: []Collider{}}
	raw, err := json.Marshal(start)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateStart(raw); err == nil {
		t.Fatalf("format %d above the current authoring ceiling was accepted", start.AuthoringProjectVersion)
	}
}

func TestFunctionTraceFrameContract(t *testing.T) {
	frame := `{"status":{"mode":"play","collected":0,"goal":0,"remaining":null,"message":""},"playTime":0,"poses":[{"id":"hero","p":[0,0,0],"q":[0,0,0,1],"matrix":[1,0,0,0,0,1,0,0,0,0,1,0,0,0,0,1]}],"hidden":[]}`
	ids := map[string]bool{"hero": true}
	trace := `{"version":1,"entries":[{"sequence":3,"status":"running","suspended":false,"path":[{"container":"world","functionId":"uiFunction","name":"UI function"}],"origin":{"kind":"ui","root":{"container":"ui","containerId":"settings","kind":"uiAction","id":"save"}},"parameters":[],"locals":[]},{"sequence":2,"status":"running","suspended":true,"path":[{"container":"world","functionId":"outer","name":"Outer"},{"container":"world","functionId":"inner","name":"Inner"}],"origin":{"kind":"rule","root":{"container":"world","kind":"rule","id":"start"},"eventType":"start"},"parameters":[{"id":"input","name":"Input","value":"hello"}],"locals":[]},{"sequence":1,"status":"returned","suspended":false,"path":[{"container":"project","functionId":"shared","name":"Shared","instanceOwner":"owner"}],"origin":{"kind":"task","root":{"container":"ui","containerId":"screen","kind":"uiAction","id":"button"},"owner":"owner","taskName":"worker"},"parameters":[],"locals":[],"returnValue":"done"}],"truncated":false,"omitted":0}`
	withTrace := strings.TrimSuffix(frame, `}`) + `,"functionTrace":` + trace + `}`
	if err := ValidateFrame([]byte(withTrace), ids); err != nil {
		t.Fatal("valid bounded function trace rejected", err)
	}
	fortyRunes := strings.Replace(trace, `"value":"hello"`, `"value":"`+strings.Repeat("a", 40)+`"`, 1)
	if err := ValidateFrame([]byte(strings.TrimSuffix(frame, `}`)+`,"functionTrace":`+fortyRunes+`}`), ids); err != nil {
		t.Fatal("40-rune function preview rejected", err)
	}
	truncated := strings.Replace(trace, `"truncated":false,"omitted":0`, `"truncated":true,"omitted":1`, 1)
	if err := ValidateFrame([]byte(strings.TrimSuffix(frame, `}`)+`,"functionTrace":`+truncated+`}`), ids); err != nil {
		t.Fatal("truncated function trace rejected", err)
	}
	badTraces := []string{
		strings.Replace(trace, `"version":1`, `"version":2`, 1),
		strings.Replace(trace, `"sequence":1`, `"sequence":2`, 1),
		strings.Replace(trace, `"status":"running"`, `"status":"unknown"`, 1),
		strings.Replace(trace, `"status":"running"`, `"status":"running","returnValue":"bad"`, 1),
		strings.Replace(trace, `"status":"returned","suspended":false`, `"status":"returned","suspended":true`, 1),
		strings.Replace(trace, `"container":"world"`, `"container":"program"`, 1),
		strings.Replace(trace, `"functionId":"outer"`, `"functionId":"bad id"`, 1),
		strings.Replace(trace, `"value":"hello"`, "\"value\":\"bad\u2028line\"", 1),
		strings.Replace(trace, `"value":"hello"`, `"value":"`+strings.Repeat("a", 41)+`"`, 1),
		strings.Replace(trace, `"name":"Outer"`, "\"name\":\"bad\u0085name\"", 1),
		strings.Replace(trace, `"taskName":"worker"`, `"taskName":""`, 1),
		strings.Replace(trace, `"truncated":false,"omitted":0`, `"truncated":false,"omitted":1`, 1),
		strings.Repeat(" ", 64*1024+1),
	}
	for _, badTrace := range badTraces {
		badFrame := strings.TrimSuffix(frame, `}`) + `,"functionTrace":` + badTrace + `}`
		if ValidateFrame([]byte(badFrame), ids) == nil {
			t.Fatal("invalid function trace accepted", badTrace)
		}
	}
	if err := ValidateFrame([]byte(frame), ids); err != nil {
		t.Fatal("frame without optional function trace rejected", err)
	}
}

func TestDebuggerStartAndFrameContract(t *testing.T) {
	start := Start{Version: Version, Type: "start", Scene: json.RawMessage(`{"objects":[{"id":"hero","body":{}}]}`),
		Colliders: []Collider{{ID: "hero", Half: []float64{1, 1, 1}, Offset: []float64{0, 0, 0}}},
		Debugger:  &DebuggerStart{Paused: true, Breakpoints: []string{"world/rule/openDoor#action:0"}}}
	raw, err := json.Marshal(start)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateStart(raw); err != nil {
		t.Fatal("valid debugger start rejected", err)
	}
	start.Debugger.Breakpoints = nil
	raw, _ = json.Marshal(start)
	if _, err := ValidateStart(raw); err == nil {
		t.Fatal("null debugger start breakpoints accepted")
	}
	start.Debugger.Breakpoints = []string{"bad key"}
	raw, _ = json.Marshal(start)
	if _, err := ValidateStart(raw); err == nil {
		t.Fatal("invalid debugger start accepted")
	}
	frame := `{"status":{"mode":"play","collected":0,"goal":0,"remaining":null,"message":""},"playTime":0,"poses":[{"id":"hero","p":[0,0,0],"q":[0,0,0,1],"matrix":[1,0,0,0,0,1,0,0,0,0,1,0,0,0,0,1]}],"hidden":[]}`
	trace := `{"version":1,"paused":true,"reason":"breakpoint","location":"world/rule/openDoor#action:0","breakpoints":["world/rule/openDoor#action:0"],"events":[{"sequence":1,"kind":"breakpoint","key":"world/rule/openDoor#action:0","actionPath":"규칙 openDoor.actions[0]","actionType":"add"}],"truncated":false,"omitted":0}`
	ids := map[string]bool{"hero": true}
	defaultTrace := `{"version":1,"paused":false,"reason":"running","location":null,"breakpoints":[],"events":[],"truncated":false,"omitted":0}`
	if err := ValidateFrame([]byte(strings.TrimSuffix(frame, `}`)+`,"debuggerTrace":`+defaultTrace+`}`), ids); err != nil {
		t.Fatal("default debugger trace rejected", err)
	}
	withTrace := strings.TrimSuffix(frame, `}`) + `,"debuggerTrace":` + trace + `}`
	if err := ValidateFrame([]byte(withTrace), ids); err != nil {
		t.Fatal("valid debugger trace rejected", err)
	}
	maxPath := strings.Repeat("경", 170) + "ab" // exactly 512 UTF-8 bytes
	maxTrace := strings.Replace(trace, "규칙 openDoor.actions[0]", maxPath, 1)
	if err := ValidateFrame([]byte(strings.TrimSuffix(frame, `}`)+`,"debuggerTrace":`+maxTrace+`}`), ids); err != nil {
		t.Fatal("512-byte debugger action path rejected", err)
	}
	for _, badTrace := range []string{
		strings.Replace(trace, `"reason":"breakpoint"`, `"reason":"unknown"`, 1),
		strings.Replace(trace, `"sequence":1`, `"sequence":0`, 1),
		strings.Replace(trace, `"paused":true`, `"paused":false`, 1),
		strings.Replace(trace, `"truncated":false,"omitted":0`, `"truncated":true,"omitted":0`, 1),
		strings.Replace(trace, `"actionType":"add"`, `"actionType":"bad\nline"`, 1),
		strings.Replace(trace, "규칙 openDoor.actions[0]", maxPath+"x", 1),
		strings.Repeat(" ", 16*1024+1),
	} {
		bad := strings.TrimSuffix(frame, `}`) + `,"debuggerTrace":` + badTrace + `}`
		if ValidateFrame([]byte(bad), ids) == nil {
			t.Fatal("invalid debugger trace accepted", badTrace)
		}
	}
}

func TestDebuggerCommandsRequireBreakpointArrays(t *testing.T) {
	if ValidateDebuggerStart(DebuggerStart{}) == nil {
		t.Fatal("omitted debugger start breakpoints accepted")
	}
	if ValidateDebuggerCommand(DebuggerCommand{Sequence: 1, Command: "pause"}) == nil {
		t.Fatal("omitted debugger command breakpoints accepted")
	}
	input := Input{Version: Version, Type: "input", InputState: InputState{Seq: 1, Keys: []string{}, Debugger: &DebuggerCommand{Sequence: 1, Command: "pause"}}}
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseInput(raw, InputState{}); err == nil {
		t.Fatal("JSON null debugger command breakpoints accepted")
	}
}

func TestDebuggerCommandMaximumBreakpointsFitInputBudget(t *testing.T) {
	breakpoints := make([]string, 16)
	for index := range breakpoints {
		prefix := fmt.Sprintf("world/rule/r#action:%d-", index)
		breakpoints[index] = prefix + strings.Repeat("x", 256-len(prefix))
	}
	input := Input{Version: Version, Type: "input", InputState: InputState{Seq: 1, Keys: []string{}, Debugger: &DebuggerCommand{
		Sequence: 1, Command: "breakpoints", Breakpoints: breakpoints,
	}}}
	raw, err := Marshal(input, MaxInputBytes-1)
	if err != nil {
		t.Fatalf("maximum supported debugger command does not fit the input budget: %v", err)
	}
	if _, err := ParseInput(raw, InputState{}); err != nil {
		t.Fatalf("maximum supported debugger command was rejected: %v", err)
	}
}

func TestComponentTraceFrameContract(t *testing.T) {
	frame := `{"status":{"mode":"play","collected":0,"goal":0,"remaining":null,"message":""},"playTime":0,"poses":[{"id":"hero","p":[0,0,0],"q":[0,0,0,1],"matrix":[1,0,0,0,0,1,0,0,0,0,1,0,0,0,0,1]}],"hidden":[]}`
	ids := map[string]bool{"hero": true}
	trace := `{"version":1,"entries":[{"id":"hero","active":true,"renderPresent":true,"visible":true,"body":{"kind":"dynamic","attached":true,"collisionGroup":1,"collisionMask":-1,"collisionEnabled":true,"linearVelocity":[3,0,0],"angularVelocityDegrees":[0,90,-180]},"controller":{"grounded":true,"facingDegrees":359.5},"navigation":"moving"}],"truncated":false,"omitted":0}`
	withTrace := strings.TrimSuffix(frame, `}`) + `,"componentTrace":` + trace + `}`
	if err := ValidateFrame([]byte(withTrace), ids); err != nil {
		t.Fatal("valid transient component trace rejected", err)
	}
	idleTrace := strings.Replace(trace, `"navigation":"moving"`, `"navigation":"idle"`, 1)
	idleFrame := strings.TrimSuffix(frame, `}`) + `,"componentTrace":` + idleTrace + `}`
	if err := ValidateFrame([]byte(idleFrame), ids); err != nil {
		t.Fatal("idle component navigation state rejected", err)
	}
	bodyless := strings.Replace(trace, `"body":{"kind":"dynamic","attached":true,"collisionGroup":1,"collisionMask":-1,"collisionEnabled":true,"linearVelocity":[3,0,0],"angularVelocityDegrees":[0,90,-180]}`, `"body":null`, 1)
	controllerless := strings.Replace(bodyless, `"controller":{"grounded":true,"facingDegrees":359.5}`, `"controller":null`, 1)
	if err := ValidateFrame([]byte(strings.TrimSuffix(frame, `}`)+`,"componentTrace":`+controllerless+`}`), ids); err != nil {
		t.Fatal("bodyless and controllerless component trace rejected", err)
	}
	badTraces := []string{
		strings.Replace(trace, `"version":1`, `"version":2`, 1),
		strings.Replace(trace, `"id":"hero"`, `"id":"missing"`, 1),
		strings.Replace(trace, `"visible":true`, `"visible":true,"future":1`, 1),
		strings.Replace(trace, `"active":true`, `"active":false`, 1),
		strings.Replace(trace, `"kind":"dynamic"`, `"kind":"mesh"`, 1),
		strings.Replace(trace, `"attached":true,"collisionGroup":1`, `"attached":false,"collisionGroup":1`, 1),
		strings.Replace(trace, `"collisionGroup":1`, `"collisionGroup":0`, 1),
		strings.Replace(trace, `"collisionGroup":1`, `"collisionGroup":2147483648`, 1),
		strings.Replace(trace, `"linearVelocity":[3,0,0]`, `"linearVelocity":[3,null,0]`, 1),
		strings.Replace(trace, `"angularVelocityDegrees":[0,90,-180]`, `"angularVelocityDegrees":[0,90,1000001]`, 1),
		strings.Replace(trace, `"facingDegrees":359.5`, `"facingDegrees":-1`, 1),
		strings.Replace(trace, `"facingDegrees":359.5`, `"facingDegrees":360`, 1),
		strings.Replace(trace, `"navigation":"moving"`, `"navigation":"teleport"`, 1),
		strings.Replace(trace, `"truncated":false,"omitted":0`, `"truncated":true,"omitted":0`, 1),
		strings.Repeat(" ", 32*1024+1),
	}
	for _, badTrace := range badTraces {
		badFrame := strings.TrimSuffix(frame, `}`) + `,"componentTrace":` + badTrace + `}`
		if ValidateFrame([]byte(badFrame), ids) == nil {
			t.Fatal("invalid component trace accepted", badTrace)
		}
	}
	hiddenMismatch := strings.Replace(strings.TrimSuffix(frame, `}`), `"hidden":[]`, `"hidden":["hero"]`, 1)
	if ValidateFrame([]byte(hiddenMismatch+`,"componentTrace":`+trace+`}`), ids) == nil {
		t.Fatal("visible component trace accepted for a hidden actor")
	}
	logicMismatch := strings.TrimSuffix(frame, `}`) + `,"logic":{"variables":{},"once":[],"visible":{"hero":false},"collision":{},"transforms":{}},`
	if ValidateFrame([]byte(logicMismatch+`"componentTrace":`+trace+`}`), ids) == nil {
		t.Fatal("visible component trace accepted for a logic-hidden actor")
	}
	logicHiddenTrace := strings.Replace(trace, `"visible":true`, `"visible":false`, 1)
	if ValidateFrame([]byte(logicMismatch+`"componentTrace":`+logicHiddenTrace+`}`), ids) == nil {
		t.Fatal("logic-hidden actor missing from frame hidden list accepted")
	}
	logicWithoutTrace := strings.TrimSuffix(logicMismatch, ",") + "}"
	if ValidateFrame([]byte(logicWithoutTrace), ids) == nil {
		t.Fatal("logic-hidden actor missing from frame hidden list accepted without component trace")
	}
	if err := ValidateFrame([]byte(frame), ids); err != nil {
		t.Fatal("frame without optional component trace rejected", err)
	}
}

func TestComponentTraceCombinedFrameBudgetWithOtherDiagnosticsAndPortal(t *testing.T) {
	ids := make(map[string]bool, 256)
	poses := make([]map[string]any, 0, 256)
	hidden := make([]string, 0, 256)
	variables := make(map[string]any, 256)
	visible := make(map[string]any, 256)
	collision := make(map[string]any, 256)
	transforms := make(map[string]any, 256)
	entries := make([]map[string]any, 0, 256)
	matrix := []int{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	for index := 0; index < 256; index++ {
		id := "a" + strings.Repeat("x", 56) + fmt.Sprintf("%07d", index)
		ids[id] = true
		poses = append(poses, map[string]any{"id": id, "p": []int{0, 0, 0}, "q": []int{0, 0, 0, 1}, "matrix": matrix})
		hidden = append(hidden, id)
		variables["level:v"+fmt.Sprintf("%03d", index)] = strings.Repeat("v", 160)
		visible[id] = false
		collision[id] = true
		transforms[id] = map[string]any{"position": []int{0, 0, 0}, "rotation": []int{0, 0, 0}}
		entries = append(entries, map[string]any{"id": id, "active": true, "renderPresent": true, "visible": false, "body": nil, "controller": nil})
	}
	trace := map[string]any{"version": 1, "entries": entries, "truncated": false, "omitted": 0}
	for {
		raw, err := json.Marshal(trace)
		if err != nil {
			t.Fatal(err)
		}
		if len(raw) <= 32*1024 {
			trace["entries"] = entries
			break
		}
		entries = entries[:len(entries)-1]
		trace["omitted"] = 256 - len(entries)
		trace["truncated"] = true
		trace["entries"] = entries
	}
	logic := map[string]any{"variables": variables, "once": []string{}, "visible": visible, "collision": collision, "transforms": transforms}
	ruleEntries := make([]map[string]any, 0, 16)
	for index := 0; index < 16; index++ {
		conditions := make([]map[string]any, 0, 6)
		for condition := 0; condition < 6; condition++ {
			conditions = append(conditions, map[string]any{"variable": "level:key", "op": "eq", "actual": strings.Repeat("a", 192), "expected": strings.Repeat("b", 192), "passed": false})
		}
		ruleEntries = append(ruleEntries, map[string]any{"ruleId": fmt.Sprintf("rule_%d", index), "event": map[string]any{"type": "start"},
			"result": "condition-fail", "conditions": conditions, "truncated": false, "shortCircuited": false})
	}
	ruleTrace := map[string]any{"version": 1, "entries": ruleEntries}
	functionEntries := make([]map[string]any, 0, 16)
	for index := 16; index > 0; index-- {
		values := func(prefix, value string) []map[string]any {
			result := make([]map[string]any, 0, 8)
			for item := 0; item < 8; item++ {
				result = append(result, map[string]any{"id": fmt.Sprintf("%s%d", prefix, item), "name": strings.Repeat("n", 40), "value": strings.Repeat(value, 40)})
			}
			return result
		}
		functionEntries = append(functionEntries, map[string]any{"sequence": index, "status": "running", "suspended": false,
			"path":       []map[string]any{{"container": "world", "functionId": fmt.Sprintf("function_%d", index), "name": strings.Repeat("f", 40)}},
			"origin":     map[string]any{"kind": "rule", "root": map[string]any{"container": "world", "kind": "rule", "id": "start"}, "eventType": "start"},
			"parameters": values("p", "p"), "locals": values("l", "l")})
	}
	functionTrace := map[string]any{"version": 1, "entries": functionEntries, "truncated": false, "omitted": 0}
	frame, err := json.Marshal(map[string]any{
		"status":   map[string]any{"mode": "play", "collected": 0, "goal": 0, "remaining": nil, "message": strings.Repeat("m", MaxMessageBytes)},
		"playTime": 0, "poses": poses, "hidden": hidden, "logic": logic, "ruleTrace": ruleTrace, "functionTrace": functionTrace,
		"componentTrace": trace, "portal": map[string]any{"levelId": "next"},
		"visit": map[string]any{"hidden": hidden, "remaining": nil, "logic": logic},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(frame) > MaxFrameBytes {
		t.Fatalf("bounded diagnostics and portal visit exceed aggregate frame budget: %d", len(frame))
	}
	if err := ValidateFrame(frame, ids); err != nil {
		t.Fatal("combined bounded frame rejected", err)
	}
}

func TestComponentTraceAggregateFrameBudgetWithMaximumActors(t *testing.T) {
	ids := make(map[string]bool, 256)
	poses := make([]map[string]any, 0, 256)
	hidden := make([]string, 0, 256)
	variables := make(map[string]any, 256)
	visible := make(map[string]any, 256)
	entries := make([]map[string]any, 0, 256)
	matrix := []int{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	for index := 0; index < 256; index++ {
		id := "a" + strings.Repeat("x", 56) + fmt.Sprintf("%07d", index)
		ids[id] = true
		poses = append(poses, map[string]any{"id": id, "p": []int{0, 0, 0}, "q": []int{0, 0, 0, 1}, "matrix": matrix})
		hidden = append(hidden, id)
		variables["level:"+id] = strings.Repeat("v", 160)
		visible[id] = false
		entries = append(entries, map[string]any{"id": id, "active": true, "renderPresent": true, "visible": false, "body": nil, "controller": nil})
	}
	debugEvents := make([]map[string]any, 0, 32)
	for index := 1; index <= 32; index++ {
		debugEvents = append(debugEvents, map[string]any{
			"sequence": index, "kind": "action", "key": fmt.Sprintf("world/rule/r#action:%d", index),
			"actionPath": strings.Repeat("p", 48), "actionType": "move", "detail": strings.Repeat("d", 96), "eventType": "start",
		})
	}
	debuggerTrace := map[string]any{"version": 1, "paused": false, "reason": "running", "location": "world/rule/r#action:32",
		"breakpoints": []string{}, "events": debugEvents, "truncated": false, "omitted": 0}
	trace := map[string]any{"version": 1, "entries": entries, "truncated": false, "omitted": 0}
	for {
		raw, err := json.Marshal(trace)
		if err != nil {
			t.Fatal(err)
		}
		if len(raw) <= 32*1024 {
			trace["entries"] = entries
			break
		}
		entries = entries[:len(entries)-1]
		trace["omitted"] = 256 - len(entries)
		trace["truncated"] = true
		trace["entries"] = entries
	}
	frame, err := json.Marshal(map[string]any{
		"status":   map[string]any{"mode": "play", "collected": 0, "goal": 0, "remaining": nil, "message": strings.Repeat("m", MaxMessageBytes)},
		"playTime": 0, "poses": poses, "hidden": hidden,
		"logic":          map[string]any{"variables": variables, "once": []string{}, "visible": visible, "collision": map[string]any{}, "transforms": map[string]any{}},
		"componentTrace": trace, "debuggerTrace": debuggerTrace,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(frame) > MaxFrameBytes {
		t.Fatalf("256-actor frame with maximum state and component diagnostics exceeds frame budget: %d", len(frame))
	}
	if err := ValidateFrame(frame, ids); err != nil {
		t.Fatal("bounded aggregate frame rejected", err)
	}
}

func TestBoundedBufferCancelsWithoutKeepingOverflow(t *testing.T) {
	cancelled := false
	b := &Buffer{Limit: 4, Cancel: func() { cancelled = true }}
	_, _ = b.Write([]byte("1234"))
	if _, err := b.Write([]byte("5")); err == nil || !cancelled || !b.Overflow || b.Len() != 4 {
		t.Fatal("overflow retained or producer alive")
	}
}
