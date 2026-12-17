namespace fs;

import std;
import os;
import fs.copy;
import fs.listing;

extern fn fb_md5_hex(data: const u8[:]) = "fb_md5_hex";
extern fn fb_unique_id() -> i64 = "fb_unique_id";

fn home_dir() -> u8[>..] {
    var out: u8[>..] = [];
    if !env("HOME", out) { out.append("/tmp"); }
    return out;
}

fn cache_dir() -> u8[>..] {
    var out: u8[>..] = [];
    if !env("XDG_CACHE_HOME", out) || out.len == 0 {
        out.resize(0, 0);
        out.append(home_dir());
        out.append("/.cache");
    }
    var base: u8[>..] = [];
    base.append(out);
    base.append("/sucuri");
    make_dir(base);
    out = copy(base);
    out.append("/thumbs");
    make_dir(out);
    return out;
}

fn md5_hex(data: const u8[:]) -> u8[>..] {
    fb_md5_hex(data);
    var out: u8[>..] = [];
    let n = fb_aux_len();
    var i: i32 = 0;
    while (i < n) {
        out.push(fb_aux_char(i) as! u8);
        i += 1;
    }
    return out;
}

fn has_ext(path: const u8[:], ext: const u8[:]) -> bool {
    if path.len < ext.len + 1 { return false; }
    var i = path.len - ext.len;
    if path[i - 1] != '.' { return false; }
    for j in ext.len {
        var c = path[i + j];
        if c >= 'A' && c <= 'Z' { c = c + 32; }
        if c != ext[j] { return false; }
    }
    return true;
}

fn is_fast_image(path: const u8[:]) -> bool {
    return has_ext(path, "png") || has_ext(path, "jpg") || has_ext(path, "jpeg") ||
           has_ext(path, "jfif") || has_ext(path, "gif") || has_ext(path, "webp") ||
           has_ext(path, "bmp");
}

fn is_image(path: const u8[:]) -> bool {
    return is_fast_image(path) ||
           has_ext(path, "tif") || has_ext(path, "tiff") || has_ext(path, "ico") ||
           has_ext(path, "avif") || has_ext(path, "heic") || has_ext(path, "heif") ||
           has_ext(path, "jxl") || has_ext(path, "ppm") || has_ext(path, "pgm") ||
           has_ext(path, "pbm") || has_ext(path, "tga") || has_ext(path, "jp2") ||
           has_ext(path, "dds") || has_ext(path, "exr");
}

fn needs_raster_convert(path: const u8[:]) -> bool {
    return is_image(path) && !is_fast_image(path);
}

fn is_svg(path: const u8[:]) -> bool {
    return has_ext(path, "svg");
}

fn is_video(path: const u8[:]) -> bool {
    return has_ext(path, "mp4") || has_ext(path, "mkv") || has_ext(path, "avi") ||
           has_ext(path, "mov") || has_ext(path, "webm") || has_ext(path, "m4v") ||
           has_ext(path, "wmv") || has_ext(path, "mpg") || has_ext(path, "mpeg") ||
           has_ext(path, "3gp") || has_ext(path, "ts") || has_ext(path, "m2ts") ||
           has_ext(path, "ogv") || has_ext(path, "flv");
}

fn is_pdf(path: const u8[:]) -> bool {
    return has_ext(path, "pdf");
}

fn finish_thumbnail(tmp: const u8[:], final_path: const u8[:]) -> bool {
    if !file_exists(tmp) { return false; }
    if rename_file(tmp, final_path) { return true; }
    delete_file(tmp);
    return file_exists(final_path);
}

// Returns a path to an image that can be loaded as a thumbnail, or empty.
// Video/SVG/PDF frames are rendered into the per-user cache using a key
// that includes both path and requested pixel size.
fn thumbnail_source_for(path: const u8[:], size_in: i64) -> u8[..1024] {
    var out: u8[..1024] = [];
    if is_image(path) && !needs_raster_convert(path) {
        out.resize(0, 0);
        out.append(path);
        return out;
    }
    if !is_video(path) && !is_pdf(path) && !is_svg(path) && !needs_raster_convert(path) {
        return out;
    }
    var size = size_in;
    if size < 32 { size = 32; }
    if size > 1600 { size = 1600; }
    var size_text: u8[>..] = [];
    size_text.append(str(size));
    var material: u8[>..] = [];
    material.append(path);
    material.push('|');
    material.append(size_text);
    let key = md5_hex(material);
    var cd = cache_dir();

    if (is_image(path) && needs_raster_convert(path)) || is_svg(path) {
        // SVG is not in the Qt image plugin set here, and some raster formats
        // (TIFF/ICO/AVIF/HEIC/JXL) may not be decodable by Qt either. Convert
        // once into a bounded cached PNG via Inkscape (SVG) or ImageMagick.
        var expected: u8[>..] = [];
        expected.append(cd);
        expected.push('/');
        expected.append(key);
        expected.append(".png");
        if file_exists(expected) {
            out.resize(0, 0);
            out.append(expected);
            return out;
        }
        var tmp: u8[>..] = [];
        tmp.append(cd);
        tmp.push('/');
        tmp.append(".tmp-");
        tmp.append(str(fb_unique_id()));
        tmp.append(".png");
        var ok = false;
        var resize_arg: u8[>..] = [];
        resize_arg.append(size_text);
        resize_arg.push('x');
        resize_arg.append(size_text);
        resize_arg.push('>');
        if is_svg(path) {
            var export_arg: u8[>..] = [];
            export_arg.append("--export-filename=");
            export_arg.append(tmp);
            var argv: const u8[:][>..] = ["inkscape", path, "--export-type=png", export_arg, "--export-width", size_text];
            if run_argv_to(copy(argv), "") && file_exists(tmp) {
                ok = finish_thumbnail(tmp, expected);
            }
        }
        if !ok {
            if file_exists(tmp) { delete_file(tmp); }
            var magick_argv: const u8[:][>..] = ["magick", "-background", "none", path, "-resize", resize_arg, tmp];
            if run_argv_to(copy(magick_argv), "") && file_exists(tmp) {
                ok = finish_thumbnail(tmp, expected);
            }
        }
        if !ok {
            if file_exists(tmp) { delete_file(tmp); }
            var convert_argv: const u8[:][>..] = ["convert", "-background", "none", path, "-resize", resize_arg, tmp];
            if run_argv_to(copy(convert_argv), "") && file_exists(tmp) {
                ok = finish_thumbnail(tmp, expected);
            }
        }
        if ok {
            out.resize(0, 0);
            out.append(expected);
            return out;
        }
        return out;
    }

    if is_video(path) {
        var thumb: u8[>..] = [];
        thumb.append(cd);
        thumb.push('/');
        thumb.append(key);
        thumb.append(".jpg");
        if file_exists(thumb) {
            out.resize(0, 0);
            out.append(thumb);
            return out;
        }
        var scale_filter: u8[>..] = [];
        scale_filter.append("scale=");
        scale_filter.append(size_text);
        scale_filter.append(":-1");
        var tmp: u8[>..] = [];
        tmp.append(cd);
        tmp.push('/');
        tmp.append(".tmp-");
        tmp.append(str(fb_unique_id()));
        tmp.append(".jpg");
        // Prefer a frame at 1s for typical videos, then retry at 0s for short clips.
        var argv: const u8[:][>..] = ["ffmpeg", "-y", "-ss", "00:00:01", "-i", path, "-frames:v", "1", "-vf", scale_filter, tmp];
        var ok = false;
        if run_argv_to(copy(argv), "") && file_exists(tmp) {
            ok = finish_thumbnail(tmp, thumb);
        }
        if !ok {
            if file_exists(tmp) { delete_file(tmp); }
            var argv0: const u8[:][>..] = ["ffmpeg", "-y", "-ss", "0", "-i", path, "-frames:v", "1", "-vf", scale_filter, tmp];
            if run_argv_to(copy(argv0), "") && file_exists(tmp) {
                ok = finish_thumbnail(tmp, thumb);
            }
        }
        if ok {
            out.resize(0, 0);
            out.append(thumb);
            return out;
        }
        return out;
    }
    if is_pdf(path) {
        var expected: u8[>..] = [];
        expected.append(cd);
        expected.push('/');
        expected.append(key);
        expected.append(".png");
        if file_exists(expected) {
            out.resize(0, 0);
            out.append(expected);
            return out;
        }
        var temp_prefix: u8[>..] = [];
        temp_prefix.append(cd);
        temp_prefix.push('/');
        temp_prefix.append(".tmp-");
        temp_prefix.append(str(fb_unique_id()));
        var temp_expected: u8[>..] = [];
        temp_expected.append(temp_prefix);
        temp_expected.append(".png");
        var argv: const u8[:][>..] = ["pdftoppm", "-png", "-singlefile", "-f", "1", "-l", "1", "-scale-to-x", size_text, "-scale-to-y", "-1", path, temp_prefix];
        if run_argv_to(copy(argv), "") && finish_thumbnail(temp_expected, expected) {
            out.resize(0, 0);
            out.append(expected);
            return out;
        }
        return out;
    }
    return out;
}

fn thumbnail_source(path: const u8[:]) -> u8[..1024] {
    return thumbnail_source_for(path, 192);
}
