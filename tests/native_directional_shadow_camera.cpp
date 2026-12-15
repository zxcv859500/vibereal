#include "../native/desktop/shared/directional_shadow.hpp"
#include <cassert>
#include <cmath>
#include <vector>

static std::array<float, 4> project(const editorview::Matrix &matrix, const editorview::Vec &point) {
    return {
        matrix[0]*point[0]+matrix[4]*point[1]+matrix[8]*point[2]+matrix[12],
        matrix[1]*point[0]+matrix[5]*point[1]+matrix[9]*point[2]+matrix[13],
        matrix[2]*point[0]+matrix[6]*point[1]+matrix[10]*point[2]+matrix[14],
        matrix[3]*point[0]+matrix[7]*point[1]+matrix[11]*point[2]+matrix[15]
    };
}

int main() {
    using namespace editorview;
    assert(supportedShadowResolution(256) && supportedShadowResolution(2048));
    assert(!supportedShadowResolution(0) && !supportedShadowResolution(300));
    Bounds local;
    const float vertices[]={-1,-1,-1, 1,1,1, 0,0,0};
    local=Bounds(vertices,3);
    Matrix transform=identity;transform[0]=2;transform[5]=.5f;transform[10]=3;transform[12]=4;transform[13]=2;transform[14]=-6;
    const auto camera=fitDirectionalShadowCamera({0,-1,0},{{local,transform}},512);
    assert(camera.valid && camera.texelWorldSize>0 && camera.farPlane>camera.nearPlane);
    for(int corner=0;corner<8;++corner){
        Vec point{};
        for(int axis=0;axis<3;++axis)point[axis]=(corner&(1<<axis))?local.hi[axis]:local.lo[axis];
        const auto clip=project(camera.viewProjection,transformShadowPoint(transform,point));
        assert(std::abs(clip[3])>1e-6f);
        assert(std::abs(clip[0]/clip[3])<=1.00001f);
        assert(std::abs(clip[1]/clip[3])<=1.00001f);
        assert(clip[2]/clip[3]>=-1.00001f && clip[2]/clip[3]<=1.00001f);
    }
    assert(!fitDirectionalShadowCamera({0,0,0},{{local,identity}},512).valid);
    assert(!fitDirectionalShadowCamera({0,-1,0},{{local,identity}},300).valid);
    assert(!fitDirectionalShadowCamera({0,-1,0},{},512).valid);
}
