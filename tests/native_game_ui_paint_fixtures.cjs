// Exercise the real common JS layout rather than a native copy of its rules.
const fs = require('node:fs');
const {projectScreen} = require('../web/game-ui/layout.js');
const project = JSON.parse(fs.readFileSync(require('node:path').join(__dirname, '../internal/studio/testdata/game-ui-v1.json'), 'utf8'));
const ui = project.ui;
const sizes = {logo: {width: 2, height: 1, fileBytes: 74, rgbaBytes: 8}};
const cases = [];
for (const screen of ['title', 'hud']) {
  cases.push({name: screen, projection: projectScreen(ui, screen, 1280, 720,
    {'game:coins': 23, 'game:canUse': false, 'level:status': '한글\u0000끝'}, sizes), images: ui.images});
}
cases.push({name: 'scaled', projection: projectScreen(ui, 'title', 640, 360, {}, sizes), images: ui.images});
process.stdout.write(JSON.stringify(cases));
