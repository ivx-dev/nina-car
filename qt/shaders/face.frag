// face.frag: her face's frames on face.vert's grid: the base and the four overlays (talk-a, talk-b, blink, smile) with
// their crossfade weights (nina-card.js gl3d's mix). Each overlay differs from the base only at its patch: the
// differences add.
#version 440
layout(location = 0) in vec2 tc;
layout(location = 0) out vec4 fragColor;
layout(std140, binding = 0) uniform buf {
    mat4 qt_Matrix;
    float qt_Opacity;
    float w1; float w2; float w3; float w4;
    float zoom;
    vec2 turn;
    vec2 vis;
    vec2 org;
    vec2 size;
};
layout(binding = 1) uniform sampler2D t0;
layout(binding = 2) uniform sampler2D t1;
layout(binding = 3) uniform sampler2D t2;
layout(binding = 4) uniform sampler2D t3;
layout(binding = 5) uniform sampler2D t4;

void main() {
    vec4 c = texture(t0, tc);
    vec4 o = c + w1 * (texture(t1, tc) - c) + w2 * (texture(t2, tc) - c)
               + w3 * (texture(t3, tc) - c) + w4 * (texture(t4, tc) - c);
    fragColor = vec4(clamp(o.rgb, 0.0, 1.0), 1.0) * qt_Opacity;
}
