package enginechild

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"vibereal.studio/editor/internal/enginewire"
)

func TestJobEnvelopeAndSingleDocument(t *testing.T) {
	request := enginewire.JobRequest{Version: Version, Type: "job", ID: "starter", Request: json.RawMessage(`{"kind":"starter","template":"grove"}`)}
	data, _ := json.Marshal(request)
	var out bytes.Buffer
	if err := Job(os.DirFS("../../web"), bytes.NewReader(data), &out); err != nil {
		t.Fatal(err)
	}
	response, err := enginewire.ParseJobResult(out.Bytes(), request.ID)
	if err != nil || response.Error != "" || len(response.Result) == 0 {
		t.Fatal(response.Error, err)
	}
	for _, bad := range [][]byte{append(bytes.Clone(data), []byte(`{}`)...), []byte(`{"kind":"starter"}`), bytes.Repeat([]byte(" "), MaxJobBytes+1)} {
		out.Reset()
		if err := Job(os.DirFS("../../web"), bytes.NewReader(bad), &out); err != nil {
			t.Fatal(err)
		}
		var result enginewire.JobResult
		if json.Unmarshal(out.Bytes(), &result) != nil || result.Error == "" || len(result.Result) != 0 {
			t.Fatal(out.String())
		}
	}
}

func TestOBJJobProgressUsesBoundedSeparatePipe(t *testing.T) {
	request := enginewire.JobRequest{Version: Version, Type: "job", ID: "obj_progress", Request: json.RawMessage(`{"kind":"obj","name":"sample","text":"v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3"}`)}
	data, err := enginewire.Marshal(request, enginewire.MaxJobRequestBytes)
	if err != nil {
		t.Fatal(err)
	}
	var result, progress bytes.Buffer
	if err := JobWithProgress(os.DirFS("../../web"), bytes.NewReader(data), &result, &progress); err != nil {
		t.Fatal(err)
	}
	response, err := enginewire.ParseJobResult(result.Bytes(), request.ID)
	if err != nil || response.Error != "" {
		t.Fatalf("OBJ job result: %#v, %v", response, err)
	}
	reader := bufio.NewReader(&progress)
	var last enginewire.JobProgress
	count := 0
	for {
		line, err := enginewire.ReadLine(reader, enginewire.MaxJobProgressBytes)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		last, err = enginewire.ParseJobProgress(line, request.ID)
		if err != nil {
			t.Fatal(err)
		}
		count++
	}
	if count < 6 || last.Stage != "mesh" || last.Completed != last.Total {
		t.Fatalf("OBJ progress events = %d, last = %+v", count, last)
	}
}

func TestChildReadyFramesInputErrorAndEOF(t *testing.T) {
	for _, invalid := range []bool{false, true} {
		t.Run(map[bool]string{false: "EOF", true: "bad input"}[invalid], func(t *testing.T) {
			in, send := io.Pipe()
			receive, out := io.Pipe()
			defer send.Close()
			defer receive.Close()
			done := make(chan error, 1)
			go func() { done <- Run(os.DirFS("../../web"), in, out) }()
			start := enginewire.Start{Version: Version, Type: "start", Scene: json.RawMessage(`{"version":1,"name":"test","theme":"grove","goal":0,"speed":4,"objects":[{"id":"hero","type":"player","name":"hero","x":0,"y":0,"z":0,"scale":1},{"id":"gate","type":"gate","name":"gate","x":9,"y":0,"z":0,"scale":1}]}`), Colliders: []enginewire.Collider{}}
			if err := enginewire.Write(send, start, enginewire.MaxStartBytes); err != nil {
				t.Fatal(err)
			}
			reader := bufio.NewReader(receive)
			line, err := enginewire.ReadLine(reader, enginewire.MaxFrameBytes)
			if err != nil || enginewire.ValidateReady(line) != nil {
				t.Fatal(string(line), err)
			}
			line, err = enginewire.ReadLine(reader, enginewire.MaxFrameBytes)
			if err != nil {
				t.Fatal(err)
			}
			frame, err := enginewire.ParsePacket(line)
			if err != nil || frame.Type != "frame" {
				t.Fatal(string(line), err)
			}
			if invalid {
				bad, _ := json.Marshal(enginewire.Input{Version: Version, Type: "input", InputState: enginewire.InputState{Seq: 1, Keys: []string{"bad"}}})
				_, _ = send.Write(append(bad, '\n'))
				for {
					line, err = enginewire.ReadLine(reader, enginewire.MaxFrameBytes)
					if err != nil {
						t.Fatal(err)
					}
					p, err := enginewire.ParsePacket(line)
					if err != nil {
						t.Fatal(err)
					}
					if p.Type == "error" {
						if !strings.Contains(p.Message, "키") {
							t.Fatal(p.Message)
						}
						break
					}
				}
			} else {
				_ = send.Close()
			}
			select {
			case err := <-done:
				if (err != nil) != invalid {
					t.Fatal(err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("child did not terminate")
			}
			_ = out.Close()
		})
	}
}

func TestStartupProtocolErrorIsAnOutputPacket(t *testing.T) {
	var out bytes.Buffer
	err := Run(nil, strings.NewReader(`{"version":1,"type":"start","scene":{},"colliders":[]}`+"\n"), &out)
	if err == nil {
		t.Fatal("accepted old protocol")
	}
	packet, err := enginewire.ParsePacket(bytes.TrimSpace(out.Bytes()))
	if err != nil || packet.Type != "error" || packet.Seq != 1 {
		t.Fatal(out.String(), err)
	}
}

func TestCancellationInterruptsBundledScript(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := newVM(ctx, fstest.MapFS{"loop.js": &fstest.MapFile{Data: []byte(`while(true){}`)}}, "loop.js")
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("infinite script finished without cancellation")
		}
	case <-time.After(time.Second):
		t.Fatal("VM did not interrupt")
	}
}
