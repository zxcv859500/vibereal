"""Quota-free source wiring guards for native indexed-mesh rendering."""
from pathlib import Path
import unittest


ROOT = Path(__file__).resolve().parents[1]


class IndexedRenderSource(unittest.TestCase):
    def test_protocol_and_transport_require_indexed_meshes(self):
        go = (ROOT / "internal/studio/desktop_transport.go").read_text()
        windows = (ROOT / "native/desktop/windows/transport.cpp").read_text()
        mac = (ROOT / "native/desktop/macos/HostBridge.m").read_text()
        protocol = (ROOT / "internal/enginewire/protocol.go").read_text()

        for source in (go, windows, mac):
            self.assertIn("mesh.indexed.v1", source)
        self.assertIn("MeshVersion              = 3", protocol)
        self.assertIn("RequestBytes = 24u << 20", windows)
        self.assertIn("RequestBytes = 25165824", mac)
        self.assertIn("desktopRequestBytes     = 24 << 20", go)
        self.assertIn('entry.contains("indices")', windows)
        self.assertIn('part[@"indices"]', mac)

    def test_native_renderers_upload_draw_and_pick_indexed_geometry(self):
        windows = (ROOT / "native/desktop/windows/viewport.cpp").read_text()
        mac = (ROOT / "native/desktop/macos/Viewport.mm").read_text()
        mac_start = mac.index("- (NSArray *)uploadParts:")
        draws_array = mac.index("NSMutableArray *draws = [NSMutableArray array];", mac_start)
        vao_guard = mac.index("if (!_vao)", mac_start)
        vao_bind = mac.index("glBindVertexArray(_vao);", mac_start)
        element_upload = mac.index("glBindBuffer(GL_ELEMENT_ARRAY_BUFFER,indexName);", mac_start)

        self.assertNotIn("releaseParts:draws", mac[vao_guard:draws_array])
        self.assertLess(vao_bind, element_upload)
        self.assertNotIn("glBindBuffer(", windows)
        self.assertNotIn("GL_ELEMENT_ARRAY_BUFFER", windows)
        self.assertIn("drawIndexedPrimitives:MTLPrimitiveTypeTriangle", mac)
        self.assertIn("glDrawElements(GL_TRIANGLES", mac)
        self.assertIn("intersectMesh(local, part->bounds", mac)
        self.assertIn("IASetIndexBuffer(s->indexBuffers[i].Get()", windows)
        self.assertIn("DrawIndexed(static_cast<UINT>(part.indices.size())", windows)
        self.assertIn("glDrawElements(GL_TRIANGLES", windows)
        self.assertIn("part.indices.data(),part.indices.size()", windows)


if __name__ == "__main__":
    unittest.main()
