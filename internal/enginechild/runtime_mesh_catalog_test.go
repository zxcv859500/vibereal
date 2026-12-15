package enginechild

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"testing"
	"time"
)

// Exercises real Three.js/VibeArt geometry and the production Float32 encoder
// in the engine's Goja VM. Native catalog installation/Start/Frame are separate.
func TestRuntimeMeshCatalogEngineVM(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 120*time.Second)
	defer cancel()
	vm, err := newVM(ctx, os.DirFS("../../web"), "scene/transforms.js", "scene/components.js", "scene/format.js", "vendor/three.min.js", "render/art.js", "runtime/mesh.js")
	if err != nil {
		t.Fatal(err)
	}
	bindMeshEncoder(vm)
	value, err := vm.RunString(`JSON.stringify((()=>{
		const object=(id,type,extra={})=>({id,type,name:id,x:0,y:0,z:0,scale:1,...extra});
		const model={name:'triangle',vertices:[-1,0,-1,1,0,-1,0,2,1],indices:[0,1,2]};
		const body={kind:'dynamic',shape:'box',mass:1,friction:.5,bounce:0};
		const assets=[{id:'asset',name:'shared model',model}];
		const objects=[object('hero','player'),object('gate','gate'),object('tree','tree'),object('body','rock',{assetId:'asset',scale:2,body}),object('copy','rock',{model}),object('red','rock',{model,color:'#ff0000'}),object('renderless','entity',{components:{collider:{...body,size:[2,3,4],offset:[0,1,0]}}})];
		const original=JSON.stringify({objects,assets}),rows=[];
		for(const theme of ['grove','dusk','frost']){
			const old=VibeMesh.bake({version:5,name:'catalog parity',theme,goal:0,speed:4.2,objects,assets});
			const next=VibeMesh.bakeRuntimeCatalog({theme,assets,prototypes:objects.map((object,i)=>({id:'p'+i,object}))});
			for(let i=0;i<objects.length-1;i++){
				const mesh=next.parts.find(p=>p.id===next.prototypeMeshes[i].meshKey);
				const legacy=old.parts.find(p=>p.id===objects[i].id);
				if(mesh.vertices!==legacy.vertices||mesh.indices!==legacy.indices)throw Error('old mesh mismatch '+theme+' '+i);
			}
			if(next.prototypeMeshes[3].meshKey!==next.prototypeMeshes[4].meshKey||next.prototypeMeshes[5].meshKey===next.prototypeMeshes[4].meshKey||next.prototypeMeshes[6].meshKey!==null)throw Error('resource identity mismatch');
			rows.push({theme,next,oldCollider:old.colliders[0],oldEnvironment:old.parts[0]});
		}
		if(JSON.stringify({objects,assets})!==original)throw Error('input mutation');
		const source={id:'p',object:object('local','rock',{y:-64,parentId:'external',assetId:'asset'})};
		const moved=VibeMesh.bakeRuntimeCatalog({theme:'grove',assets,prototypes:[source]});
		if(moved.parts[0].vertices!==rows[0].next.parts.find(p=>p.id===rows[0].next.prototypeMeshes[4].meshKey).vertices)throw Error('local parent bounds or shape mismatch');
		let rejected=0;
		for(const input of [
			{theme:'grove',prototypes:[source,source],assets},
			{theme:'grove',prototypes:[],assets:[{id:'bad',name:'bad',model:null}]},
			{theme:'grove',prototypes:[{id:'bad',object:{...source.object,assetId:'missing'}}],assets},
			{theme:'grove',prototypes:Array.from({length:4353},(_,i)=>({id:'p'+i,object:object('empty','entity',{components:{}})}))}
		])try{VibeMesh.bakeRuntimeCatalog(input)}catch(e){rejected++}
		if(rejected!==4)throw Error('strict catalog accepted invalid data');
		const empty=VibeMesh.bakeRuntimeCatalog({theme:'grove',prototypes:[]});
		if(empty.parts.length||empty.prototypeMeshes.length||empty.colliders.length)throw Error('empty catalog mismatch');
		return {rows,rejected,sourcePreserved:JSON.stringify({objects,assets})===original};
	})())`)
	if err != nil {
		t.Fatal(err)
	}
	type part struct {
		ID       string `json:"id"`
		Vertices string `json:"vertices"`
		Indices  string `json:"indices"`
	}
	type bounds struct {
		Half   [3]float64 `json:"half"`
		Offset [3]float64 `json:"offset"`
	}
	var result struct {
		Rows []struct {
			Theme string `json:"theme"`
			Next  struct {
				Parts           []part `json:"parts"`
				PrototypeMeshes []struct {
					PrototypeID string  `json:"prototypeId"`
					MeshKey     *string `json:"meshKey"`
				} `json:"prototypeMeshes"`
				Colliders []bounds `json:"colliders"`
			} `json:"next"`
			OldCollider    bounds `json:"oldCollider"`
			OldEnvironment part   `json:"oldEnvironment"`
		} `json:"rows"`
		Rejected        int  `json:"rejected"`
		SourcePreserved bool `json:"sourcePreserved"`
	}
	if err := json.Unmarshal([]byte(value.String()), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Rows) != 3 || result.Rejected != 4 || !result.SourcePreserved {
		t.Fatal("incomplete engine VM trace")
	}
	for _, row := range result.Rows {
		if len(row.Next.Parts) != 5 || len(row.Next.PrototypeMeshes) != 7 || len(row.Next.Colliders) != 1 || row.OldEnvironment.ID != "" || row.Next.PrototypeMeshes[6].MeshKey != nil {
			t.Fatalf("%s: unexpected catalog or old environment", row.Theme)
		}
		if row.Next.Colliders[0].Half != [3]float64{1, 1, 1} || row.Next.Colliders[0].Offset != [3]float64{0, 1, 0} || row.OldCollider.Half != [3]float64{2, 2, 2} || row.OldCollider.Offset != [3]float64{0, 2, 0} {
			t.Fatalf("%s: local/legacy collider scale mismatch", row.Theme)
		}
		parts := append([]part{row.OldEnvironment}, row.Next.Parts...)
		for _, p := range parts {
			data, err := base64.StdEncoding.Strict().DecodeString(p.Vertices)
			if err != nil || len(data) == 0 || len(data)%24 != 0 || (p.Indices == "" && len(data)%72 != 0) {
				t.Fatalf("%s part %s: invalid triangle buffer: %v", row.Theme, p.ID, err)
			}
			for i := 0; i < len(data); i += 4 {
				v := float64(math.Float32frombits(binary.LittleEndian.Uint32(data[i:])))
				if math.IsNaN(v) || math.IsInf(v, 0) || (i/4%6 >= 3 && (v < 0 || v > 1)) {
					t.Fatalf("%s part %s float %d: invalid position/color %v", row.Theme, p.ID, i/4, v)
				}
			}
			if p.Indices != "" {
				indexBytes, decodeErr := base64.StdEncoding.Strict().DecodeString(p.Indices)
				if decodeErr != nil || len(indexBytes) == 0 || len(indexBytes)%12 != 0 {
					t.Fatalf("%s part %s: invalid index buffer: %v", row.Theme, p.ID, decodeErr)
				}
				for i := 0; i < len(indexBytes); i += 4 {
					if binary.LittleEndian.Uint32(indexBytes[i:]) >= uint32(len(data)/24) {
						t.Fatalf("%s part %s index %d outside vertex buffer", row.Theme, p.ID, i/4)
					}
				}
			}
		}
	}
}
