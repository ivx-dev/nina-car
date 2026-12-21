// face.frag: her face in one shader (nina-card.js gl3d, ported): the base frame and the four overlays (talk-a, talk-b,
// blink, smile) with their crossfade weights, each pixel shifted by the persona's depth map along a slow drift, so her
// head seems to turn a little. Each overlay differs from the base only at its patch: the differences add.
#version 440
layout(location = 0) in vec2 qt_TexCoord0;
layout(location = 0) out vec4 fragColor;
layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    float w1; float w2; float w3; float w4;
    float zoom;
    vec2 off;   // the drift (her head's turn)
    vec2 vis;   // the part of the frame seen (cover)
    vec2 org;   // its corner (object-position 50% 35%)
};
layout(binding = 1) uniform sampler2D t0;
layout(binding = 2) uniform sampler2D t1;
layout(binding = 3) uniform sampler2D t2;
layout(binding = 4) uniform sampler2D t3;
layout(binding = 5) uniform sampler2D t4;
layout(binding = 6) uniform sampler2D td;

void main() {
    vec2 uv = org + ((qt_TexCoord0 - 0.5) / zoom + 0.5) * vis;
    float d = texture(td, uv).r;
    uv += off * (d - 0.45);
    vec4 c = texture(t0, uv);
    vec4 o = c + w1 * (texture(t1, uv) - c) + w2 * (texture(t2, uv) - c)
               + w3 * (texture(t3, uv) - c) + w4 * (texture(t4, uv) - c);
    fragColor = vec4(clamp(o.rgb, 0.0, 1.0), 1.0) * qt_Opacity;
}
