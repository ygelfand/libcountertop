float rain(highp vec2 p, float unit, highp float t, float amount) {
	highp vec2 q = vec2(p.x + p.y * u[23], p.y) / unit;
	float sum = 0.0;
	for (int i = 0; i < 2; i++) {
		highp float k = 1.0 + 0.6 * float(i);
		highp float cx = q.x / (5.0 * k);
		highp float col = floor(cx);
		highp vec2 h = dice(vec2(col, 17.0 + 40.0 * float(i)));
		highp float y = q.y / (120.0 * k) - t * (4.2 - 1.0 * float(i)) * (0.8 + 0.4 * h.x) + h.y * 9.0;
		highp vec2 g = dice(vec2(col, floor(y) + 90.0 * float(i)));
		float on = step(g.x, amount * 0.6);
		highp float f = fract(y);
		float streak = smoothstep(0.62, 0.97, f) * step(f, 0.98) * (0.55 + 0.45 * g.y);
		float side = 1.0 - smoothstep(0.08, 0.20, abs(fract(cx) - 0.5));
		sum += on * streak * side * (0.8 - 0.25 * float(i));
	}
	return sum;
}

float snow(highp vec2 p, float unit, highp float t, float amount) {
	float sum = 0.0;
	for (int i = 0; i < 2; i++) {
		highp float k = 27.0 - 9.0 * float(i);
		highp vec2 q = p / (unit * k);
		highp float lane = floor(q.x);
		highp float pace = dice(vec2(lane, 200.0 + float(i))).x;
		q.y -= t * (1.3 - 0.3 * float(i)) * (0.75 + 0.5 * pace) + 20.0 * pace;
		highp vec2 h = dice(vec2(lane + 60.0 * float(i), floor(q.y)));
		vec2 at = fract(q) - vec2(0.2 + 0.6 * h.x + 0.12 * sin(t * 1.4 + 30.0 * h.y), 0.2 + 0.6 * h.y);
		float size = 0.055 + 0.075 * fract(h.x * 7.0 + h.y * 13.0);
		sum += step(fract(h.x * 3.0 + h.y * 5.0), amount) * (1.0 - smoothstep(size * 0.45, size, length(at)));
	}
	return min(sum, 1.0);
}

void main() {
	highp vec2 p = pixel();
	highp float t = u[0];
	float unit = u[2];
	vec4 still = texture2D(t3, vtex);
	vec3 col = still.rgb;
	float open = 1.0 - still.a;

	if (open > 0.07) {
		highp vec2 s = (p - vec2(u[16], u[17])) / unit;
		if (u[18] > 0.0 && dot(s, s) < 90000.0) {
			float d = length(s);
			vec3 warm = mix(vec3(1.0, 0.62, 0.36), vec3(1.0, 0.86, 0.55), u[37]);
			float fade = 1.0 - d / 300.0;
			col += open * u[18] * warm * fade * fade * (0.26 + 0.42 * exp(-d / 48.0));
			col = mix(col, mix(warm, vec3(1.0), 0.45), open * u[18] * disc(s, 34.0));
		}

		float dens = 0.0;
		highp float lift = (p.y - u[6]) / unit;
		if (abs(lift) < 128.0) {
			float cover = row(vtex.x, 0.0).a;
			float band = 1.0 - smoothstep(0.0, 1.0, abs(lift) / (62.0 + 66.0 * cover));
			if (band > 0.0 && cover > 0.03) {
				float day = row(vtex.x, 5.0).a;
				highp vec2 c = vec2(p.x / (unit * 620.0) - t * u[38], p.y / (unit * 326.0));
				float n = grain(c).r * 0.68 + grain(c * 2.7 + vec2(-t * u[38], 0.4)).g * 0.32;
				dens = smoothstep(0.80 - 0.52 * cover, 1.12 - 0.44 * cover, n + 0.30 * band) * band;
				if (dens > 0.0) {
					float up = 2.0 * (grain(c - vec2(0.0, 0.045)).r - grain(c).r);
					vec3 dark = mix(vec3(0.15, 0.17, 0.24), vec3(0.66, 0.70, 0.76), day);
					vec3 bright = mix(vec3(0.30, 0.33, 0.42), vec3(1.0, 0.99, 0.97), day);
					vec3 puff = mix(bright, dark, clamp(0.45 + 0.35 * cover - 1.1 * up + 0.0039 * lift, 0.0, 1.0));
					col = mix(col, puff, open * min(dens * 1.15, 0.94));
				}
			}
		}

		if (lift > -10.0) {
			vec4 fall = row(vtex.x, 3.0);
			float under = open * smoothstep(-10.0, 55.0, lift);
			if (fall.r > 0.02) col += vec3(0.62, 0.78, 0.98) * 0.62 * under * rain(p, unit, t, fall.r);
			if (fall.g > 0.02) col = mix(col, vec3(1.0), 0.9 * under * snow(p, unit, t, fall.g));
			if (fall.a > 0.02) {
				float day = row(vtex.x, 5.0).a;
				float mist = grain(vec2(p.x / (unit * 775.0) + t * 0.006, p.y / (unit * 238.0))).r;
				col = mix(col, mix(vec3(0.22, 0.25, 0.32), vec3(0.80, 0.83, 0.86), day), open * fall.a * (0.25 + 0.5 * mist));
			}
		}
		if (u[39] > 0.0) {
			col += open * row(vtex.x, 3.0).b * u[39] * vec3(0.55, 0.6, 0.8) * (0.25 + dens);
		}
	}

	highp float run = (p.x - u[40]) / unit;
	if (abs(run) < 60.0 && p.y > u[3] - 12.0 * unit && p.y < u[4] + 12.0 * unit) {
		float reach = 2.5 / 512.0;
		highp float a = mix(u[4], u[3], row(vtex.x - reach, 2.0).a);
		highp float b = mix(u[4], u[3], row(vtex.x + reach, 2.0).a);
		highp float slope = (b - a) / (2.0 * reach * res.x);
		float off = abs(p.y - 0.5 * (a + b)) / (unit * sqrt(1.0 + slope * slope));
		col = mix(col, vec3(1.0), 0.6 * (1.0 - abs(run) / 60.0) * (1.0 - smoothstep(1.4, 3.2, off)) * step(u[7], p.x) * step(p.x, u[42]));
	}

	if (p.y >= u[10] && u[15] > 0.5) {
		highp float along = p.x - u[12];
		highp float pitch = u[13] + u[14];
		highp float i = floor(along / pitch);
		highp vec2 q = vec2(along - i * pitch, p.y - u[10]);
		highp vec2 half2 = vec2(u[13], u[11]) * 0.5;
		highp vec2 b = abs(q - half2) - half2 + 16.0 * unit;
		float edge = length(max(b, 0.0)) + min(max(b.x, b.y), 0.0) - 16.0 * unit;
		if (along >= 0.0 && i < u[15] && edge < 0.0) {
			vec4 w = row((u[12] + i * pitch + 0.5 * u[13]) / res.x, 6.0);
			float fade = 1.0 - 0.7 * q.y / u[11];
			if (w.g > 0.05) col += vec3(0.6, 0.72, 0.9) * 0.45 * fade * rain(p + 300.0 * i, unit * 0.62, t, w.g);
			if (w.b > 0.05) col = mix(col, vec3(1.0), 0.8 * fade * snow(p + 300.0 * i, unit * 0.62, t, w.b));
			if (abs(i - u[36]) < 0.5) col += 0.08 + 0.6 * smoothstep(-3.0 * unit, -1.0 * unit, edge);
		}
	}

	if (abs(p.x - u[1]) < 40.0 * unit) {
		float stem = step(u[41], p.y) * step(p.y, u[9] - 8.0 * unit);
		col = mix(col, vec3(1.0), 0.6 * stem * (1.0 - smoothstep(0.7 * unit, 1.7 * unit, abs(p.x - u[1]))));
		highp vec2 k = (p - vec2(u[1], u[41])) / unit;
		col += vec3(0.22) * exp(-length(k) / 9.0);
		col = mix(col, vec3(1.0), disc(k, 10.0));
	}

	gl_FragColor = vec4(clamp(col, 0.0, 1.0), 1.0);
}
