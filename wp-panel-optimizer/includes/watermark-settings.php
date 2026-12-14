<?php
if (!defined('ABSPATH')) exit;
$path = self::watermark_path($mark['id']);
$failures = (int) get_option(self::WATERMARK_FAILURES, 0);
$positions = [
    __('Top left', 'wp-panel-optimizer'), __('Top center', 'wp-panel-optimizer'), __('Top right', 'wp-panel-optimizer'),
    __('Middle left', 'wp-panel-optimizer'), __('Center', 'wp-panel-optimizer'), __('Middle right', 'wp-panel-optimizer'),
    __('Bottom left', 'wp-panel-optimizer'), __('Bottom center', 'wp-panel-optimizer'), __('Bottom right', 'wp-panel-optimizer'),
];
?>
<section class="wpp-section" id="wpp-mark" data-asset="<?php echo esc_attr(wp_create_nonce('wpp-mark-asset')); ?>">
    <header class="wpp-section__head">
        <h2 class="wpp-section__title"><span class="dashicons dashicons-format-image" aria-hidden="true"></span><?php esc_html_e('Image watermark', 'wp-panel-optimizer'); ?></h2>
        <p class="wpp-section__desc"><?php esc_html_e('New JPEG, static PNG and static WebP uploads only. WordPress admin uses server-generated thumbnails while enabled. Watermarking re-encodes images permanently, may remove metadata and can increase file size. Keep your originals.', 'wp-panel-optimizer'); ?></p>
    </header>
    <div class="wpp-section__body">
        <label><input type="checkbox" name="wpp_mark[enabled]" value="1" <?php checked($mark['enabled']); disabled(!$imageEnvReady); ?>>
            <strong><?php esc_html_e('Automatically add a watermark', 'wp-panel-optimizer'); ?></strong></label>
        <?php if ($mark['enabled'] && !$path): ?>
            <p class="notice notice-warning"><?php esc_html_e('Watermark unavailable. Select another PNG.', 'wp-panel-optimizer'); ?></p>
        <?php endif; ?>
        <?php if ($failures): ?>
            <p><?php echo esc_html(sprintf(__('Watermark failures to date: %d. Uploads were allowed to continue.', 'wp-panel-optimizer'), $failures)); ?></p>
        <?php endif; ?>
        <div class="wpp-mark-grid">
            <div>
                <input type="hidden" name="wpp_mark[id]" value="<?php echo (int) $mark['id']; ?>">
                <img id="wpp-logo-preview" alt="" <?php if ($path): ?>src="<?php echo esc_url(wp_get_attachment_url($mark['id'])); ?>"<?php else: ?>hidden<?php endif; ?>>
                <button type="button" class="button" id="wpp-logo-select"><?php esc_html_e('Select watermark', 'wp-panel-optimizer'); ?></button>
                <button type="button" class="button-link" id="wpp-logo-remove"><?php esc_html_e('Remove', 'wp-panel-optimizer'); ?></button>
                <p class="wpp-field__note"><?php esc_html_e('Transparent PNG recommended. Up to 2 MB and 2048 × 2048 px. Small logos are never enlarged.', 'wp-panel-optimizer'); ?></p>
                <fieldset><legend><?php esc_html_e('Position', 'wp-panel-optimizer'); ?></legend>
                    <div class="wpp-mark-positions">
                        <?php foreach ($positions as $i => $label): ?>
                            <label><input type="radio" name="wpp_mark[position]" value="<?php echo (int) $i; ?>" <?php checked($mark['position'], $i); ?>><span><?php echo esc_html($label); ?></span></label>
                        <?php endforeach; ?>
                    </div>
                </fieldset>
                <?php foreach ([
                    'size' => [__('Relative width', 'wp-panel-optimizer'), 5, 50],
                    'opacity' => [__('Opacity', 'wp-panel-optimizer'), 10, 100],
                    'margin' => [__('Edge distance', 'wp-panel-optimizer'), 0, 15],
                ] as $key => [$label, $min, $max]): ?>
                    <label class="wpp-mark-range"><?php echo esc_html($label); ?>
                        <input type="range" name="wpp_mark[<?php echo esc_attr($key); ?>]" min="<?php echo (int) $min; ?>" max="<?php echo (int) $max; ?>" value="<?php echo (int) $mark[$key]; ?>">
                        <output></output>
                    </label>
                <?php endforeach; ?>
                <label><?php esc_html_e('Min. width', 'wp-panel-optimizer'); ?> <input type="number" min="0" max="100000000" name="wpp_mark[width]" value="<?php echo (int) $mark['width']; ?>"> px</label>
                <label><?php esc_html_e('Min. height', 'wp-panel-optimizer'); ?> <input type="number" min="0" max="100000000" name="wpp_mark[height]" value="<?php echo (int) $mark['height']; ?>"> px</label>
                <p class="wpp-field__note"><?php esc_html_e('Both dimensions must qualify. Set either to 0 for no minimum.', 'wp-panel-optimizer'); ?></p>
            </div>
            <div>
                <strong><?php esc_html_e('Watermark preview', 'wp-panel-optimizer'); ?></strong>
                <canvas width="1200" height="800"></canvas>
                <p id="wpp-mark-small" hidden><?php esc_html_e('Below the minimum size. No watermark will be applied.', 'wp-panel-optimizer'); ?></p>
                <button type="button" class="button" id="wpp-preview-select"><?php esc_html_e('Change preview image', 'wp-panel-optimizer'); ?></button>
                <p class="wpp-field__note"><?php esc_html_e('Preview only. Cropped thumbnails can lose the watermark.', 'wp-panel-optimizer'); ?></p>
            </div>
        </div>
    </div>
</section>
