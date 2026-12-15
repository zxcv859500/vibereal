// Package enginechild runs bundled game and authoring scripts in an isolated process.
package enginechild

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"

	"github.com/dop251/goja"
)

func newVM(ctx context.Context, files fs.FS, scripts ...string) (*goja.Runtime, error) {
	vm := goja.New()
	context.AfterFunc(ctx, func() { vm.Interrupt(ctx.Err()) })
	// These Web APIs are only used on plain scene data and UTF-8 OBJ text.
	// No host files, network, process API or user-provided script is exposed.
	vm.Set("encodeUTF8", func(s string) goja.ArrayBuffer { return vm.NewArrayBuffer([]byte(s)) })
	_, err := vm.RunString(`globalThis.window=globalThis;globalThis.self=globalThis;
		globalThis.structuredClone = x => JSON.parse(JSON.stringify(x));
		globalThis.TextEncoder = class { encode(text="") { return new Uint8Array(encodeUTF8(String(text))); } };
		globalThis.console = {log(){},warn(){},error(){},info(){},debug(){}};
		if (!Object.hasOwn) Object.hasOwn=(o,k)=>Object.prototype.hasOwnProperty.call(o,k);`)
	if err != nil {
		return nil, err
	}
	for _, name := range scripts {
		src, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		if _, err = vm.RunScript(name, string(src)); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	return vm, nil
}

func function(vm *goja.Runtime, code string) (goja.Callable, error) {
	v, err := vm.RunString(code)
	if err != nil {
		return nil, err
	}
	f, ok := goja.AssertFunction(v)
	if !ok {
		return nil, errors.New("엔진 함수를 찾을 수 없습니다.")
	}
	return f, nil
}

func runJob(ctx context.Context, files fs.FS, raw json.RawMessage, kind string) (json.RawMessage, error) {
	return runJobWithProgress(ctx, files, raw, kind, nil)
}

func runJobWithProgress(ctx context.Context, files fs.FS, raw json.RawMessage, kind string, progress func(string, int, int) bool) (json.RawMessage, error) {
	scripts := []string{"scene/transforms.js", "scene/value_types.js", "scene/components.js", "scene/format.js"}
	var expr string
	switch kind {
	case "gameUIProjection":
		// This job has no game world, DOM, renderer or user script. The studio
		// has already validated project declarations and actual PNG bytes.
		scripts = []string{"game-ui/layout.js"}
		expr = `r => VibeGameUI.projectScreen(r.ui,r.screenId,r.width,r.height,r.variables,r.imageSizes)`
	case "plan":
		scripts = append(scripts, "commands.js")
		expr = `r => VibeCommands.plan(r.prompt,r.scene,r.selection,r.projectFunctions,r.authoring)`
	case "obj":
		scripts = append(scripts, "vendor/three.min.js")
		expr = `r => VibeEngine.importOBJ(r.text,r.name,reportOBJProgress)`
	case "starter":
		expr = `r => VibeEngine.starter(r.template)`
	case "mesh":
		scripts = append(scripts, "vendor/three.min.js", "render/art.js", "runtime/mesh.js")
		expr = `r => VibeMesh.bake(r.scene,r.projectFunctions,r.authoring,r.viewportAlphaSupported)`
	case "runtimeMesh":
		scripts = append(scripts, "vendor/three.min.js", "render/art.js", "runtime/mesh.js")
		expr = `r => VibeMesh.bakeRuntimeVisit({scene:r.scene,prototypes:r.prototypes,projectFunctions:r.projectFunctions,alphaSupported:r.alphaSupported})`
	default:
		return nil, errors.New("지원하지 않는 엔진 작업입니다.")
	}
	vm, err := newVM(ctx, files, scripts...)
	if err != nil {
		return nil, err
	}
	// Convert typed vertex buffers directly instead of serializing arrays of numbers.
	bindMeshEncoder(vm)
	var progressErr error
	if err = vm.Set("reportOBJProgress", func(stage string, completed, total int) bool {
		if progress == nil {
			return true
		}
		if !progress(stage, completed, total) {
			progressErr = errors.New("엔진 작업 진행 상태를 전달할 수 없습니다.")
			return false
		}
		return true
	}); err != nil {
		return nil, err
	}
	f, err := function(vm, "s => JSON.stringify(("+expr+")(JSON.parse(s)))")
	if err != nil {
		return nil, err
	}
	result, err := f(goja.Undefined(), vm.ToValue(string(raw)))
	if progressErr != nil {
		return nil, progressErr
	}
	if err != nil {
		return nil, err
	}
	return json.RawMessage(result.String()), nil
}

func message(err error) string {
	var js *goja.Exception
	if errors.As(err, &js) {
		return js.Value().String()
	}
	return err.Error()
}
