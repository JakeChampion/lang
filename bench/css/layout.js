// Measures the layout of a document in Chromium. `node layout.js RUNS
// DOCUMENT SHEET REGULAR BOLD PAGE` prints two least times in
// nanoseconds of RUNS runs. The first time is for the first layout of
// the body in a column of 480 CSS pixels: the styles and the lines. The
// second time is for the layout after a change of the width to 400 CSS
// pixels. PAGE is the path of the file that the script writes for
// Chromium. scripts/bench-css runs it.
const { chromium } = require('playwright');
const fs = require('fs');
const path = require('path');

(async () => {
  const [runs, doc, css, regular, bold, out] = process.argv.slice(2);
  const face = (file, weight) => `@font-face{font-family:book;font-weight:${weight};src:url(file://${path.resolve(file)})}`;
  const sheet = face(regular, 400) + face(bold, 700) + 'body{margin:0;display:none}' + fs.readFileSync(css, 'utf8');
  const body = fs.readFileSync(doc, 'utf8').replace(/^.*<body>/s, '').replace(/<\/body>.*$/s, '');
  fs.writeFileSync(out, `<!DOCTYPE html><html><head><style>${sheet}</style></head><body>${body}</body></html>`);
  const browser = await chromium.launch();
  const page = await browser.newPage({ viewport: { width: 480, height: 800 } });
  let first = Infinity;
  let second = Infinity;
  for (let k = 0; k < Number(runs); k++) {
    await page.goto('file://' + path.resolve(out));
    await page.evaluate(() => document.fonts.load('16px book').then(() => document.fonts.load('bold 16px book')));
    const [a, b] = await page.evaluate(() => {
      const t0 = performance.now();
      document.body.style.display = 'block';
      document.body.offsetHeight;
      const t1 = performance.now();
      document.body.style.width = '400px';
      document.body.offsetHeight;
      return [t1 - t0, performance.now() - t1];
    });
    first = Math.min(first, a);
    second = Math.min(second, b);
  }
  console.log(`${Math.round(first * 1e6)} ${Math.round(second * 1e6)} ${await browser.version()}`);
  await browser.close();
})();
