// Six close views of the same plain. In the handbook, the small ones are only 90 pixels wide.
import { box, cut, disc, jag, land, line, mesa, part, picture, place, random, rock, shadow, shape, stars, streak } from './art.mjs';
import { dish, greenhouse, hub, panel, rocket, rover, satellite } from './base.mjs';

export function light(x, y, radius) {
  return part('sun', disc('halo-1', x, y, radius * 6.8), disc('halo-2', x, y, radius * 5),
    disc('halo-3', x, y, radius * 3.2), disc('sun', x, y, radius));
}

function crate(x, y, scale) {
  return place(x, y, scale,
    shape('hull-dim', cut(-28, -39, 56, 39, 3)),
    shape('hull-shade', box(12, -39, 13, 39), box(-28, -34, 56, 4)),
    shape('seam', box(-22, -39, 4, 39), box(3, -39, 4, 39), box(-13, -26, 12, 4))
  );
}

// A crane with the upper deck of the hub on a sling.
function crane() {
  const struts = Array.from({ length: 9 }, (_, i) => [325 + (i % 2) * 24, 48 + i * 21]);
  return [
    line('hull-shade', 3, struts, [[193, 44], [193, 65], [145, 85]], [[193, 65], [241, 85]]),
    line('hull-dim', 6, [[325, 216], [325, 44]], [[349, 216], [349, 44]]),
    shape('hull', box(153, 33, 244, 13), cut(292, 41, 34, 37, 4)),
    shape('hull-shade', cut(364, 41, 41, 30, 4), cut(177, 28, 32, 23, 3), cut(302, 211, 70, 24, 4)),
    shape('ink', cut(297, 50, 19, 18, 3)), disc('hull-deep', 193, 39, 6)
  ].join('');
}

function view(seed, sun, subject) {
  const rand = random(seed);
  const offset = rand() * 70;
  return picture('0 0 450 300',
    shape('sky', box(0, 0, 450, 300)),
    stars(15, { from: 4, to: 446, top: 8, bottom: 158, seed }),
    streak('streak', offset - 60, 78, 161, 5),
    streak('streak', 304 + offset, 45, 106, 3),
    shape('dust', [[0, 155], [450, 146], [450, 199], [0, 199]]),
    sun < 0 ? '' : light(sun, 153, 24),
    land('hills', jag([[0, 181], [128, 169 - offset / 3], [208, 173], [347, 162], [450, 168]], { size: 30, seed }), 215),
    land('ground-far', [[0, 193], [247, 184], [450, 190]], 222),
    land('ground', [[0, 205], [161, 213], [450, 202]], 300),
    streak('ground-lit', offset, 220, 66, 4), streak('ground-shadow', 328, 249, 94, 4),
    ...subject,
    land('ground-near', jag([[0, 267], [120 + offset, 281], [352, 277], [450, 261]], { size: 45, seed }), 300),
    rock(offset, 271, 21, rand, { sun, tone: 'near-rock', shadow: 'near-shadow' }),
    rock(425 - offset, 281, 30, rand, { sun, tone: 'near-rock', shadow: 'near-shadow' })
  );
}

export function plates() {
  const garden = greenhouse(), car = rover();
  return {
    start: view(29, 303, [
      shape('cast', shadow(133, 209, 230, 39, { sun: 303 }), shadow(248, 357, 241, 23, { sun: 303 })),
      place(171, 230, 1.75, rocket()), crate(286, 233, 1), crate(333, 241, 0.76), crate(262, 245, 0.81)
    ]),
    everyday: view(57, 52, [
      shape('cast', shadow(70, 374, 234, 39, { sun: 52 })),
      shape('spill', [[82, 233], [367, 233], [388, 259], [58, 259]]),
      place(225, 234, 1.54, garden.hull, garden.windows, garden.front)
    ]),
    operate: view(34, -64, [
      mesa({ x: -7, top: 92, width: 90, foot: 202, seed: 21, sun: -64, tone: 'far' }),
      shape('cast', shadow(301, 343, 220, 21, { sun: -64 }), shadow(73, 224, 245, 24, { sun: -64 })),
      place(324, 220, 1.61, panel()), line('ground-shadow', 4, [[219, 240], [450, 231]], [[216, 246], [450, 237]]),
      place(144, 245, 1.66, car.hull, car.windows)
    ]),
    understand: view(9, -10, [
      mesa({ x: 448, top: 130, width: 167, foot: 201, seed: 12, sun: -10, tone: 'far' }),
      shape('cast', shadow(119, 207, 237, 27, { sun: -10 })),
      place(164, 237, 1.61, dish()), place(328, 68, 0.66, '<g transform="rotate(18)">', satellite(), '</g>')
    ]),
    build: view(42, -12, [
      shape('cast', shadow(119, 269, 235, 39, { sun: -12 }), shadow(304, 385, 235, 18, { sun: -12 })),
      crane(), place(193, 235, 0.91, hub({ building: true }).hull), crate(78, 241, 0.88)
    ]),
    reference: view(25, 92, [
      mesa({ x: 9, top: 100, width: 57, foot: 199, sun: 92, tone: 'far', seed: 19 }),
      mesa({ x: 315, top: 42, width: 191, foot: 236, cliff: 0.69, profile: true, sun: 92, seed: 27 }),
      land('ground', [[99, 229], [233, 241], [450, 230]], 248),
      rock(72, 245, 34, random(18), { sun: 92 })
    ])
  };
}
