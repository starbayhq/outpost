// The parts every drawing is made of: land, mesas, rocks, ripples, stars and the base itself.
//
// Shapes are flat polygons in the colors of src/styles/art.css, so one file serves light and dark.
// Rocks, ripples and stars are scattered with a seeded random number, so the same script always
// draws the same picture.

/** A small random number generator (mulberry32). The same seed gives the same numbers. */
export function random(seed) {
  return () => {
    seed = seed + 0x6d2b79f5 | 0;
    let t = Math.imul(seed ^ seed >>> 15, 1 | seed);
    t = t + Math.imul(t ^ t >>> 7, 61 | t) ^ t;
    return ((t ^ t >>> 14) >>> 0) / 4294967296;
  };
}

const n = value => (Math.round(value * 10) / 10).toString();
const points = list => list.map(([x, y]) => `${n(x)} ${n(y)}`).join('L');

/** A filled polygon. Several lists of points make one path. */
export const shape = (fill, ...lists) => `<path fill="var(--art-${fill})" d="${lists.map(list => `M${points(list)}Z`).join('')}"/>`;
export const line = (stroke, width, ...lists) => `<path fill="none" stroke="var(--art-${stroke})" stroke-width="${n(width)}" d="${lists.map(list => `M${points(list)}`).join('')}"/>`;
export const disc = (fill, x, y, r) => `<circle fill="var(--art-${fill})" cx="${n(x)}" cy="${n(y)}" r="${n(r)}"/>`;
export const part = (name, ...content) => `<g data-part="${name}">${content.join('')}</g>`;
export const place = (x, y, scale, ...content) => `<g transform="translate(${n(x)} ${n(y)}) scale(${scale})">${content.join('')}</g>`;
/** A box with its corners cut off. */
export const cut = (x, y, width, height, corner) => [
  [x + corner, y], [x + width - corner, y], [x + width, y + corner], [x + width, y + height - corner],
  [x + width - corner, y + height], [x + corner, y + height], [x, y + height - corner], [x, y + corner]
];
export const box = (x, y, width, height) => [[x, y], [x + width, y], [x + width, y + height], [x, y + height]];

/** The height of a ridge at x. */
export function heightAt(ridge, x) {
  const next = ridge.findIndex(point => point[0] >= x);
  if (next <= 0) return ridge.at(next < 0 ? -1 : 0)[1];
  const [[x0, y0], [x1, y1]] = [ridge[next - 1], ridge[next]];
  return y0 + (y1 - y0) * (x - x0) / (x1 - x0);
}

/** Break the long edges of a ridge into smaller ones, about `size` units long, and roughen them. */
export function jag(list, { size = 70, rough = 0.1, seed = 1 } = {}) {
  const rand = random(seed), out = [list[0]];
  for (let index = 1; index < list.length; index++) {
    const [x0, y0] = list[index - 1], [x1, y1] = list[index];
    const length = Math.hypot(x1 - x0, y1 - y0), pieces = Math.max(1, Math.round(length / size));
    for (let piece = 1; piece < pieces; piece++) {
      const along = (piece + (rand() - 0.5) * 0.6) / pieces, off = (rand() - 0.5) * 2 * rough * length / pieces;
      out.push([x0 + (x1 - x0) * along - (y1 - y0) / length * off, y0 + (y1 - y0) * along + (x1 - x0) / length * off]);
    }
    out.push([x1, y1]);
  }
  return out;
}

/** Land from a ridge down to `foot`. */
export const land = (fill, ridge, foot = 1000) => shape(fill, [...ridge, [ridge.at(-1)[0], foot], [ridge[0][0], foot]]);

/** Where a polyline crosses the height y, for clipping layers to the side of a cliff. */
const across = (side, y) => {
  for (let index = 1; index < side.length; index++) {
    const [[x0, y0], [x1, y1]] = [side[index - 1], side[index]];
    if (y <= Math.max(y0, y1) && y >= Math.min(y0, y1) && y0 !== y1) return x0 + (x1 - x0) * (y - y0) / (y1 - y0);
  }
  return side.at(-1)[0];
};

/** The light along an edge: a thin band that tapers to nothing at both ends. */
export const rim = (edge, width) => [...edge, ...edge.slice(1, -1).toReversed().map(([x, y], index, list) => [x + width * Math.min(1, (index + 1) / 2, (list.length - index) / 2), y + Math.abs(width) * 0.2])];

/**
 * A mesa: a flat top, a cliff with columns and layers, and a slope of fallen rock. The low sun at
 * `sun` lights only the side that faces it.
 */
export function mesa({ x, top, width, foot, seed, tone = 'mesa', sun = 2168, cliff = 0.56, spread = 0.62, profile = false }) {
  const rand = random(seed), height = foot - top, shelf = top + height * cliff;
  const left = x - width / 2, right = x + width / 2, reach = height * (1 - cliff) * spread * 1.8;
  // The top, in blocks
  const crown = [];
  for (let at = left; at < right - 5;) {
    const step = Math.min(right - at, Math.max(12, width * (0.06 + rand() * 0.2)));
    const outer = Math.min(1, Math.min(at - left, right - at - step) / (width * 0.18) + 0.1), y = top + height * (0.02 + 0.09 * (1 - outer) + 0.045 * rand() ** 2);
    crown.push([at + (at === left ? 0 : 1.5), y], [at + step, y]);
    at += step;
  }
  const side = (edge, out, from) => [[edge, from], ...[0.16, 0.34, 0.4, 0.66, 0.72, 1].map((along, index) => [edge + out * (index * 2.6 + (index % 2 ? 4.5 : 0) + rand() * 4) * Math.min(1.3, height / 220), from + (shelf - from) * along])];
  const leftSide = side(left, -1, crown[0][1]), rightSide = side(right, 1, crown.at(-1)[1]);
  const slopeOf = (edge, out, s) => jag([[edge.at(-1)[0] - out * 5, shelf - height * 0.03], [edge.at(-1)[0] + out * reach * 0.2, shelf + (foot - shelf) * 0.3], [edge.at(-1)[0] + out * reach * 0.52, shelf + (foot - shelf) * 0.64], [edge.at(-1)[0] + out * reach, foot]], { size: 34, rough: 0.1, seed: s });
  const leftSlope = slopeOf(leftSide, -1, seed), rightSlope = slopeOf(rightSide, 1, seed + 1);
  const fan = [];
  for (let at = left + width * 0.03; at < right; at += width * (0.1 + rand() * 0.12)) {
    const w = width * (0.05 + rand() * 0.06), lean = (at - x) / width * reach * 1.5, short = 0.55 + rand() * 0.45;
    fan.push([[at, shelf], [at + w * 0.45, shelf - height * (0.04 + rand() * 0.1)], [at + w, shelf], [at + w + lean * short + w * 0.5, shelf + (foot - shelf) * short], [at + lean * short - w * 0.2, shelf + (foot - shelf) * short]]);
  }
  const columns = [], edges = [];
  for (let at = left + width * 0.05; at < right - width * 0.05; at += width * (0.07 + rand() * 0.11)) {
    const w = width * (0.018 + rand() * 0.055), from = heightAt(crown, at + w / 2) + height * (0.015 + rand() * 0.07), to = shelf - height * rand() * 0.14;
    columns.push([[at, from], [at + w, from + height * 0.02], [at + w * 0.9, to], [at + w * 0.35, to + height * 0.03 * rand()], [at + w * 0.12, (from + to) / 2]]);
    if (rand() < 0.6) edges.push(sun < x ? [[at + w, from + height * 0.02], [at + w + width * 0.012, from + height * 0.05], [at + w * 0.9, to]] : [[at, from], [at - width * 0.012, from + height * 0.04], [at + w * 0.12, (from + to) / 2]]);
  }
  const layer = (share, thick) => {
    const y = top + height * share, a = across(leftSide, y), b = across(rightSide, y);
    const wave = [0, 0.13, 0.31, 0.47, 0.66, 0.84, 1].map((along, index) => [a + (b - a) * along, y + (index % 2 ? 1.5 : -1) * height / 200]);
    return [...wave, ...wave.toReversed().map(([px, py], index) => [px, py + thick * height * (index % 3 ? 1 : 0.5)])];
  };
  const fromLeft = sun < x, inward = fromLeft ? 1 : -1;
  return [
    shape(`${tone}-talus`, [...leftSlope.toReversed(), ...rightSlope]),
    shape(`${tone}-fan`, ...fan),
    shape(tone, [...crown, ...rightSide.slice(1), ...leftSide.slice(1).toReversed()]),
    profile
      ? shape(`${tone}-layer`, layer(0.19, 0.045), layer(0.37, 0.09), layer(0.56, 0.027))
        + shape('stratum', layer(0.23, 0.017), layer(0.46, 0.028))
      : shape(`${tone}-layer`, layer(cliff * 0.3, 0.016), layer(cliff * 0.56, 0.026), layer(cliff * 0.8, 0.012)),
    shape(`${tone}-shade`, ...columns),
    shape(`${tone}-lit`, rim(fromLeft ? leftSide : rightSide, inward * Math.min(9, width * 0.036)), rim(fromLeft ? leftSlope : rightSlope, inward * Math.min(7, width * 0.03)), ...edges)
  ].join('');
}

/** A rock with a lit edge and a long shadow that points away from the sun. */
export function rock(x, y, size, rand, { sun = 2168, tone = 'rock', shadow = 'ground-shadow', long = 2.4 } = {}) {
  const lean = (x - sun) / 900, h = size * (0.5 + rand() * 0.4), w = size * (0.8 + rand() * 0.5);
  const top = [[-w / 2, 0], [-w * (0.42 - rand() * 0.1), -h * (0.5 + rand() * 0.2)], [-w * (0.05 + rand() * 0.15), -h], [w * (0.2 + rand() * 0.12), -h * (0.8 + rand() * 0.15)], [w * 0.48, -h * (0.3 + rand() * 0.2)], [w / 2, 0]].map(([dx, dy]) => [x + dx, y + dy]);
  const away = [x + lean * size * long, y + size * long * 0.34];
  const inner = lean > 0 ? [top[1], top[2], [top[2][0] + w * 0.08, top[2][1] + h * 0.24], [top[1][0] + w * 0.12, top[1][1] + h * 0.12]] : [top[2], top[3], top[4], [top[3][0] - w * 0.06, top[3][1] + h * 0.26]];
  return shape(shadow, [[x - w / 2, y], [x + w / 2, y], [away[0] + w * 0.12, away[1]], [away[0] - w * 0.2, away[1]]])
    + shape(tone, top) + shape(`${tone}-lit`, inner);
}

/** A crater, seen from low above the ground. */
export function crater(x, y, rx, ry) {
  const oval = (wide, high, dy = 0) => Array.from({ length: 22 }, (_, index) => {
    const a = index / 22 * 2 * Math.PI, rough = 1 + 0.035 * Math.sin(index * 2.7);
    return [x + Math.cos(a) * wide * rough, y + dy + Math.sin(a) * high * rough];
  });
  const outer = oval(rx, ry), inner = oval(rx * 0.86, ry * 0.7, ry * 0.05), floor = oval(rx * 0.66, ry * 0.42, ry * 0.2);
  return shape('ground-lit', outer) + shape('ground-far', oval(rx * 0.97, ry * 0.92, -ry * 0.12)) + shape('ground-shadow', inner) + shape('ground', floor);
}

/**
 * Ripples in the sand: long thin crests, small near the horizon and wider toward us.
 * `skip` keeps a place quiet.
 */
export function ripples(seed, { from, to, top, bottom, rows, skip = () => false }) {
  const rand = random(seed), lit = [], shade = [];
  for (let row = 0; row < rows; row++) {
    const depth = ((row + 0.5) / rows) ** 1.7, y = top + (bottom - top) * depth;
    const length = 46 + 250 * depth, height = 1.6 + 6.5 * depth;
    for (let x = from + rand() * length; x < to; x += length * (0.9 + rand() * 1.9)) {
      const w = length * (0.55 + rand() * 0.7), dy = (rand() - 0.5) * (bottom - top) / rows * 1.6;
      if (skip(x + w / 2, y + dy, w)) continue;
      const peak = 0.35 + rand() * 0.3;
      lit.push([[x, y + dy], [x + w * peak, y + dy - height], [x + w, y + dy], [x + w * (peak + 0.05), y + dy - height * 0.35]]);
      shade.push([[x + w * 0.04, y + dy + 0.4], [x + w * (peak + 0.05), y + dy - height * 0.3], [x + w, y + dy + 0.4], [x + w * (peak + 0.12), y + dy + height * 0.85]]);
    }
  }
  return shape('ground-shadow', ...shade) + shape('ground-lit', ...lit);
}

export function stars(count, { from, to, top, bottom, seed, avoid = () => false }) {
  const rand = random(seed);
  let sky = '';
  while (count--) {
    const x = from + (to - from) * rand(), y = top + (bottom - top) * rand() ** 1.3;
    if (!avoid(x, y)) sky += `<circle cx="${n(x)}" cy="${n(y)}" r="${n(1.2 + rand() ** 4 * 2)}"/>`;
  }
  return `<g fill="var(--art-star)">${sky}</g>`;
}

/** The shadow of something on the ground between x0 and x1, away from a sun behind it. */
export function shadow(x0, x1, y, length, { sun = 2168, lean = 0.3, narrow = 0.1 } = {}) {
  const width = x1 - x0, away = x => x + (x - sun) * lean * length / 90;
  return [[x0, y], [x1, y], [away(x1), y + length * 0.86], [away(x1) - width * narrow, y + length], [away(x0) + width * narrow, y + length], [away(x0), y + length * 0.86]];
}

/** A thin band of cloud or dust: a lens with a bend in it. */
export const streak = (fill, x, y, width, height, bend = 0.42) =>
  shape(fill, [[x, y], [x + width * bend, y - height / 2], [x + width, y + height * 0.08], [x + width * 0.62, y + height / 2], [x + width * 0.24, y + height * 0.4]]);

export const picture = (viewBox, ...content) => `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${viewBox}" aria-hidden="true">${content.join('')}</svg>\n`;
