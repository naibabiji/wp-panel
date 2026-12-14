<?php
if (!defined('ABSPATH')) exit;

trait WPP_Optimizer_Watermark_Trait {
    const WATERMARK = 'wpp_optimizer_image_watermark';
    const WATERMARK_FAILURES = 'wpp_optimizer_image_watermark_failures';

    private static function watermark_settings($values = null) {
        $values = (array) ($values ?? get_option(self::WATERMARK, []));
        $settings = ['enabled' => !empty($values['enabled']), 'id' => absint($values['id'] ?? 0)];
        foreach ([
            'position' => [8, 0, 8], 'size' => [15, 5, 50], 'opacity' => [70, 10, 100],
            'margin' => [3, 0, 15], 'width' => [600, 0, 100000000], 'height' => [400, 0, 100000000],
        ] as $key => [$default, $min, $max]) {
            $settings[$key] = max($min, min($max, (int) ($values[$key] ?? $default)));
        }
        return $settings;
    }

    // APNG requires acTL before the first IDAT. Skip payloads and CRCs,
    // so metadata containing the literal "acTL" is not mistaken for animation.
    private static function static_png($path) {
        $stream = @fopen($path, 'rb');
        if (!$stream) return false;
        try {
            if (fseek($stream, 8) !== 0) return false;
            while (strlen($header = fread($stream, 8)) === 8) {
                $type = substr($header, 4);
                if ($type === 'IDAT') return true;
                if ($type === 'acTL' || $type === 'IEND') return false;
                $size = unpack('N', $header)[1];
                if (fseek($stream, $size + 4, SEEK_CUR) !== 0) return false;
            }
            return false;
        } finally {
            fclose($stream);
        }
    }

    // Only local Media Library files, including after attachment replacement.
    private static function watermark_path($id) {
        if (!$id || get_post_type($id) !== 'attachment' || get_post_mime_type($id) !== 'image/png') {
            return false;
        }
        $file = get_attached_file($id, true);
        $base = realpath(wp_get_upload_dir()['basedir']);
        $path = $file && !wp_is_stream($file) ? realpath($file) : false;
        if (!$base || !$path || !str_starts_with($path, trailingslashit($base)) ||
            !is_file($path) || !is_readable($path) || filesize($path) > 2097152) {
            return false;
        }
        $info = @getimagesize($path);
        return $info && $info[2] === IMAGETYPE_PNG && max($info[0], $info[1]) <= 2048 && self::static_png($path) ? $path : false;
    }

    private static function save_watermark() {
        if (!isset($_POST['wpp_mark']['id']) || !self::image_optimizer_env_ready()) return true;
        $mark = self::watermark_settings(wp_unslash($_POST['wpp_mark']));
        if ($mark['enabled'] || $mark['id']) {
            $path = self::watermark_path($mark['id']);
            if (!$path || !current_user_can('read_post', $mark['id']) || !@imagecreatefrompng($path)) {
                if ($mark['enabled']) return false;
                $mark['id'] = 0;
            }
        }
        update_option(self::WATERMARK, $mark);
        return true;
    }

    private static function watermark_failed() {
        update_option(self::WATERMARK_FAILURES, (int) get_option(self::WATERMARK_FAILURES, 0) + 1, false);
    }

    private static function apply_watermark($image, $mark) {
        $path = self::watermark_path($mark['id']);
        $logo = $path ? @imagecreatefrompng($path) : false;
        if (!$logo) return false;
        $w = imagesx($image);
        $h = imagesy($image);
        $col = $mark['position'] % 3;
        $row = intdiv($mark['position'], 3);
        $pad = $mark['position'] === 4 ? 0 : round(min($w, $h) * $mark['margin'] / 100);
        $scale = min(1, $w * $mark['size'] / 100 / imagesx($logo), ($h - 2 * $pad) / imagesy($logo));
        $sw = max(1, (int) round(imagesx($logo) * $scale));
        $sh = max(1, (int) round(imagesy($logo) * $scale));
        $x = (int) round($pad + ($w - $sw - 2 * $pad) * $col / 2);
        $y = (int) round($pad + ($h - $sh - 2 * $pad) * $row / 2);
        $layer = imagecreatetruecolor($sw, $sh);
        if (!$layer) return false;
        imagealphablending($layer, false);
        if (!imagecopyresampled($layer, $logo, 0, 0, 0, 0, $sw, $sh, imagesx($logo), imagesy($logo))) return false;
        // GD alpha is inverted. Scale coverage before source-over blending.
        if ($mark['opacity'] < 100) {
            $alpha = [];
            for ($i = 0; $i <= 127; $i++) {
                $alpha[$i] = (127 - (int) round((127 - $i) * $mark['opacity'] / 100)) << 24;
            }
            for ($j = 0; $j < $sh; $j++) {
                for ($i = 0; $i < $sw; $i++) {
                    $pixel = imagecolorat($layer, $i, $j);
                    imagesetpixel($layer, $i, $j, ($pixel & 0xffffff) | $alpha[$pixel >> 24]);
                }
            }
        }
        if (!imageistruecolor($image) && !imagepalettetotruecolor($image)) return false;
        imagealphablending($image, true);
        imagesavealpha($image, true);
        return imagecopy($image, $layer, $x, $y, 0, 0, $sw, $sh);
    }

    public static function watermark_upload_assets() {
        if (is_admin() && current_user_can('upload_files')) {
            wp_enqueue_script('wpp-mark-skip', plugin_dir_url(WPP_OPTIMIZER_PLUGIN_FILE) . 'assets/watermark-skip.js', current_action() === 'wp_enqueue_media' ? ['wp-plupload'] : ['plupload-handlers'], self::VERSION, true);
        }
    }

    public static function watermark_skip_control() {
        if (!current_user_can('upload_files')) return;
        ?>
        <p><label><input type="checkbox" class="wpp-mark-skip" name="wpp_mark_action" value="<?php echo esc_attr(wp_create_nonce('wpp-skip-mark')); ?>">
            <?php echo esc_html__('Skip watermark for this upload', 'wp-panel-optimizer'); ?></label></p>
        <?php
    }
}
