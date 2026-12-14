(function ($) {
    // Bind to a single queue. Remember the selection for each file before
    // core switches from the upload tab to the library.
    function bind(up, root) {
        if (!up || !up.bind) return;
        up.bind('FilesAdded', function (_, files) {
            const box = root.querySelector('.wpp-mark-skip:checked');
            if (!box) return;
            files.forEach(file => { file.wppSkip = box.value; });
            box.checked = false;
        }, null, 100);
        up.bind('BeforeUpload', function (_, file) {
            const params = up.settings.multipart_params;
            if (file.wppSkip) params.wpp_mark_action = file.wppSkip;
            else delete params.wpp_mark_action;
        });
    }
    // Standard Media Library and editor media dialogs.
    if (window.wp?.Uploader) {
        const init = wp.Uploader.prototype.init;
        wp.Uploader.prototype.init = function () {
            init.apply(this, arguments);
            bind(this.uploader, this.dropzone?.[0] || document);
        };
    }
    // Media → Add New uses the classic standalone uploader.
    $(function () {
        const form = document.querySelector('#file-form');
        if (form) bind(window.uploader, form);
    });
})(jQuery);
