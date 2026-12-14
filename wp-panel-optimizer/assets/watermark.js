(function () {
    const root = document.querySelector('#wpp-mark');
    if (!root) return;
    const find = selector => root.querySelector(selector);
    const input = key => find('[name="wpp_mark[' + key + ']"]');
    const value = key => Number(input(key).value);
    const canvas = find('canvas');
    const ctx = canvas.getContext('2d');
    const logo = find('#wpp-logo-preview');
    const photo = new Image();

    function draw() {
        root.querySelectorAll('input[type=range]').forEach(range => {
            range.nextElementSibling.value = range.value + '%';
        });
        const w = photo.naturalWidth || 1200, h = photo.naturalHeight || 800;
        const ratio = Math.min(1, 1200 / Math.max(w, h));
        canvas.width = Math.max(1, Math.round(w * ratio));
        canvas.height = Math.max(1, Math.round(h * ratio));
        ctx.scale(canvas.width / w, canvas.height / h);
        if (photo.naturalWidth) {
            ctx.drawImage(photo, 0, 0);
        } else {
            const sky = ctx.createLinearGradient(0, 0, 0, h);
            sky.addColorStop(0, '#88bfd4');
            sky.addColorStop(1, '#ffdfae');
            ctx.fillStyle = sky;
            ctx.fillRect(0, 0, w, h);
            ctx.fillStyle = '#fff5cf';
            ctx.beginPath();
            ctx.arc(860, 248, 95, 0, Math.PI * 2);
            ctx.fill();
            ['#71979b', '#426e79', '#204352'].forEach((color, i) => {
                ctx.fillStyle = color;
                ctx.beginPath();
                ctx.moveTo(0, h);
                for (let x = 0; x <= w; x += 10) {
                    ctx.lineTo(x, 430 + 102 * i + 90 * Math.sin(x / 230 + i * 2.5) + 16 * Math.sin(x / 48));
                }
                ctx.lineTo(w, h);
                ctx.fill();
            });
        }
        const small = w < value('width') || h < value('height');
        find('#wpp-mark-small').hidden = !small;
        if (small || logo.hidden || !logo.naturalWidth) return;
        const pos = Number(find('input[type=radio]:checked').value);
        const pad = pos === 4 ? 0 : Math.round(Math.min(w, h) * value('margin') / 100);
        const scale = Math.min(1, w * value('size') / 100 / logo.naturalWidth, (h - 2 * pad) / logo.naturalHeight);
        const sw = Math.max(1, Math.round(logo.naturalWidth * scale));
        const sh = Math.max(1, Math.round(logo.naturalHeight * scale));
        const x = Math.round(pad + (w - sw - 2 * pad) * (pos % 3) / 2);
        const y = Math.round(pad + (h - sh - 2 * pad) * Math.floor(pos / 3) / 2);
        ctx.globalAlpha = value('opacity') / 100;
        ctx.drawImage(logo, x, y, sw, sh);
    }

    function choose(asset) {
        const frame = wp.media({
            multiple: false, library: { type: asset ? 'image/png' : 'image' },
            uploader: asset, title: find(asset ? '#wpp-logo-select' : '#wpp-preview-select').textContent
        });
        if (asset) {
            frame.on('open uploader:ready', () => {
                frame.uploader?.uploader?.param('wpp_mark_asset', root.dataset.asset);
            });
        }
        frame.on('select', () => {
            const media = frame.state().get('selection').first().toJSON();
            if (asset) {
                input('id').value = media.id;
                logo.hidden = false;
                logo.src = media.url;
            } else {
                photo.src = media.url;
            }
            draw();
        });
        frame.open();
    }
    find('#wpp-logo-select').onclick = () => choose(true);
    find('#wpp-preview-select').onclick = () => choose(false);
    find('#wpp-logo-remove').onclick = () => {
        logo.hidden = true;
        logo.removeAttribute('src');
        input('id').value = 0;
        draw();
    };
    photo.onload = logo.onload = draw;
    root.addEventListener('input', draw);
    draw();
})();
