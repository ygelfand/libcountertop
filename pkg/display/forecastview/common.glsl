highp vec4 row(highp float x, float n) { return texture2D(t0, vec2(x, (n + 0.5) / 8.0)); }
highp vec4 grain(highp vec2 p) { return texture2D(t1, (fract(p) * 255.0 + 0.5) / 256.0); }

highp vec2 dice(highp vec2 cell) { return texture2D(t1, (mod(cell, 256.0) + 0.5) / 256.0).ba; }

float disc(highp vec2 d, float r) { return clamp(r - length(d) + 0.5, 0.0, 1.0); }

