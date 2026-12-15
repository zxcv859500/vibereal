package enginechild

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// Exercises the authoring mesh path in the production Goja VM. Browser texture
// loaders are unavailable in this worker; the bake must return only UV geometry
// and image references for the host to resolve.
func TestDesktopMeshPBRMapsEngineVM(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	defer cancel()
	vm, err := newVM(ctx, os.DirFS("../../web"), "scene/transforms.js", "scene/components.js", "scene/format.js", "vendor/three.min.js", "render/art.js", "runtime/mesh.js")
	if err != nil {
		t.Fatal(err)
	}
	bindMeshEncoder(vm)
	value, err := vm.RunString(`JSON.stringify((()=>{
		const png='iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/E7sAAAAASUVORK5CYII=';
		const model={name:'textured triangle',vertices:[0,0,0,1,0,0,0,1,0],indices:[0,1,2],normals:[0,0,1,0,0,1,0,0,1],texcoords:[0,0,1,0,0,1]};
		const assets=[
			{id:'mesh_asset',name:'textured mesh',kind:'mesh',model,uvOrigin:'top-left',baseColorImageId:'base_image',normalImageId:'base_image',metalRoughnessImageId:'base_image',roughness:.4,metalness:.3},
			{id:'base_image',name:'Base map',kind:'image',png},
		];
		const object={id:'mesh_object',type:'rock',name:'textured mesh',x:0,y:0,z:0,scale:1,assetId:'mesh_asset'};
		const support={id:'support',type:'tree',name:'support',x:2,y:0,z:0,scale:1};
		const player={id:'player',type:'player',name:'player',x:0,y:0,z:0,scale:1};
		const gate={id:'gate',type:'gate',name:'gate',x:0,y:0,z:-3,scale:1};
		const scene={version:5,name:'viewport pbr',theme:'grove',goal:0,speed:4.2,objects:[object,support,player,gate],assets};
		const opaque=VibeMesh.bake(scene);
		const maskScene={...scene,assets:assets.map(a=>a.id==='mesh_asset'?{...a,alphaMode:'MASK',alphaCutoff:.27}:a)};
		const blendScene={...scene,assets:assets.map(a=>a.id==='mesh_asset'?{...a,alphaMode:'BLEND'}:a)};
		const mask=VibeMesh.bake(maskScene,[],{},true);
		const blend=VibeMesh.bake(blendScene,[],{},true);
		const legacyMask=VibeMesh.bake(maskScene,[],{},false);
		const prototypes=[{id:'prototype_0',object}];
		const runtimeMask=VibeMesh.bakeRuntimeVisit({scene:maskScene,projectFunctions:[],prototypes,alphaSupported:true});
		const runtimeBlend=VibeMesh.bakeRuntimeVisit({scene:blendScene,projectFunctions:[],prototypes,alphaSupported:true});
		let runtimeUnsupportedRejected=false;
		try{VibeMesh.bakeRuntimeVisit({scene:maskScene,projectFunctions:[],prototypes,alphaSupported:false})}catch(e){runtimeUnsupportedRejected=/alpha|MASK\/BLEND/.test(e.message)}
		return {opaque,mask,blend,legacyMask,runtimeMask,runtimeBlend,runtimeUnsupportedRejected};
	})())`)
	if err != nil {
		t.Fatal(err)
	}
	type pbr struct {
		BaseColorTextureId      string
		NormalTextureId         string
		MetalRoughnessTextureId string
		BaseColorImageId        string
		NormalImageId           string
		MetalRoughnessImageId   string
		AlphaMode               string
		AlphaCutoff             float64
	}
	type part struct {
		ID       string
		Vertices string
		Indices  string
		PBR      pbr
	}
	type texture struct {
		ID       string
		ImageID  string
		UVOrigin string
	}
	type bake struct {
		Parts    []part
		Textures []texture
		Warnings []string
	}
	var result struct {
		Opaque                     bake
		Mask                       bake
		Blend                      bake
		LegacyMask                 bake
		RuntimeMask                bake
		RuntimeBlend               bake
		RuntimeUnsupportedRejected bool
	}
	if err := json.Unmarshal([]byte(value.String()), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Opaque.Textures) != 1 || len(result.Opaque.Warnings) != 0 || len(result.Mask.Textures) != 1 || len(result.Mask.Warnings) != 0 || len(result.Blend.Textures) != 1 || len(result.Blend.Warnings) != 0 || len(result.LegacyMask.Textures) != 1 || len(result.LegacyMask.Warnings) != 1 {
		t.Fatalf("unexpected texture catalog or alpha warning: opaque=%+v mask=%+v blend=%+v legacy=%+v", result.Opaque, result.Mask, result.Blend, result.LegacyMask)
	}
	var foundOpaque, foundMask bool
	for _, part := range result.Opaque.Parts {
		if part.ID != "mesh_object" {
			continue
		}
		foundOpaque = true
		if part.PBR.BaseColorTextureId == "" || part.PBR.BaseColorTextureId != part.PBR.NormalTextureId || part.PBR.NormalTextureId != part.PBR.MetalRoughnessTextureId || part.Vertices == "" || part.Indices == "" {
			t.Fatalf("opaque PBR part lost maps or UV geometry: %+v", part)
		}
		decoded, decodeErr := base64.StdEncoding.Strict().DecodeString(part.Vertices)
		if decodeErr != nil || len(decoded) != 3*11*4 {
			t.Fatalf("PBR vertices must use 11 floats per vertex, bytes=%d err=%v", len(decoded), decodeErr)
		}
	}
	for _, part := range result.Mask.Parts {
		if part.ID != "mesh_object" {
			continue
		}
		foundMask = true
		if part.PBR.BaseColorTextureId == "" || part.PBR.NormalTextureId == "" || part.PBR.NormalTextureId != part.PBR.MetalRoughnessTextureId {
			t.Fatalf("supported MASK must retain all PBR maps: %+v", part.PBR)
		}
		if part.PBR.AlphaMode != "MASK" || part.PBR.AlphaCutoff != .27 {
			t.Fatalf("MASK mode or cutoff was not baked: %+v", part.PBR)
		}
	}
	var foundBlend, foundLegacyMask bool
	for _, part := range result.Blend.Parts {
		if part.ID == "mesh_object" {
			foundBlend = true
			if part.PBR.AlphaMode != "BLEND" || part.PBR.BaseColorTextureId == "" {
				t.Fatalf("BLEND mode or base-color alpha map was not baked: %+v", part.PBR)
			}
		}
	}
	for _, part := range result.LegacyMask.Parts {
		if part.ID == "mesh_object" {
			foundLegacyMask = true
			if part.PBR.AlphaMode != "" || part.PBR.AlphaCutoff != 0 || part.PBR.BaseColorTextureId != "" || part.PBR.NormalTextureId == "" {
				t.Fatalf("legacy host should receive the opaque-compatible PBR shape: %+v", part.PBR)
			}
		}
	}
	if !foundOpaque || !foundMask || !foundBlend || !foundLegacyMask {
		t.Fatal("textured authoring mesh was not baked")
	}
	var runtimeMask, runtimeBlend bool
	for _, part := range result.RuntimeMask.Parts {
		if part.PBR.AlphaMode == "MASK" {
			runtimeMask = part.PBR.BaseColorImageId != "" && part.PBR.AlphaCutoff == .27
		}
	}
	for _, part := range result.RuntimeBlend.Parts {
		if part.PBR.AlphaMode == "BLEND" {
			runtimeBlend = part.PBR.BaseColorImageId != ""
		}
	}
	if !runtimeMask || !runtimeBlend || !result.RuntimeUnsupportedRejected {
		var maskMaterials, blendMaterials []pbr
		for _, part := range result.RuntimeMask.Parts {
			maskMaterials = append(maskMaterials, part.PBR)
		}
		for _, part := range result.RuntimeBlend.Parts {
			blendMaterials = append(blendMaterials, part.PBR)
		}
		t.Fatalf("packaged runtime alpha was lost or accepted without capability: mask=%v blend=%v unsupportedRejected=%v maskMaterials=%+v blendMaterials=%+v", runtimeMask, runtimeBlend, result.RuntimeUnsupportedRejected, maskMaterials, blendMaterials)
	}
	for _, texture := range result.Opaque.Textures {
		if texture.ImageID == "" || texture.UVOrigin != "top-left" {
			t.Fatalf("unresolved texture reference or UV origin: %+v", texture)
		}
	}
}

func TestRuntimeMeshAlphaCapabilityReachesGojaJob(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	defer cancel()
	const png = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/E7sAAAAASUVORK5CYII="
	object := map[string]any{"id": "mesh_object", "type": "rock", "name": "textured mesh", "x": 0, "y": 0, "z": 0, "scale": 1, "assetId": "mesh_asset"}
	support := map[string]any{"id": "support", "type": "tree", "name": "support", "x": 2, "y": 0, "z": 0, "scale": 1}
	player := map[string]any{"id": "player", "type": "player", "name": "player", "x": 0, "y": 0, "z": 0, "scale": 1}
	gate := map[string]any{"id": "gate", "type": "gate", "name": "gate", "x": 0, "y": 0, "z": -3, "scale": 1}
	scene := map[string]any{
		"version": 5, "name": "runtime alpha", "theme": "grove", "goal": 0, "speed": 4.2,
		"objects": []any{object, support, player, gate},
		"assets": []any{
			map[string]any{"id": "mesh_asset", "name": "mesh", "kind": "mesh", "model": map[string]any{
				"name": "triangle", "vertices": []float64{0, 0, 0, 1, 0, 0, 0, 1, 0}, "indices": []int{0, 1, 2},
				"normals": []float64{0, 0, 1, 0, 0, 1, 0, 0, 1}, "texcoords": []float64{0, 0, 1, 0, 0, 1},
			}, "uvOrigin": "top-left", "baseColorImageId": "base_image", "alphaMode": "MASK", "alphaCutoff": .27},
			map[string]any{"id": "base_image", "name": "Base map", "kind": "image", "png": png},
		},
	}
	request := map[string]any{"scene": scene, "projectFunctions": []any{}, "prototypes": []any{map[string]any{"id": "prototype_0", "object": object}}, "alphaSupported": true}
	raw, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	result, err := runJob(ctx, os.DirFS("../../web"), raw, "runtimeMesh")
	if err != nil {
		t.Fatalf("runtimeMesh should preserve negotiated player alpha: %v", err)
	}
	var baked struct {
		Parts []struct {
			PBR *struct {
				AlphaMode        string   `json:"alphaMode"`
				AlphaCutoff      *float64 `json:"alphaCutoff"`
				BaseColorImageID string   `json:"baseColorImageId"`
			} `json:"pbr"`
		} `json:"parts"`
	}
	if err := json.Unmarshal(result, &baked); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, part := range baked.Parts {
		if part.PBR != nil && part.PBR.AlphaMode == "MASK" && part.PBR.AlphaCutoff != nil && *part.PBR.AlphaCutoff == .27 && part.PBR.BaseColorImageID != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("runtimeMesh dropped negotiated alpha: %s", result)
	}
	request["alphaSupported"] = false
	raw, err = json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = runJob(ctx, os.DirFS("../../web"), raw, "runtimeMesh"); err == nil {
		t.Fatal("runtimeMesh must reject alpha when the player did not negotiate the capability")
	}
}
