const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const template = fs.readFileSync(path.join(__dirname, '../../templates/site_logs.html'), 'utf8');
const script = template.match(/<script>([\s\S]*?)<\/script>/)[1];

async function check(base, logType, content, expected) {
    const context = {api: async () => ({success: true, data: {content}})};
    vm.runInNewContext(script, context);
    const scrolls = [];
    const viewer = Object.assign(context.siteLogViewer(base), {
        site: {id: 1}, logType,
        $nextTick: callback => callback(),
        $refs: Object.fromEntries(['logPreview', 'fullLogPreview'].map(ref =>
            [ref, {scrollTo: (x, y) => scrolls.push([ref, x, y])}]))
    });
    await viewer.fetchLogs();
    assert.equal(viewer.logContent, expected);
    assert.deepEqual(scrolls, [['logPreview', 0, 0], ['fullLogPreview', 0, 0]]);
}

(async () => {
    for (const base of ['/websites', '/proxy/sites']) {
        await check(base, 'access', 'old\nmiddle\nnew', 'new\nmiddle\nold');
        await check(base, 'access', 'No records', 'No records');
        const first = '2026/12/20 12:00:00 [error] first\ntrace';
        const last = '2026/12/20 12:00:00 [error] second\nmore';
        await check(base, 'error', first + '\n' + last, last + '\n' + first);
    }
    await check('/websites', 'security', 'old\r\nnew', 'new\nold');
})();
