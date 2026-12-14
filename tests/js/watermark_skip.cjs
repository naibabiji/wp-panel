const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const src = fs.readFileSync(__dirname + '/../../wp-panel-optimizer/assets/watermark-skip.js', 'utf8');

for (const modal of [false, true]) {
    const box = {checked: true, value: 'skip-token'};
    const root = {querySelector: () => box.checked ? box : null};
    const handlers = {};
    const params = {post_id: 13};
    const up = {
        settings: {multipart_params: params},
        bind(name, fn) { handlers[name] = fn; }
    };
    class Uploader { init() {} }
    const wp = modal ? {Uploader} : {};
    const window = {wp, uploader: up};
    const document = {querySelector: () => modal ? null : root};
    vm.runInNewContext(src, {jQuery: fn => fn(), wp, window, document});
    if (modal) Object.assign(new Uploader(), {uploader: up, dropzone: [root]}).init();

    const batch = [{}, {}];
    handlers.FilesAdded(up, batch);
    assert.equal(box.checked, false);
    const next = {};
    handlers.FilesAdded(up, [next]);
    for (const file of batch) {
        handlers.BeforeUpload(up, file);
        assert.equal(params.wpp_mark_action, 'skip-token');
    }
    handlers.BeforeUpload(up, next);
    assert.deepEqual(params, {post_id: 13});
}
console.log('watermark queue tests passed');
