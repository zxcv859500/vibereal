#include "../native/desktop/shared/viewport_camera.hpp"

#include <cstdio>
#include <cstdlib>

using namespace editorview;

namespace {
void require(bool ok, const char *message) {
    if (!ok) {
        std::fprintf(stderr, "Camera regression: %s\n", message);
        std::exit(1);
    }
}

bool near(float a, float b) { return std::abs(a - b) < .0002f; }

Vec project(const Matrix &matrix, const Vec &point) {
    std::array<float, 4> clip{};
    for (int row = 0; row < 4; ++row)
        clip[row] = matrix[row] * point[0] + matrix[row + 4] * point[1] +
                    matrix[row + 8] * point[2] + matrix[row + 12];
    require(clip[3] > 0, "projected point behind eye");
    return {clip[0] / clip[3], clip[1] / clip[3], clip[2] / clip[3]};
}

void checkProjection(Projection mode, float aspect) {
    Camera camera;
    camera.mode = mode;
    camera.orbit(38, -15);
    camera.pivot = {1, 2, -3};
    camera.dolly(2);
    const Matrix matrix = camera.matrix(aspect);
    for (float x : {-.95f, 0.f, .83f}) {
        for (float y : {-.81f, 0.f, .9f}) {
            const Ray ray = camera.ray(x, y, aspect);
            for (float distance : {5.f, 50.f, 260.f}) {
                const Vec screen = project(matrix, add(ray.origin, ray.direction, distance));
                require(near(screen[0], x) && near(screen[1], y), "ray misses projected pixel");
            }
        }
    }

    const Vec actor{12, 4, -7};
    camera.focus(actor, 2, aspect);
    const Vec center = project(camera.matrix(aspect), actor);
    require(near(center[0], 0) && near(center[1], 0), "focus misses actor center");
    const Vec edge = project(camera.matrix(aspect), add(actor, camera.axes().up, 2));
    require(edge[1] > .2f && edge[1] < 1, "focused actor bounds do not fit");
    camera.pan(19, -20, aspect, 400);
    const Vec shifted = project(camera.matrix(aspect), actor);
    require(near(shifted[0], 38.f / (400 * aspect)) && near(shifted[1], .1f), "pan direction or angular size changed");
}

void checkOrientationAndPlayView() {
    Camera edit;
    require(edit.mode == Projection::perspective, "wrong default projection");
    edit.mode = Projection::top;
    require(edit.axes().back == Vec{0, 1, 0} && edit.axes().up == Vec{0, 0, -1}, "top view orientation");
    edit.mode = Projection::front;
    require(edit.axes().back == Vec{0, 0, 1} && edit.axes().right == Vec{1, 0, 0}, "front view orientation");
    edit.mode = Projection::right;
    require(edit.axes().back == Vec{1, 0, 0} && edit.axes().right == Vec{0, 0, -1}, "right view orientation");

    edit.focus({4, 5, 6}, 2, 1.5f);
    const Matrix edited = edit.matrix(1.5f);
    Camera play = edit;
    play.game = true;
    play.pivot = {8, 1, -2};
    const Matrix frame = play.matrix(1.5f);
    require(play.axes().up[1] > 0 && play.axes().back[2] > .5f, "play camera inherits edit projection");
    for (auto mode : {Projection::perspective, Projection::top, Projection::front, Projection::right}) {
        play.mode = mode;
        play.orbit(20, 5);
        play.pan(10, 15, 1.5f, 400);
        play.dolly(3);
        require(play.matrix(1.5f) == frame, "edit controls changed play framing");
    }
    require(edit.matrix(1.5f) == edited && edited != frame, "edit and play camera framing must be independent");
}

void checkMeshPicking() {
    // Each native vertex stores XYZ position followed by RGB.
    const float triangle[] = {-2, -2, 0, 1, 1, 1,   2, -2, 0, 1, 1, 1,   0, 2, 0, 1, 1, 1};
    const Bounds bounds(triangle, 3);
    const Ray ray{{0, 0, 4}, {0, 0, -1}};
    float nearest = std::numeric_limits<float>::infinity();
    require(intersectMesh(ray, bounds, triangle, 3, nearest) && near(nearest, 4), "initial triangle miss");
    const float quad[] = {-2,-2,0,1,1,1, 2,-2,0,1,1,1, 2,2,0,1,1,1, -2,2,0,1,1,1};
    const uint32_t quadIndices[]={0,1,2,0,2,3};
    nearest=std::numeric_limits<float>::infinity();
    require(intersectMesh(ray,Bounds(quad,4),quad,4,nearest,quadIndices,6)&&near(nearest,4),"indexed imported mesh miss");
    Matrix model = identity;
    model[14] = 2;
    require(intersectMesh(inModel(ray, model), bounds, triangle, 3, nearest) && near(nearest, 2), "front mesh must win");
    require(!intersectMesh(ray, bounds, triangle, 3, nearest), "farther mesh replaced nearest hit");
    model[14] = 6;
    require(!intersectMesh(inModel(ray, model), bounds, triangle, 3, nearest), "mesh behind ray was selected");

    // Rotate the triangle 90 degrees about Y, then translate it to world X=1.
    model = {0, 0, -1, 0,   0, 1, 0, 0,   1, 0, 0, 0,   1, 0, 0, 1};
    const Ray side{{5, 0, 0}, {-1, 0, 0}};
    nearest = std::numeric_limits<float>::infinity();
    require(intersectMesh(inModel(side, model), bounds, triangle, 3, nearest) && near(nearest, 4), "rotated mesh miss");
    const Ray outsideFace{{5, 1.8f, -1.8f}, {-1, 0, 0}};
    nearest = std::numeric_limits<float>::infinity();
    require(!intersectMesh(inModel(outsideFace, model), bounds, triangle, 3, nearest), "bounds hit outside triangle");

    // Parent non-uniform scale combined with a rotated child introduces shear.
    // Picking must invert that affine matrix while retaining world ray distance.
    model = {2, 0, 0, 0,   1, .5f, 0, 0,   0, 0, 3, 0,   4, 2, 1, 1};
    const Ray world{{4, 2, 10}, {0, 0, -1}};
    nearest = std::numeric_limits<float>::infinity();
    require(intersectMesh(inModel(world, model), bounds, triangle, 3, nearest) && near(nearest, 9),
            "scaled/sheared mesh has wrong world hit distance");
    model[14] = 3;
    require(intersectMesh(inModel(world, model), bounds, triangle, 3, nearest) && near(nearest, 7),
            "closer scaled mesh must win picking");
    require(near(bounds.transformedRadius(model), std::sqrt(37.f)), "affine bounds radius is not conservative");
    model[0] = 0;
    require(!inModel(world, model).valid && !intersectMesh(inModel(world, model), bounds, triangle, 3, nearest),
            "singular model must not be pickable");
}

void checkScaledFocus() {
    for (auto mode : {Projection::perspective, Projection::top, Projection::front, Projection::right}) {
        for (float aspect : {.72f, 1.95f}) {
            for (float radius : {.002f, 100.f, 1000.f}) {
                Camera camera;
                camera.mode = mode;
                camera.focus({12, 3, -8}, radius, aspect);
                const auto matrix = camera.matrix(aspect);
                for (const auto &axis : {camera.axes().right, camera.axes().up, camera.axes().back}) {
                    for (float direction : {-1.f, 1.f}) {
                        const auto edge = project(matrix, add(camera.pivot, axis, radius * direction));
                        require(std::abs(edge[0]) < 1 && std::abs(edge[1]) < 1 && std::abs(edge[2]) < 1,
                                "focused scaled bounds are clipped");
                    }
                }
                camera.dolly(0);
                require(camera.matrix(aspect) == matrix, "first wheel event snapped focused camera zoom");
                camera.reset();
                require(camera.zoom == 1 && camera.pivot == Vec{0,-1,0}, "focus reset did not restore default camera");
            }
        }
    }
}
} // namespace

int main() {
    for (auto mode : {Projection::perspective, Projection::top, Projection::front, Projection::right})
        for (float aspect : {.72f, 1.f, 1.95f, 3.4f})
            checkProjection(mode, aspect);
    checkOrientationAndPlayView();
    checkMeshPicking();
    checkScaledFocus();
    std::puts("Viewport camera OK: 432 ray/projection round trips, focus/pan, play framing, affine picking and scaled focus");
}
