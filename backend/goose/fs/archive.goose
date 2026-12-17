namespace fs;

import std;
import os;
import fs.copy;

fn ends_with(s: const u8[:], suf: const u8[:]) -> bool {
    if s.len < suf.len { return false; }
    for i in suf.len {
        if s[s.len - suf.len + i] != suf[i] { return false; }
    }
    return true;
}

fn extract_archive(archive: const u8[:], dest: const u8[:]) -> bool {
    var argv: const u8[:][>..] = [];
    if ends_with(archive, ".zip") {
        argv = ["unzip", "-o", archive, "-d", dest];
    } else {
        argv = ["tar", "-xf", archive, "-C", dest];
    }
    return run_argv_to(copy(argv), "");
}

// Create an archive from an explicit member list (canonical archive.create
// params: dest_dir + name + format + srcs). Members are passed to the tool
// as given (the UI sends absolute paths; zip/tar strip the leading '/').
// Passphrase is only honored for 7z (-p<pw>); other formats ignore it.
fn create_archive_srcs(archive: const u8[:], format: const u8[:], cwd: const u8[:], passphrase: const u8[:], members: const u8[:][>..]) -> bool {
    var argv: const u8[:][>..] = [];
    var pw: u8[>..] = [];
    if (format == "zip") {
        argv = ["zip", "-r", "-q", archive];
    } else if (format == "tar.xz") {
        argv = ["tar", "-cJf", archive, "-C", cwd];
    } else if (format == "tar.bz2") {
        argv = ["tar", "-cjf", archive, "-C", cwd];
    } else if (format == "7z") {
        argv = ["7z", "a", "-y", archive];
        if (passphrase.len > 0) {
            pw.append("-p");
            pw.append(passphrase);
            argv.push(pw);
        }
    } else {
        argv = ["tar", "-czf", archive, "-C", cwd];
    }
    for m in members {
        argv.push(m);
    }
    return run_argv_cwd_to(copy(argv), "", cwd);
}

fn create_archive(archive: const u8[:], src: const u8[:]) -> bool {
    if ends_with(archive, ".zip") {
        var argv: const u8[:][>..] = ["zip", "-r", archive, "."];
        return run_argv_cwd_to(copy(argv), "", src);
    }
    var argv: const u8[:][>..] = ["tar", "-czf", archive, "-C", src, "."];
    return run_argv_to(copy(argv), "");
}
