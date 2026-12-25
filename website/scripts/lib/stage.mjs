// The drawing in the plan walkthrough. Each component has a pencil outline, a hull and lights.
// Keep the centers in line with the five selectors below the drawing in Build.svelte.
import { box, cut, disc, jag, land, line, mesa, part, picture, place, random, rock, shadow, shape, stars, streak } from './art.mjs';
import { capsule, dish, greenhouse, hub, panel, tunnel } from './base.mjs';
import { light } from './plates.mjs';

const pencil = (...paths) => line('window-core', 4, ...paths);
const closed = path => [...path, path[0]];
const module = (name, x, y, outline, hull, windows) => part(name,
  place(x, y, 1, part('outline', outline), part('solid', hull), part('lights', windows)));

export function stage() {
  const middle = hub(), lab = capsule(), garden = greenhouse();
  const rand = random(13);
  const shade = (x, left, right, depth) => shape('cast', shadow(left, right, 0, depth, { sun: 710 - x }));
  const array = [[-79, -26], [-59, -88], [80, -88], [60, -26]];
  return picture('0 0 1000 510',
    shape('sky', box(0, 0, 1000, 510)),
    stars(37, { from: 12, to: 985, top: 16, bottom: 245, seed: 32 }),
    disc('earth', 332, 108, 5), streak('streak', 68, 84, 191, 6),
    land('dust', [[0, 257], [1000, 232]], 340),
    light(710, 134, 34),
    land('hills', jag([[0, 272], [272, 251], [564, 296], [902, 276], [1000, 274]], { size: 62, seed: 52 }), 340),
    mesa({ x: 29, top: 142, width: 116, foot: 331, seed: 6, tone: 'far', sun: 710 }),
    mesa({ x: 963, top: 197, width: 97, foot: 328, seed: 18, tone: 'far', sun: 710 }),
    land('ground-far', [[0, 314], [538, 311], [1000, 321]], 398),
    land('ground', [[0, 361], [380, 348], [737, 357], [1000, 345]], 510),
    streak('ground-lit', 397, 414, 82, 4), streak('ground-shadow', 790, 403, 98, 5),
    module('account', 500, 370,
      pencil([[-77, 0], [-68, -14], [-78, -14], [-88, -28], [-88, -76], [-71, -91], [-80, -104], [-80, -132],
        [-46, -162], [-26, -162], [-18, -172], [18, -172], [26, -162], [46, -162], [80, -132], [80, -104],
        [71, -91], [88, -76], [88, -28], [78, -14], [68, -14], [77, 0], [-77, 0]],
        [[0, -172], [0, -245]], [[-68, -97], [68, -97]], [[-24, 0], [-24, -68], [24, -68], [24, 0]]),
      shade(500, -80, 80, 82) + middle.hull,
      shape('spill', [[-20, 0], [20, 0], [60, 70], [-60, 70]]) + middle.windows),
    module('core', 891, 387,
      pencil(closed(array), [[-9, -26], [-9, 0]], [[-26, 0], [8, 0]], [[-69, -57], [70, -57]], [[-10, -26], [10, -88]]),
      shade(891, -61, 57, 27) + place(-9, 0, 1, panel(140, 20, 62)),
      shape('window', box(-6, -21, 10, 7))),
    module('workbench', 275, 372,
      pencil(closed(cut(-100, -90, 200, 77, 24)), [[-76, -13], [-76, 0], [76, 0], [76, -13]],
        ...[-76, -25, 25, 76].map(x => closed(cut(x - 12, -74, 24, 26, 6)))),
      shade(275, -79, 79, 46) + place(97, 0, 1, tunnel(41)) + lab.hull,
      shape('spill', ...[-76, -25, 25, 76].map(x => [[x - 9, 6], [x + 9, 6], [x + 11, 33], [x - 23, 33]])) + lab.windows),
    module('baseline', 90, 373,
      pencil([[-25, 0], [-8, -47], [16, 0], [-25, 0]], closed([[-48, -121], [-15, -118], [27, -89],
        [48, -56], [23, -45], [-9, -52], [-33, -72], [-48, -98]]), [[-40, -115], [30, -122], [45, -56]]),
      shade(90, -26, 24, 36) + place(0, 0, 1.22, dish()),
      disc('beacon', 33, -123, 5)),
    module('docker', 705, 372,
      pencil(closed([[-96, 0], [-96, -44], [-78, -74], [-48, -96], [0, -104], [48, -96], [78, -74], [96, -44], [96, 0]]),
        [[0, -104], [0, 0]], [[-94, -44], [94, -44]]),
      shade(705, -97, 97, 48) + place(-118, 0, 1, tunnel(35)) + garden.hull
        + shape('panel', [[-94, -12], [-94, -44], [-78, -74], [-48, -96], [0, -104], [48, -96], [78, -74], [94, -44], [94, -12]]) + garden.front,
      shape('spill', [[-95, 0], [95, 0], [118, 40], [-118, 40]]) + garden.windows + garden.front),
    land('ground-near', jag([[0, 425], [261, 459], [585, 475], [841, 438], [1000, 427]], { size: 67, rough: 0.14 })),
    ...[[42, 451, 33], [95, 465, 13], [312, 474, 26], [824, 464, 31], [878, 446, 14], [968, 488, 53]]
      .map(([x, y, size]) => rock(x, y, size, rand, { sun: 710, tone: 'near-rock', shadow: 'near-shadow' }))
  );
}
