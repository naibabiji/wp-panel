<?php
// Run with PHP 8.1+, GD (including WebP) and EXIF.
define('ABSPATH', '/test/');
require __DIR__ . '/../../wp-panel-optimizer/includes/trait-image-optimizer.php';
require __DIR__ . '/../../wp-panel-optimizer/includes/trait-watermark.php';

class Fixture {
    use WPP_Optimizer_Image_Trait, WPP_Optimizer_Watermark_Trait;
    static function save() { return self::save_watermark(); }
}
function absint($v) { return abs((int) $v); }
function get_option($key, $default = null) { return $GLOBALS['options'][$key] ?? $default; }
function update_option($key, $value) { $GLOBALS['options'][$key] = $value; }
function wp_unslash($input) { return $input; }
function wp_is_stream($file) { return false; }
function wp_get_upload_dir() { return ['basedir' => $GLOBALS['dir']]; }
function get_post_type($id) { return 'attachment'; }
function get_post_mime_type($id) { return 'image/png'; }
function get_attached_file($id) { return $GLOBALS['dir'] . "/$id.png"; }
function trailingslashit($path) { return $path . '/'; }
function current_user_can($cap) { return true; }
function wp_verify_nonce($token, $action) { return $token === $action; }
function verify($condition, $msg) { if (!$condition) throw new Exception($msg); }

function upload($format = 'png', $width = 1000, $height = 600) {
    $im = imagecreatetruecolor($width, $height);
    imagealphablending($im, false);
    imagesavealpha($im, true);
    imagefill($im, 0, 0, $format === 'jpeg' ? 0 : 0x7f000000);
    $path = $GLOBALS['dir'] . '/input';
    $encode = 'image' . $format;
    $encode($im, $path);
    $original = file_get_contents($path);
    $file = Fixture::convert_uploaded_image(['tmp_name' => $path, 'name' => "test.$format"]);
    $result = file_get_contents($path);
    return [imagecreatefromstring($result), $file, $original === $result];
}

function pngChunk($type, $data) {
    return pack('N', strlen($data)) . $type . $data . hash('crc32b', $type . $data, true);
}

function animatedPNG() {
    $size = pack('NN', 600, 400);
    $control = $size . pack('NNnnCC', 0, 0, 1, 10, 0, 0);
    $frame = fn($color) => gzcompress(str_repeat("\0" . str_repeat($color, 600), 400));
    return "\x89PNG\r\n\x1a\n" . pngChunk('IHDR', $size . "\x08\0\0\0\0")
        . pngChunk('acTL', pack('NN', 2, 0))
        . pngChunk('fcTL', pack('N', 0) . $control) . pngChunk('IDAT', $frame("\0"))
        . pngChunk('fcTL', pack('N', 1) . $control) . pngChunk('fdAT', pack('N', 2) . $frame("\xff"))
        . pngChunk('IEND', '');
}

$dir = sys_get_temp_dir() . '/mark-' . bin2hex(random_bytes(8));
mkdir($dir, 0700);
try {
    $logo = imagecreatetruecolor(300, 150);
    imagealphablending($logo, false);
    imagesavealpha($logo, true);
    imagefill($logo, 0, 0, 0xff0000);
    imagefilledrectangle($logo, 150, 0, 299, 149, 0x40ff0000);
    imagepng($logo, "$dir/1.png");
    verify(upload()[2], 'default off');
    $_POST['wpp_mark'] = ['enabled' => 1, 'id' => 1];
    verify(Fixture::save(), 'save');
    $animation = animatedPNG();
    file_put_contents("$dir/animation.png", $animation);
    verify(imagecreatefrompng("$dir/animation.png") !== false, 'GD can flatten animation');
    Fixture::convert_uploaded_image(['name' => 'animation.png', 'tmp_name' => "$dir/animation.png"]);
    verify(file_get_contents("$dir/animation.png") === $animation, 'preserve APNG');
    [$image, $file] = upload();
    verify($file['type'] === 'image/png' && (imagecolorat($image, 832, 507) >> 24) === 38, 'position and opacity');
    verify((imagecolorat($image, 950, 520) >> 24) === 83, 'source alpha');
    verify((imagecolorat($image, 831, 507) >> 24) === 127, 'transparent background');
    verify(upload('png', 599)[2] && upload('png', 1000, 399)[2], 'skip small');
    verify(!upload('webp')[2], 'static WebP');
    verify(upload('jpeg')[1]['type'] === 'image/jpeg', 'JPEG');
    $options[Fixture::OPTION_IMAGE_MODE] = 'webp';
    verify(upload('jpeg')[1]['name'] === 'test.webp', 'convert');
    $_POST['wpp_mark_asset'] = 'wpp-mark-asset';
    verify(upload()[2], 'asset bypass');
    unset($_POST['wpp_mark_asset']);
    $_POST['wpp_mark_action'] = 'wpp-skip-mark';
    verify(upload('webp')[2], 'temporary bypass');
    verify(upload('jpeg')[1]['type'] === 'image/webp', 'compression still active');
    unset($_POST['wpp_mark_action']);
    $options[Fixture::OPTION_IMAGE_MODE] = 'off';
    $_POST['wpp_mark']['id'] = 2;
    verify(!Fixture::save() && $options[Fixture::WATERMARK]['id'] === 1, 'invalid selection');
    unlink("$dir/1.png");
    verify(upload()[2] && get_option(Fixture::WATERMARK_FAILURES) === 1, 'missing logo');
    echo "watermark tests passed\n";
} finally {
    foreach (glob("$dir/*") as $path) unlink($path);
    rmdir($dir);
}
