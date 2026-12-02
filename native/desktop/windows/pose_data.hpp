#pragma once
#include "transport.hpp"
#include <cmath>
#include <stdexcept>

// The host and runtime provide the same full world matrices. Keep affine data
// intact rather than decomposing parent-induced shear into a quaternion/scale.
namespace poseio {
inline void apply(Pose &target, const Json &source) {
    auto next = target;
    next.p = source.at("p").get<std::array<float, 3>>();
    next.q = source.at("q").get<std::array<float, 4>>();
    for (float value : next.p)
        if (!std::isfinite(value)) throw std::runtime_error("invalid pose position");
    for (float value : next.q)
        if (!std::isfinite(value)) throw std::runtime_error("invalid pose rotation");
    next.matrix.reset();
    if (source.contains("matrix")) {
        auto matrix = source.at("matrix").get<editorview::Matrix>();
        for (float value : matrix)
            if (!std::isfinite(value)) throw std::runtime_error("invalid pose matrix");
        if (matrix[3] != 0 || matrix[7] != 0 || matrix[11] != 0 || matrix[15] != 1)
            throw std::runtime_error("non-affine pose matrix");
        next.matrix = matrix;
        next.p = {matrix[12], matrix[13], matrix[14]};
    }
    target = next;
}

inline std::unordered_map<std::string, Pose> scene(const Json &scene, std::string &actor, float &extent) {
    std::unordered_map<std::string, Pose> result;
    actor.clear();
    extent = 10;
    for (const auto &object : scene.at("objects")) {
        Pose pose;
        pose.p = {object.at("x").get<float>(), object.at("y").get<float>(), object.at("z").get<float>()};
        pose.scale = object.value("scale", 1.f);
        const auto id = object.at("id").get<std::string>();
        if (object.value("type", "") == "player" || object.value("components",Json::object()).contains("controller")) {
            actor = id;
            if (object.value("type", "") == "player") pose.q = {0, std::sin(.325f), 0, std::cos(.325f)};
        }
        result.emplace(id, pose);
    }
    if (scene.contains("transforms")) {
        for (const auto &transform : scene.at("transforms")) {
            auto it = result.find(transform.at("id").get<std::string>());
            if (it != result.end()) apply(it->second, transform);
        }
    }
    for (const auto &[id, pose] : result)
        extent = std::max({extent, std::abs(pose.p[0])+2, std::abs(pose.p[2])+2});
    return result;
}
} // namespace poseio
