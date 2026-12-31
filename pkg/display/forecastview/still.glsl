void main() {
	highp vec2 p = pixel();
	float unit = u[2];
	highp float x = vtex.x;
	highp vec4 skyTop = row(x, 0.0);
	highp vec4 skyLow = row(x, 1.0);
	highp vec4 line = row(x, 2.0);
	highp vec4 more = row(x, 5.0);
	highp float reach = 2.5 / 512.0;
	highp float left = mix(u[4], u[3], row(x - reach, 2.0).a);
	highp float right = mix(u[4], u[3], row(x + reach, 2.0).a);
	highp float liney = 0.5 * (left + right);
	highp float ground = u[4] + 90.0 * unit;

	highp float down = p.y / ground;
	vec3 col = mix(skyTop.rgb, skyLow.rgb, smoothstep(0.25, 1.05, down));

	if (p.y < ground) {
		if (skyLow.a > 0.02) {
			highp vec2 q = p / (unit * 21.0);
			highp vec2 h = dice(floor(q));
			vec2 at = fract(q) - 0.2 - 0.6 * h;
			float glint = fract(h.x * 5.0 + h.y * 11.0);
			col += step(0.72, glint) * 0.9 * skyLow.a * (1.0 - 0.7 * down) *
				(1.0 - smoothstep(0.02, 0.03 + 0.05 * h.y, length(at)));
		}

		highp vec2 m = (p - vec2(u[19], u[20])) / unit;
		float lit = disc(m, 24.0);
		highp float edge = cos(6.2831853 * u[22]) * sqrt(max(576.0 - m.y * m.y, 0.0));
		float side = u[22] < 0.5 ? m.x - edge : -m.x - edge;
		lit *= clamp(side + 0.5, 0.0, 1.0);
		col += u[21] * vec3(0.55, 0.62, 0.8) * 0.3 * exp(-length(m) / 46.0);
		col = mix(col, vec3(0.94, 0.95, 0.99), u[21] * lit);

		highp float ay = mix(u[4] - 6.0 * unit, u[5], more.g);
		float dash = step(fract(p.x / (unit * 11.0)), 0.36);
		col = mix(col, vec3(1.0, 0.95, 0.85), 0.42 * dash * more.b * step(ay, liney - 10.0 * unit) * step(u[7], p.x) * step(p.x, u[42]) *
			(1.0 - smoothstep(0.6 * unit, 1.9 * unit, abs(p.y - ay))));
	}

	vec3 ink = vec3(0.035, 0.052, 0.105);
	float cover = 0.94 * smoothstep(u[4] - 60.0 * unit, u[4] + 105.0 * unit, p.y);
	col = mix(col, ink, cover);

	float within = smoothstep(u[7] - 1.0, u[7] + 1.0, p.x) * (1.0 - smoothstep(u[42] - 1.0, u[42] + 1.0, p.x));
	float guess = row(x, 7.0).a;
	float ahead = within * (1.0 - 0.6 * guess);
	highp float slope = (right - left) / (2.0 * reach * res.x);
	highp float off = (p.y - liney) / sqrt(1.0 + slope * slope);
	float below = max(p.y - liney, 0.0) / (125.0 * unit);
	col = mix(col, line.rgb, ahead * 0.36 * step(0.0, p.y - liney) * exp(-3.2 * below) * step(below, 1.0));
	col += ahead * line.rgb * 0.30 * exp(-abs(off) / (8.0 * unit));
	float body = 1.0 - smoothstep(2.0 * unit, 3.2 * unit, abs(off));
	col = mix(col, mix(line.rgb, vec3(1.0), 0.22), ahead * body);
	cover = max(cover, max(within * body, smoothstep(-1.0, 1.0, off)));

	if (p.y > ground - 60.0 * unit && p.y < u[9]) {
		ahead = within * (1.0 - guess);
		highp vec4 v = row(x, 4.0);
		for (int i = 0; i < 4; i++) {
			if (float(i) >= u[8]) break;
			highp float base = u[24 + 2 * i];
			highp float tall = u[25 + 2 * i];
			float kind = u[32 + i];
			float share = i == 0 ? v.r : i == 1 ? v.g : i == 2 ? v.b : v.a;
			vec3 tint = kind < 0.5 ? vec3(0.38, 0.65, 0.98) : kind < 1.5 ? vec3(0.58, 0.84, 0.80) :
				kind < 2.5 ? vec3(0.63, 0.59, 0.92) : vec3(0.98, 0.75, 0.35);
			highp float at = (base - p.y) / tall;
			if (at < -0.05 || at > 1.05) continue;
			float soft = 1.0 / tall;
			if (kind > 0.5 && kind < 1.5) {
				float g = clamp((more.r - at) / soft, 0.0, 1.0) * step(0.0, at);
				col = mix(col, tint, ahead * g * 0.30);
			}
			float body = clamp((share - at) / soft, 0.0, 1.0) * step(0.0, at);
			float depth = clamp(at / max(share, 0.02), 0.0, 1.0);
			col = mix(col, tint, ahead * body * (0.22 + 0.68 * depth));
			col = mix(col, tint, within * 0.45 * (1.0 - smoothstep(0.4 * unit, 1.4 * unit, abs(p.y - base))));
		}
	}

	if (p.y >= u[10] && u[15] > 0.5) {
		highp float along = p.x - u[12];
		highp float pitch = u[13] + u[14];
		highp float i = floor(along / pitch);
		highp vec2 q = vec2(along - i * pitch, p.y - u[10]);
		if (along >= 0.0 && i < u[15] && q.x < u[13]) {
			highp float mid = (u[12] + i * pitch + 0.5 * u[13]) / res.x;
			highp vec4 w = row(mid, 6.0);
			highp vec4 span = row(mid, 7.0);
			highp vec2 half2 = vec2(u[13], u[11]) * 0.5;
			highp vec2 b = abs(q - half2) - half2 + 16.0 * unit;
			float inside = clamp(0.5 - (length(max(b, 0.0)) + min(max(b.x, b.y), 0.0) - 16.0 * unit), 0.0, 1.0);
			float fy = q.y / u[11];
			float gloom = clamp(max(w.r * 0.75, max(w.g, w.b)) * 1.1, 0.0, 1.0);
			vec3 tile = mix(mix(vec3(0.17, 0.44, 0.73), vec3(0.45, 0.68, 0.87), fy),
				mix(vec3(0.24, 0.29, 0.38), vec3(0.42, 0.48, 0.57), fy), gloom);
			highp vec2 sd = (q - vec2(u[13] - 26.0 * unit, 26.0 * unit)) / unit;
			float shine = 1.0 - smoothstep(0.55, 0.8, w.r);
			tile += shine * vec3(1.0, 0.8, 0.45) * 0.3 * exp(-length(sd) / 13.0);
			tile = mix(tile, vec3(1.0, 0.89, 0.62), shine * disc(sd, 11.0));
			highp vec2 cp = vec2(q.x / (unit * 420.0) + i * 0.37, q.y / (unit * 230.0));
			float cn = (0.7 * grain(cp).r + 0.3 * grain(cp * 2.3).g) + 0.35 * (1.0 - fy / 0.42);
			tile = mix(tile, vec3(0.86, 0.88, 0.92) - 0.35 * gloom, 0.8 * smoothstep(1.02 - 0.42 * w.r, 1.34 - 0.42 * w.r, cn) * step(0.15, w.r));
			tile = mix(tile, ink, 0.5 * smoothstep(0.4, 1.0, fy));
			if (span.b > 0.5) {
				highp float rx = (q.x - 14.0 * unit) / (u[13] - 28.0 * unit);
				highp float ry = abs(q.y - u[11] + 13.0 * unit);
				float bar = (1.0 - smoothstep(2.4 * unit, 3.6 * unit, ry)) * step(0.0, rx) * step(rx, 1.0);
				tile = mix(tile, vec3(1.0), 0.2 * bar);
				vec3 hot = mix(texture2D(t2, vec2(span.r, 0.5)).rgb, texture2D(t2, vec2(span.g, 0.5)).rgb,
					clamp((rx - span.r) / max(span.g - span.r, 0.01), 0.0, 1.0));
				tile = mix(tile, hot, bar * step(span.r, rx) * step(rx, span.g));
			}
			col = mix(col, tile, inside);
		}
	}

	col += (grain(p / 256.0).b - 0.5) / 160.0;
	gl_FragColor = vec4(clamp(col, 0.0, 1.0), clamp(cover, 0.0, 1.0));
}
