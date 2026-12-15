package studioapp

import (
	"encoding/base64"
	"testing"
)

func TestDesktopMeshTextureResolutionValidatesAndEmbedsPNG(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString(gameUITestPNG(t, 2, 1))
	mesh := meshResult{Textures: []desktopMeshTexture{
		{ID: "viewport_texture_0", ImageID: "base_image", UVOrigin: "top-left"},
	}}
	assets := []Asset{{ID: "base_image", Kind: "image", PNG: encoded}}
	if err := mesh.resolveTextures(assets); err != nil {
		t.Fatal(err)
	}
	texture := mesh.Textures[0]
	if texture.ImageID != "" || texture.Width != 2 || texture.Height != 1 || texture.PNG != encoded || texture.UVOrigin != "top-left" {
		t.Fatalf("texture was not resolved: %+v", texture)
	}
}

func TestDesktopMeshTextureResolutionRejectsInvalidCatalog(t *testing.T) {
	validPNG := base64.StdEncoding.EncodeToString(gameUITestPNG(t, 1, 1))
	cases := map[string]meshResult{
		"missing image": {Textures: []desktopMeshTexture{{ID: "texture_0", ImageID: "missing", UVOrigin: "bottom-left"}}},
		"invalid image": {Textures: []desktopMeshTexture{{ID: "texture_0", ImageID: "bad", UVOrigin: "bottom-left"}}},
		"duplicate id": {Textures: []desktopMeshTexture{
			{ID: "texture_0", ImageID: "image", UVOrigin: "bottom-left"},
			{ID: "texture_0", ImageID: "image", UVOrigin: "bottom-left"},
		}},
		"invalid UV origin": {Textures: []desktopMeshTexture{{ID: "texture_0", ImageID: "image", UVOrigin: "sideways"}}},
	}
	for name, mesh := range cases {
		t.Run(name, func(t *testing.T) {
			imageData := validPNG
			if name == "invalid image" {
				imageData = "not-a-png"
			}
			if err := mesh.resolveTextures([]Asset{{ID: "image", Kind: "image", PNG: imageData}}); err == nil {
				t.Fatal("invalid texture catalog accepted")
			}
		})
	}
	tooMany := meshResult{Textures: make([]desktopMeshTexture, 129)}
	for i := range tooMany.Textures {
		tooMany.Textures[i] = desktopMeshTexture{ID: "texture", ImageID: "image", UVOrigin: "bottom-left"}
	}
	if err := tooMany.resolveTextures([]Asset{{ID: "image", Kind: "image", PNG: validPNG}}); err == nil {
		t.Fatal("texture catalog over the native 128-entry cap accepted")
	}
	largePNG := base64.StdEncoding.EncodeToString(gameUITestPNG(t, 2048, 2048))
	largeCatalog := meshResult{Textures: []desktopMeshTexture{
		{ID: "large_a", ImageID: "image_a", UVOrigin: "bottom-left"},
		{ID: "large_b", ImageID: "image_b", UVOrigin: "bottom-left"},
		{ID: "large_c", ImageID: "image_c", UVOrigin: "bottom-left"},
	}}
	largeAssets := []Asset{
		{ID: "image_a", Kind: "image", PNG: largePNG},
		{ID: "image_b", Kind: "image", PNG: largePNG},
		{ID: "image_c", Kind: "image", PNG: largePNG},
	}
	if err := largeCatalog.resolveTextures(largeAssets); err == nil {
		t.Fatal("texture catalog over the 32 MiB decoded-pixel cap accepted")
	}
}
