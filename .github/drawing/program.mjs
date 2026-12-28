// Draws program-light.svg and program-dark.svg for the README.
// Usage: node .github/drawing/program.mjs
import { writeFileSync } from 'node:fs';
import { createIso, fit } from './isometric.mjs';

// The box is the built program. One block is one part that it contains.
const program = { x: 0, y: 0, z: 0, w: 224, d: 84, h: 28 };
const block = (i, h) => ({ x: 12 + i * 52, y: 12, z: 4, w: 44, d: 46, h });
const server = block(0, 20);
const engine = block(1, 12);
const files = block(3, 10);
const sheets = [0, 1, 2].map((i) => ({ ...block(2, 4), z: 4 + i * 7 }));
const browser = { x: 278, y: 36, z: 0, w: 76, d: 6, h: 56 };

const labelRow = 62;
const labelRoom = 64; // the text of the last label goes past the browser
const frame = fit([program, browser], { width: 776, pad: 12 });
const width = frame.width + labelRoom;
const height = frame.height + labelRow;
const k = createIso({ scale: frame.scale, origin: [frame.origin[0], frame.origin[1] + labelRow] });
const box = k.openBox({ ...program, wall: 4, floor: 4 });

const path = (name, d) => `<path class="${name}" d="${d}"/>`;
const solid = ({ left, right, edges, top }) =>
  path('left', left) + path('right', right) + path('edges', edges) + path('top', top);
const range = (n) => Array.from({ length: n }, (_, i) => i);
const topOf = ({ z, h }) => z + h;
const line = (a, b) => k.seg(k.iso(...a), k.iso(...b));

// Routes: one row for each address.
const serverDetail = range(4)
  .map((i) => {
    const y = server.y + 6 + i * 9;
    return k.quad(server.x + 6, y, 6, 6, topOf(server)) + k.quad(server.x + 17, y, 21, 6, topOf(server));
  })
  .join('');

// A chip with its pins.
const chip = { x: engine.x + 10, y: engine.y + 11, z: topOf(engine), w: 24, d: 24, h: 5 };
const pins = range(4)
  .map((i) => {
    const [x, y, z] = [chip.x + 3 + i * 6, chip.y + 3 + i * 6, chip.z];
    return (
      line([x, chip.y - 5, z], [x, chip.y, z]) +
      line([x, chip.y + 24, z], [x, chip.y + 29, z]) +
      line([chip.x - 5, y, z], [chip.x, y, z]) +
      line([chip.x + 24, y, z], [chip.x + 29, y, z])
    );
  })
  .join('');

// The top sheet is a page with a title and text.
const sheet = sheets[2];
const sheetDetail =
  k.quad(sheet.x + 6, sheet.y + 6, 20, 6, topOf(sheet)) +
  range(4)
    .map((i) => {
      const y = sheet.y + 19 + i * 6;
      return line([sheet.x + 6, y, topOf(sheet)], [sheet.x + (i === 3 ? 24 : 38), y, topOf(sheet)]);
    })
    .join('');

const tiles = range(9).map((i) => ({
  x: files.x + 5 + (i % 3) * 12,
  y: files.y + 6 + Math.floor(i / 3) * 12,
  z: topOf(files),
  w: 10,
  d: 10,
  h: 4,
}));

// The browser stands up and shows the same page.
const front = browser.y + browser.d;
const screen = (x, z, w, h) =>
  k.face([
    [browser.x + x, front, z + h],
    [browser.x + x + w, front, z + h],
    [browser.x + x + w, front, z],
    [browser.x + x, front, z],
  ]);
const screenDetail =
  line([browser.x, front, 46], [browser.x + browser.w, front, 46]) +
  range(3).map((i) => k.ring('y', [browser.x + 6 + i * 6, front, 51], 1.6)).join('') +
  screen(8, 32, 32, 7) +
  range(3)
    .map((i) => line([browser.x + 8, front, 24 - i * 7], [browser.x + (i === 2 ? 40 : 66), front, 24 - i * 7]))
    .join('');

const cable = line([program.w, 39, 0], [browser.x, 39, 0]);

const label = (point, name, value) => {
  const [x, y] = k.iso(...point);
  return `<line class="edges" x1="${x.toFixed(2)}" y1="${y.toFixed(2)}" x2="${x.toFixed(2)}" y2="6"/>
<circle class="top" cx="${x.toFixed(2)}" cy="${y.toFixed(2)}" r="3"/>
<text class="name" x="${(x + 9).toFixed(2)}" y="17">${name}</text>
<text x="${(x + 9).toFixed(2)}" y="35">${value}</text>`;
};
const back = (part, h = topOf(part)) => [part.x + part.w / 2, part.y + 2.5, h];

const mix = (from, to, part) =>
  '#' +
  [1, 3, 5]
    .map((i) => {
      const [a, b] = [from, to].map((hex) => parseInt(hex.slice(i, i + 2), 16));
      return Math.round(a + (b - a) * part).toString(16).padStart(2, '0');
    })
    .join('');

function draw({ surface, ink, top, left, right, edge, etch }) {
  const tone = (part) => mix(surface, ink, part);
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}" width="${width}" height="${height}">
<style>
svg { stroke-width: 1; stroke-linecap: round; stroke-linejoin: round; font: 14px system-ui, -apple-system, "Segoe UI", sans-serif; }
.top { fill: ${tone(top)}; stroke: ${tone(edge)}; }
.left { fill: ${tone(left)}; }
.right { fill: ${tone(right)}; }
.edges { fill: none; stroke: ${tone(edge)}; }
.etch { fill: none; stroke: ${tone(etch)}; }
text { fill: ${tone(0.65)}; }
.name { fill: ${ink}; font-weight: 600; }
.file { fill: ${ink}; font: 600 11px ui-monospace, Menlo, Consolas, monospace; }
</style>
<clipPath id="inside"><path d="${box.rim}"/></clipPath>
${path('edges', cable)}
${solid(box.outer)}
<g clip-path="url(#inside)">
${path('right', box.innerRight)}${path('left', box.innerLeft)}${path('left', box.floor)}${path('edges', box.innerEdges)}
${solid(k.slab(server))}${path('etch', serverDetail)}
${solid(k.slab(engine))}${path('etch', pins)}${solid(k.slab(chip))}
${sheets.map((s) => solid(k.slab(s))).join('')}${path('etch', sheetDetail)}
${solid(k.slab(files))}${tiles.map((t) => solid(k.slab(t))).join('')}
</g>
${path('edges', box.rim)}
<text class="file" transform="${k.onPlane('left', [12, program.d, 10])}">bin/my-app</text>
${solid(k.slab(browser))}${path('etch', screenDetail)}
${label(back(server), 'Go server', 'Routes')}
${label(back(engine), 'JS engine', 'goja, in Go')}
${label(back(sheet), 'Pages', 'React')}
${label([tiles[2].x + 5, tiles[2].y + 5, topOf(tiles[2])], 'Web files', 'JS, CSS')}
${label([browser.x + 38, 39, browser.h], 'Browser', 'HTML, then React')}
</svg>
`;
}

const themes = {
  light: { surface: '#ffffff', ink: '#1c1917', top: 0, left: 0.04, right: 0.09, edge: 0.45, etch: 0.28 },
  dark: { surface: '#0d1117', ink: '#f4f1ea', top: 0.16, left: 0.1, right: 0.05, edge: 0.5, etch: 0.36 },
};
for (const [name, theme] of Object.entries(themes)) {
  writeFileSync(new URL(`../program-${name}.svg`, import.meta.url), draw(theme));
}
