#!/usr/bin/env node
// Draw the pictures of the site. `pnpm draw` writes src/assets/art/.
//
// All of them show one place: a base on Mars, on a plain between mesas, in the evening or at night.
// The sky around the sun is blue-green there, because the dust in the thin air scatters blue light
// forward.
// The colors are in src/styles/art.css.
import { mkdirSync, writeFileSync } from 'node:fs';
import { crater, disc, jag, land, line, mesa, part, picture, place, random, ripples, rock, shadow, shape, stars, streak } from './lib/art.mjs';
import { base, panel, rocket, satellite } from './lib/base.mjs';
import { plates } from './lib/plates.mjs';
import { closing, cover } from './lib/landscapes.mjs';
import { stage } from './lib/stage.mjs';

const folder = 'src/assets/art';
mkdirSync(`${folder}/plates`, { recursive: true });
const save = (name, text) => writeFileSync(`${folder}/${name}.svg`, text);

/* ---- The opening picture ---------------------------------------------
   5600 by 1000 units. The base stands at x = 2000. The window of the browser shows the part around
   it: about 1600 units on a laptop and 860 on a phone. The words lie over x 1160 to 1720. */
const sun = { x: 2146, y: 574 };

function sky() {
  // No stars behind the words, the header and the satellite
  const clear = (x, y) => (x > 920 && x < 1750 && y < 600) || (x > 1700 && x < 2330 && y < 100) || Math.hypot(x - 1800, y - 262) < 64;
  return [
    part('stars', stars(230, { from: -1600, to: 4000, top: 12, bottom: 640, seed: 8, avoid: clear }), disc('earth', 1924, 172, 4.6), disc('star', 1935, 166, 1.5)),
    // Phobos, the larger moon. It is too small to be round.
    part('moon', shape('moon', [[2300, 142], [2309, 133], [2322, 131], [2333, 137], [2337, 148], [2331, 158], [2318, 162], [2304, 157]]), shape('moon-shade', [[2322, 131], [2333, 137], [2337, 148], [2331, 158], [2318, 162], [2326, 150], [2326, 139]], [[2306, 148], [2311, 145], [2314, 149], [2309, 152]])),
    // The satellite. It is small, and it leans the other way than the one in the logo. The circle
    // can't be seen. It notices when the mouse comes near, and the satellite flies on (Hero.astro).
    '<circle data-part="near" cx="1800" cy="262" r="120" fill="transparent"/>',
    part('orbit', part('satellite', place(1800, 262, 0.44, `<g transform="rotate(16)">${satellite()}</g>`))),
    shape('dust', jag([[-1600, 600], [-600, 584], [400, 594], [1300, 580], [2100, 592], [3000, 576], [4000, 594]], { size: 500, rough: 0.01, seed: 1 }).concat([[4000, 730], [-1600, 730]])),
    shape('dust-low', jag([[-1600, 648], [-600, 638], [400, 646], [1300, 634], [2100, 644], [3000, 630], [4000, 646]], { size: 500, rough: 0.01, seed: 6 }).concat([[4000, 730], [-1600, 730]])),
    part('sun', disc('halo-1', sun.x, sun.y, 384), disc('halo-2', sun.x, sun.y, 286), disc('halo-3', sun.x, sun.y, 186), disc('sun', sun.x, sun.y, 50)),
    streak('streak', 1986, 128, 300, 9), streak('streak', 2360, 250, 420, 11, 0.6), streak('streak-halo', 1960, 420, 300, 9), streak('streak-halo', 2230, 486, 220, 8, 0.6), streak('streak-halo', 1890, 540, 190, 7), streak('streak', 620, 330, 460, 12), streak('streak', -500, 210, 620, 14, 0.5), streak('streak', 3000, 210, 560, 14, 0.4)
  ].join('');
}

function scene() {
  const volcano = jag([[300, 690], [620, 668], [900, 640], [1120, 610], [1226, 596], [1290, 603], [1366, 598], [1500, 620], [1700, 650], [1960, 676], [2300, 690]], { size: 80, rough: 0.03, seed: 5 });
  const hills = jag([[-1600, 640], [-1200, 622], [-900, 650], [-400, 632], [0, 660], [500, 650], [900, 672], [1300, 660], [1700, 682], [2100, 674], [2500, 664], [3000, 640], [3500, 620], [4000, 640]], { size: 60, rough: 0.1, seed: 12 });
  const dunes = jag([[-1600, 764], [-1100, 746], [-600, 772], [-100, 754], [400, 776], [860, 752], [1240, 772], [1620, 756], [2000, 772], [2380, 758], [2800, 744], [3300, 762], [4000, 738]], { size: 120, rough: 0.03, seed: 3 });
  const near = jag([[-1600, 866], [-1000, 850], [-300, 880], [300, 862], [800, 884], [1200, 872], [1600, 896], [2000, 886], [2350, 862], [2700, 842], [3200, 866], [4000, 840]], { size: 110, rough: 0.05, seed: 17 });
  const front = jag([[-1600, 926], [-1200, 908], [-700, 942], [-200, 918], [300, 946], [760, 930], [1040, 954], [1320, 942], [1640, 966], [1960, 958], [2240, 968], [2420, 944], [2560, 918], [2760, 900], [3100, 924], [3500, 896], [4000, 920]], { size: 46, rough: 0.16, seed: 31 });
  const rand = random(77);
  const rocks = (count, box, size, options, skip = () => false) => Array.from({ length: count }, () => [box[0] + (box[1] - box[0]) * rand(), box[2] + (box[3] - box[2]) * rand(), size * (0.4 + rand() ** 2)])
    .filter(([x, y]) => !skip(x, y)).sort((a, b) => a[1] - b[1]).map(([x, y, s]) => rock(x, y, s, rand, options)).join('');
  const quiet = (x, y) => (x > 1110 && x < 1650 && y > 640) || (x > 1540 && x < 2480 && y < 850);
  const [bx, by] = [1996, 768];

  return picture('-1600 0 5600 1000',
    sky(),
    land('volcano', volcano, 720),
    land('hills', hills, 760),
    // Mesas on both sides. The tall one on the right closes the picture.
    ...[[-1400, 480, 300, 736, 28], [-900, 526, 380, 730, 23], [-260, 470, 420, 730, 19], [210, 548, 250, 724, 14], [640, 500, 350, 724, 9], [1000, 572, 190, 714, 4], [2980, 396, 330, 724, 47], [3760, 420, 440, 724, 55]].map(([x, top, width, foot, seed]) => mesa({ x, top, width, foot, seed, tone: 'far', sun: sun.x })),
    mesa({ x: 2372, top: 556, width: 96, foot: 716, seed: 41, tone: 'far', sun: sun.x }),
    mesa({ x: 2530, top: 384, width: 236, foot: 736, seed: 62, sun: sun.x }), mesa({ x: 3300, top: 430, width: 360, foot: 740, seed: 68, sun: sun.x }),
    land('ground-far', jag([[-1600, 706], [-700, 694], [200, 704], [1000, 694], [2000, 696], [2600, 700], [3300, 712], [4000, 700]], { size: 160, rough: 0.012, seed: 2 })),
    place(2426, 706, 0.9, rocket()),
    land('ground', dunes),
    // Craters: the far wall lies in the shade, and the near one catches the light
    ...[[1010, 836, 98, 13], [-420, 830, 170, 18], [3080, 812, 150, 17], [520, 800, 60, 7]].map(([x, y, rx, ry]) => crater(x, y, rx, ry)),
    // Ripples in the sand
    ripples(6, { from: -1600, to: 4000, top: 714, bottom: 934, rows: 16, skip: (x, y, w) => (x > 1080 - w / 2 && x < 1660 + w / 2 && y > 744) || (x > 1560 && x < 2460 && y > 740 && y < 866) }),
    shape('cast', shadow(bx - 78, bx + 78, by, 96), shadow(bx - 322, bx - 130, by + 2, 52), shadow(bx + 112, bx + 312, by + 2, 60, { narrow: 0.2 }), shadow(bx - 420, bx - 372, by + 6, 40), shadow(bx + 352, bx + 454, by + 43, 26)),
    // The tracks of the rover
    line('ground-shadow', 2.6, [[2446, 811], [2540, 816], [2650, 835], [2800, 838]], [[2446, 819], [2536, 825], [2642, 845], [2800, 849]]),
    base(bx, by, 1.02),
    rocks(64, [-1600, 4000, 726, 858], 17, { sun: sun.x }, quiet),
    land('ground-near', near),
    rocks(52, [-1600, 4000, 896, 940], 34, { sun: sun.x, tone: 'near-rock', shadow: 'near-shadow' }, quiet),
    ...[[2268, 916, 1.28], [2392, 930, 1.4], [2524, 940, 1.5]].map(([x, y, s]) => shape('near-shadow', shadow(x - 40 * s, x + 40 * s, y, 20, { sun: sun.x })) + place(x, y, s, panel())),
    land('page', front)
  );
}

save('scene', scene());
save('cover', cover());
save('closing', closing());
save('stage', stage());
for (const [name, drawing] of Object.entries(plates())) save(`plates/${name}`, drawing);
console.log('Drew the pictures in src/assets/art.');
