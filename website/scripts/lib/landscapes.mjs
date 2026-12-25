// Looking back from the rover on the cover, and from the other side of the valley at night.
import { base, rover } from './base.mjs';
import { disc, jag, land, line, mesa, picture, place, random, ripples, rock, shadow, shape, stars, streak } from './art.mjs';
import { light } from './plates.mjs';

function stones(seed, ground, near = false) {
  const rand = random(seed);
  return ground.map(([x, y, size]) => rock(x, y, size, rand, {
    sun: 1840, tone: near ? 'near-rock' : 'rock', shadow: near ? 'near-shadow' : 'ground-shadow'
  })).join('');
}

function horizon(night) {
  const seed = night ? 27 : 30;
  const clear = (x, y) => night ? Math.abs(x - 2000) < 810 && y < 470 : x < 1670 && x > 440 && y < 600;
  return [
    stars(night ? 390 : 203, { from: -1600, to: 4000, top: 8, bottom: 602, seed, avoid: clear }),
    disc('earth', night ? 1652 : 2155, night ? 510 : 210, 5.5),
    land('dust', [[-1600, 551], [1000, 523], [2900, 545], [4000, 527]], 680),
    land('dust-low', [[-1600, 577], [1370, 562], [2600, 578], [4000, 566]], 680),
    night ? '' : light(1865, 491, 51) + streak('streak-halo', 1642, 421, 239, 7) + streak('streak', 2090, 320, 404, 10),
    land('volcano', jag([[-1600, 590], [880, 577], [1636, 561], [2130, 605], [2800, 509], [4000, 594]], { size: 125, rough: 0.04, seed }), 720),
    land('hills', jag([[-1600, 627], [338, 580], [1190, 613], [1910, 604], [2360, 587], [3190, 625], [4000, 596]], { size: 85, rough: 0.12, seed }), 720),
    ...[[-800, 402, 360], [-125, 450, 210], [485, 519, 296], [1080, night ? 355 : 514, 192], [2512, 380, 154], [3132, 330, 380], [3810, 427, 241]]
      .map(([x, top, width], i) => mesa({ x, top, width, foot: 634, seed: seed + i, sun: 1840, tone: 'far' })),
    mesa({ x: night ? 1290 : 2632, top: night ? 479 : 238, width: 104, foot: 659, seed, sun: 1840 }),
    land('ground-far', jag([[-1600, 619], [421, 645], [1752, 617], [2200, 622], [3020, 616], [4000, 650]], { size: 170, rough: 0.02, seed })),
  ].join('');
}

export function cover() {
  const car = rover();
  return picture('-1600 0 5600 1000',
    horizon(false),
    shape('cast', shadow(2062, 2322, 635, 29, { sun: 1826 })),
    base(2197, 635, 0.43, { parked: false }),
    land('ground', jag([[-1600, 731], [980, 673], [1826, 713], [2400, 670], [3130, 723], [4000, 677]], { size: 120, rough: 0.035 })),
    ripples(61, { from: -1600, to: 4000, top: 669, bottom: 859, rows: 7 }),
    stones(16, [[976, 721, 14], [1243, 743, 27], [1520, 764, 34], [1723, 767, 14], [2638, 768, 40], [2823, 729, 12]]),
    land('ground-near', jag([[-1600, 777], [491, 811], [1045, 855], [1604, 813], [2250, 752], [2714, 805], [3217, 767], [4000, 811]], { size: 141, rough: 0.047 })),
    line('near-shadow', 8, [[1920, 861], [2313, 833], [2468, 823], [2689, 819]], [[1920, 874], [2317, 845], [2466, 833], [2749, 829]]),
    shape('near-shadow', shadow(1680, 1958, 873, 59, { sun: 1720, lean: 0.74 })),
    place(1820, 874, 2.95, car.hull, car.windows),
    stones(7, [[634, 902, 44], [1176, 874, 28], [1601, 901, 49], [1666, 913, 15], [2337, 890, 30], [2413, 907, 54], [3061, 911, 51]], true),
    land('page', jag([[-1600, 929], [-152, 940], [745, 918], [1100, 891], [1533, 935], [2000, 951], [2450, 923], [3117, 942], [4000, 906]], { size: 68, rough: 0.14, seed: 62 }))
  );
}

export function closing() {
  return picture('-1600 0 5600 1000',
    horizon(true),
    land('ground', jag([[-1600, 718], [790, 663], [1735, 687], [2200, 673], [2815, 695], [4000, 677]], { size: 146, rough: 0.03 })),
    ripples(34, { from: -1600, to: 4000, top: 669, bottom: 790, rows: 6, skip: x => x > 1640 && x < 2310 }),
    base(2000, 720, 0.64),
    land('ground-near', jag([[-1600, 735], [590, 745], [1320, 799], [1660, 780], [2100, 821], [2800, 733], [3590, 776], [4000, 744]], { size: 124, rough: 0.056 })),
    stones(13, [[618, 785, 56], [1078, 821, 46], [1534, 850, 37], [1711, 832, 22], [2059, 871, 22], [2342, 842, 46], [2677, 812, 37], [2776, 821, 76], [3136, 799, 35]], true),
    land('ink', jag([[-1600, 864], [465, 796], [849, 869], [1489, 892], [1980, 931], [2302, 901], [2867, 828], [3510, 847], [4000, 800]], { size: 80, rough: 0.15, seed: 67 }))
  );
}
