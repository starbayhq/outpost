// The base on Mars. Every module is drawn around its own origin, which stands on the ground.
// Whatever is lit from inside goes into the group "windows": it stays lit at night.
import { box, cut, disc, line, part, place, shape } from './art.mjs';

/** Legs with feet, from the hull at `top` down to the ground. */
const legs = (...at) => line('seam', 4, ...at.map(([x, top, out = 0]) => [[x, top], [x + out, -1]])) + shape('seam', ...at.map(([x, , out = 0]) => box(x + out - 6, -3, 12, 3)));

/** The hub: two decks, a band of windows and the airlock. 168 wide and 220 high. */
export function hub({ building = false } = {}) {
  const panes = Array.from({ length: 6 }, (_, index) => box(-63 + index * 21.4, -122, 17, 25));
  const hull = [
    legs([-62, -16, -10], [-34, -16, -3], [34, -16, 3], [62, -16, 10]),
    // Lower deck
    shape('hull', [[-78, -14], [-88, -28], [-88, -76], [-76, -88], [76, -88], [88, -76], [88, -28], [78, -14]]),
    shape('hull-dim', [[-88, -36], [88, -36], [88, -28], [78, -14], [-78, -14], [-88, -28]]),
    shape('hull-shade', [[38, -88], [76, -88], [88, -76], [88, -28], [78, -14], [44, -14], [38, -36]]),
    line('seam', 1.4, [[-88, -36], [88, -36]], [[-38, -88], [-38, -36]], [[38, -88], [38, -36]]),
  ];
  const roof = [
    // Collar and upper deck
    shape('hull-deep', [[-70, -96], [-70, -88], [70, -88], [70, -96]]),
    shape('hull', [[-72, -94], [-80, -104], [-80, -132], [-68, -144], [68, -144], [80, -132], [80, -104], [72, -94]]),
    shape('hull-shade', [[32, -144], [68, -144], [80, -132], [80, -104], [72, -94], [32, -94]]),
    shape('ink', [[-68, -126], [68, -126], [68, -93.5], [-68, -93.5]]),
    // Roof, with a hatch, a tank and the mast
    shape('hull', [[-68, -144], [-46, -162], [46, -162], [68, -144]]),
    shape('hull-dim', [[-68, -144], [68, -144], [62, -149], [-62, -149]]),
    shape('hull-shade', [[14, -162], [46, -162], [68, -144], [26, -144]]),
    shape('hull-dim', [[-26, -162], [-18, -172], [18, -172], [26, -162]]), shape('hull-deep', [[6, -172], [18, -172], [26, -162], [10, -162]]),
    building ? '' : line('seam', 3, [[0, -172], [0, -236]]) + line('seam', 1.6, [[-10, -210], [10, -210]], [[-7, -220], [7, -220]], [[0, -206], [22, -164]], [[0, -206], [-22, -164]])
  ];
  const door = [
    shape('hull-deep', [[-28, -14], [-28, -66], [-19, -78], [19, -78], [28, -66], [28, -14]]),
    shape('ink', [[-20, -14], [-20, -62], [-13, -71], [13, -71], [20, -62], [20, -14]]),
    shape('hull-dim', [[-20, -14], [20, -14], [32, 0], [-32, 0]]), line('seam', 1.3, [[-24, -9.500], [24, -9.500]], [[-28, -4.800], [28, -4.800]])
  ];
  // In the construction picture the crane has yet to set the upper deck on its collar.
  const decks = building ? place(0, -34, 1, roof.join('')) : roof.join('');
  return { hull: hull.concat(decks, door).join(''), windows: [shape('window', ...panes), shape('window-core', ...panes.slice(0, 5).map(([[x]]) => [[x, -122], [x + 9, -122], [x + 2, -97], [x, -97]])), shape('window', cut(-13, -62, 26, 42, 5), cut(-68, -72, 20, 20, 6), cut(52, -72, 20, 20, 6)), shape('window-core', [[-13, -57], [-8, -62], [2, -62], [-9, -20], [-13, -25]]), shape('beacon', box(-4, -245, 8, 9))].join('') };
}

/** A long module on its side, with four windows. 200 wide and 90 high. */
export function capsule(windows = 4) {
  const at = Array.from({ length: windows }, (_, index) => -76 + index * (152 / (windows - 1)));
  return {
    hull: [
      legs([-70, -16, -6], [0, -16], [70, -16, 6]),
      shape('hull', [[-100, -34], [-100, -66], [-90, -82], [-72, -90], [72, -90], [90, -82], [100, -66], [100, -34], [90, -20], [72, -13], [-72, -13], [-90, -20]]),
      shape('hull-dim', [[-100, -40], [100, -40], [100, -34], [90, -20], [72, -13], [-72, -13], [-90, -20], [-100, -34]]),
      shape('hull-shade', [[-93, -24], [93, -24], [90, -20], [72, -13], [-72, -13], [-90, -20]]),
      shape('hull-shade', [[84, -85], [90, -82], [100, -66], [100, -34], [90, -20], [80, -16], [86, -40], [86, -66]]),
      line('seam', 1.4, [[-38, -90], [-38, -13]], [[38, -90], [38, -13]], [[-100, -40], [100, -40]]),
      shape('hull-dim', cut(-22, -99, 44, 10, 3)), shape('hull-shade', [[14, -99], [19, -99], [22, -96], [22, -90], [14, -90]]),
      shape('ink', ...at.map(x => cut(x - 14, -74, 28, 26, 7)))
    ].join(''),
    windows: shape('window', ...at.map(x => cut(x - 10.5, -70.500, 21, 19, 5))) + shape('window-core', ...at.map(x => [[x - 10.5, -65.500], [x - 5.5, -70.500], [x + 2, -70.500], [x - 7, -51.500], [x - 10.5, -56.500]]))
  };
}

/** A covered walkway between two modules. */
export const tunnel = width => [
  shape('hull-dim', box(0, -62, width, 34)), shape('hull-shade', box(0, -38, width, 10)),
  line('seam', 1.4, ...Array.from({ length: Math.floor(width / 9) }, (_, index) => [[4.500 + index * 9, -62], [4.500 + index * 9, -28]]))
].join('');

/** The greenhouse: a faceted vault of glass over a low wall. 190 wide and 104 high. */
export function greenhouse() {
  const outline = [[-94, -12], [-94, -44], [-78, -74], [-48, -96], [0, -104], [48, -96], [78, -74], [94, -44], [94, -12]];
  const plants = [-80, -62, -45, -27, -8, 11, 30, 48, 66, 82].flatMap((x, index) => {
    const h = [22, 34, 26, 44, 36, 50, 32, 40, 26, 18][index];
    return [[[x - 1, -12], [x - 1, -12 - h], [x + 1, -12 - h], [x + 1, -12]],
      ...[0.35, 0.62, 0.9].map((share, leaf) => { const y = -12 - h * share, w = (9 - leaf * 1.8) * (h > 30 ? 1.15 : 0.9); return [[x, y], [x - w, y - 5 - leaf], [x - w * 0.4, y + 2.500], [x, y + 3], [x + w * 0.5, y + 1.500], [x + w, y - 6 - leaf]]; })];
  });
  const frame = [[-94, -44], [-48, -44], [0, -44], [48, -44], [94, -44]];
  return {
    hull: [shape('hull', [[-100, 0], [-100, -14], [100, -14], [100, 0]]), shape('hull-shade', [[52, -14], [100, -14], [100, 0], [58, 0]])].join(''),
    windows: [shape('glass', outline), shape('glass-light', [[-94, -44], [-78, -74], [-48, -96], [-30, -99], [-62, -12], [-94, -12]]), shape('leaf', ...plants)].join(''),
    front: [
      line('hull', 3.4, outline), line('hull', 1.8, frame, [[-78, -74], [-40, -76], [0, -78], [40, -76], [78, -74]], [[-48, -96], [-40, -76], [-48, -44], [-50, -12]], [[0, -104], [0, -12]], [[48, -96], [40, -76], [48, -44], [50, -12]]),
      line('hull-shade', 3.4, [[48, -96], [78, -74], [94, -44], [94, -12]])
    ].join('')
  };
}

/**
 * The satellite above the base. It passes on what the dish sends. It is the one in Outpost's logo,
 * drawn again for this picture: the logo itself is never part of a drawing. 176 wide.
 */
export function satellite() {
  const wing = side => {
    const [near, far] = [36 * side, 88 * side], [topY, foot] = [-20, 12], third = (far - near) / 3;
    const frame = [[near, topY], [far, topY], [far, foot], [near, foot]];
    const glint = side < 0 ? [[far, topY], [far + 30, topY], [far + 12, foot], [far, foot]] : [[near, topY], [near + 30, topY], [near + 12, foot], [near, foot]];
    return shape('craft-panel', frame) + shape('craft-glint', glint) + line('craft-line', 1.3, [[near + third, topY], [near + third, foot]], [[near + 2 * third, topY], [near + 2 * third, foot]], [[near, -4], [far, -4]]) + line('craft', 2.6, [...frame, frame[0], frame[1]]);
  };
  return [
    wing(-1), wing(1),
    shape('craft', box(-38, -7, 76, 6), box(-3.500, -54, 7, 18), box(-3, 30, 6, 10)),
    shape('craft', [[-19, -28], [-11, -37], [11, -37], [19, -28], [19, 23], [11, 31], [-11, 31], [-19, 23]]),
    shape('craft-side', [[3, -37], [11, -37], [19, -28], [19, 23], [11, 31], [3, 31]]),
    line('craft-line', 1.3, [[-19, -14], [19, -14]], [[-19, 9], [19, 9]]), shape('craft-line', cut(-13, -8, 11, 11, 2.500)),
    // The antenna, which looks down at the base
    shape('craft', [[-6, 38], [6, 38], [16, 49], [-16, 49]]), shape('craft-side', [[-16, 49], [16, 49], [9, 53], [-9, 53]]),
    part('windows', shape('window', box(-13, -66, 26, 14)), shape('window-core', [[-13, -66], [1, -66], [-6, -52], [-13, -52]]))
  ].join('');
}

/** A solar panel on its stand, turned to the sun. */
export const panel = (width = 86, lean = 20, height = 46) => {
  const [a, b, c, d] = [[-width / 2, -26], [width / 2 - 4, -26], [width / 2 + lean - 4, -26 - height], [-width / 2 + lean, -26 - height]];
  const between = (p, q, share) => [p[0] + (q[0] - p[0]) * share, p[1] + (q[1] - p[1]) * share];
  return [
    line('seam', 3.6, [[lean / 2 - 2, -28], [lean / 2 - 2, 0]]), line('seam', 2, [[lean / 2 - 2, -8], [lean / 2 + 18, -34]]), shape('seam', box(lean / 2 - 12, -2.500, 20, 3)),
    shape('panel', [a, b, c, d]), shape('panel-light', [d, between(d, c, 0.34), between(a, b, 0.16), a]),
    line('hull', 1.3, ...[0.25, 0.5, 0.75].map(share => [between(a, b, share), between(d, c, share)]), [between(a, d, 0.5), between(b, c, 0.5)]),
    line('hull', 2.6, [a, b, c, d, a, b])
  ].join('');
};

/** The dish, on the ground beside the base. It looks up at the satellite. */
export const dish = () => {
  const oval = (rx, ry, dx = 0, dy = 0, turn = -42) => Array.from({ length: 16 }, (_, index) => {
    const a = index / 16 * 2 * Math.PI, c = Math.cos(turn * Math.PI / 180), s = Math.sin(turn * Math.PI / 180), px = Math.cos(a) * rx, py = Math.sin(a) * ry;
    return [dx + px * c - py * s, dy + px * s + py * c];
  });
  return `<g transform="scale(-1 1)">${[
    line('seam', 4, [[-18, 0], [2, -42]], [[22, 0], [6, -42]]), line('seam', 2, [[-10, -17], [15, -17]]), shape('seam', box(-24, -3, 12, 3), box(16, -3, 12, 3)),
    shape('hull-deep', [[-6, -38], [14, -38], [16, -52], [2, -58]]),
    // The bowl from behind, then its rim and the inside
    shape('hull-shade', [[-31, -44], [-14, -40], [8, -44], [24, -58], [32, -76], [31, -98], [0, -76]]),
    shape('hull', oval(43, 21, -2, -72)), shape('hull-dim', oval(36, 15.5, -1, -71)), shape('hull-shade', oval(25, 9.500, 3.500, -67)),
    line('seam', 1.8, [[-24, -50], [-26, -100]], [[28, -92], [-26, -100]], [[-2, -72], [-26, -100]]), shape('ink', oval(5.500, 4, -27, -101))
  ].join('')}</g>`;
};

/** A rover with a cabin, from the side. */
export function rover() {
  const wheels = [-40, -8, 34];
  return {
    hull: [
      ...wheels.map(x => disc('ink', x, -12, 12) + disc('hull-deep', x, -12, 5)),
      shape('seam', box(-48, -24, 92, 6)),
      shape('hull', [[-56, -24], [-60, -44], [-46, -66], [-8, -70], [46, -70], [54, -62], [54, -24]]),
      shape('hull-dim', [[-58, -34], [54, -34], [54, -24], [-56, -24]]), shape('hull-shade', [[30, -70], [46, -70], [54, -62], [54, -24], [30, -24]]),
      shape('ink', [[-56, -44], [-43, -62], [-20, -65], [-20, -40], [-55, -40]]), shape('ink', cut(-10, -61, 24, 19, 4)),
      line('seam', 1.3, [[-15, -70], [-15, -24]], [[22, -70], [22, -24]]), shape('hull-dim', cut(2, -78, 34, 9, 3)), line('seam', 2, [[46, -70], [46, -92]])
    ].join(''),
    windows: shape('window', [[-52, -45], [-41, -59], [-24, -61.500], [-24, -44]], cut(-7, -58, 18, 13, 3), box(-62, -36, 5, 6)) + shape('window-core', [[-52, -45], [-41, -59], [-34, -60], [-43, -45]])
  };
}

/** The rocket that brought everything here, far away. 100 high. */
export const rocket = () => [
  line('seam', 2, [[-13, -20], [-20, 0]], [[13, -20], [20, 0]]),
  shape('hull', [[0, -112], [-8, -94], [-12, -72], [-12, -16], [12, -16], [12, -72], [8, -94]]),
  shape('hull-shade', [[0, -112], [8, -94], [12, -72], [12, -16], [4, -16], [4, -72]]),
  shape('hull', [[-12, -46], [-26, -18], [-26, -4], [-12, -14]]), shape('hull-deep', [[12, -46], [26, -18], [26, -4], [12, -14]]),
  shape('hull-deep', [[-7, -16], [7, -16], [10, -7], [-10, -7]]), shape('window', box(-8, -76, 9, 14))
].join('');

/**
 * The whole base. Its hub stands at x, y. It is about 860 units wide.
 * The parts that are lit from inside, and their light on the sand, are in the group "windows".
 */
export function base(x, y, scale = 1, { parked = true } = {}) {
  const lab = capsule(4), garden = greenhouse(), middle = hub(), car = rover();
  const at = (dx, dy, content, s = 1) => place(dx, dy, s, content);
  const spill = [
    [[-20, 0], [20, 0], [58, 70], [-58, 70]], [[112, 3], [304, 3], [328, 44], [88, 44]],
    ...[-302, -251, -201, -150].map(px => [[px - 9, 10], [px + 9, 10], [px + 11, 34], [px - 23, 34]])
  ];
  // Lamps on both sides of the way to the airlock
  const lamps = [[-52, 34], [52, 34], [-86, 70], [86, 70]];
  return place(x, y, scale, [
    at(-392, 6, dish(), 1.04),
    at(-134, 2, tunnel(56)), at(82, 2, tunnel(36)),
    part('windows', shape('spill', ...spill)),
    at(-226, 2, lab.hull), at(208, 2, garden.hull), at(0, 0, middle.hull),
    line('seam', 2.4, ...lamps.map(([dx, dy]) => [[dx, dy], [dx, dy - 17]])),
    parked ? at(398, 42, car.hull, 0.9) : '',
    part('windows', at(-226, 2, lab.windows), at(208, 2, garden.windows), at(0, 0, middle.windows), parked ? at(398, 42, car.windows, 0.9) : '', shape('window', ...lamps.map(([dx, dy]) => box(dx - 3, dy - 22, 6, 6)))),
    at(208, 2, garden.front)
  ].join(''));
}
