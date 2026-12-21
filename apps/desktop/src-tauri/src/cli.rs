//! Thin wrapper around the `primary` command line tool, which ships next to the
//! app as a sidecar. The app holds no subscription or proxy logic of its own;
//! everything goes through the CLI so that GUI and CLI always behave the same.

use std::ffi::OsString;
use std::path::{Path, PathBuf};
use std::process::{Command, Output, Stdio};

/// Environment variable that overrides the sidecar location (development).
pub const ENV_BIN: &str = "PRIMARY_BIN";

#[cfg(windows)]
const BIN_NAME: &str = "primary.exe";
#[cfg(not(windows))]
const BIN_NAME: &str = "primary";

/// Picks the `primary` binary: explicit override, then the file next to the
/// running executable (where Tauri puts bundled sidecars), then `PATH`.
pub fn resolve_sidecar(env_override: Option<OsString>, exe_dir: Option<&Path>) -> PathBuf {
    if let Some(p) = env_override.filter(|p| !p.is_empty()) {
        return PathBuf::from(p);
    }
    if let Some(dir) = exe_dir {
        let candidate = dir.join(BIN_NAME);
        if candidate.is_file() {
            return candidate;
        }
    }
    PathBuf::from(BIN_NAME)
}

pub fn sidecar() -> PathBuf {
    let exe = std::env::current_exe().ok();
    resolve_sidecar(
        std::env::var_os(ENV_BIN),
        exe.as_deref().and_then(Path::parent),
    )
}

/// Turns the CLI's stderr into a message for the user: the `error:` line if
/// there is one, otherwise whatever was printed.
pub fn error_message(stderr: &str, stdout: &str, code: Option<i32>) -> String {
    let errors: Vec<&str> = stderr
        .lines()
        .filter_map(|l| l.trim().strip_prefix("error:"))
        .map(str::trim)
        .filter(|l| !l.is_empty())
        .collect();
    if !errors.is_empty() {
        return errors.join("\n");
    }
    for text in [stderr, stdout] {
        let t = text.trim();
        if !t.is_empty() {
            return t.to_string();
        }
    }
    match code {
        Some(c) => format!("primary exited with status {c}"),
        None => "primary was terminated by a signal".to_string(),
    }
}

/// Runs `bin args...` to completion and captures its output.
pub fn exec(bin: &Path, args: &[&str]) -> Result<Output, String> {
    let mut cmd = Command::new(bin);
    cmd.args(args)
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped());
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        const CREATE_NO_WINDOW: u32 = 0x0800_0000;
        cmd.creation_flags(CREATE_NO_WINDOW);
    }
    cmd.output()
        .map_err(|e| format!("cannot run {}: {e}", bin.display()))
}

/// Runs `bin args...` and returns stdout, or the CLI's error message.
pub fn run_bin(bin: &Path, args: &[&str]) -> Result<String, String> {
    let out = exec(bin, args)?;
    let stdout = String::from_utf8_lossy(&out.stdout).into_owned();
    if out.status.success() {
        Ok(stdout)
    } else {
        let stderr = String::from_utf8_lossy(&out.stderr);
        Err(error_message(&stderr, &stdout, out.status.code()))
    }
}

pub fn run(args: &[&str]) -> Result<String, String> {
    run_bin(&sidecar(), args)
}

/// Mirrors the CLI's profile name rule so bad input fails before a process is
/// spawned: letters, digits, `.`, `_`, `-`; max 64 characters; no leading
/// punctuation.
pub fn valid_profile_name(name: &str) -> bool {
    let mut chars = name.chars();
    match chars.next() {
        Some(c) if c.is_ascii_alphanumeric() => {}
        _ => return false,
    }
    name.len() <= 64 && chars.all(|c| c.is_ascii_alphanumeric() || matches!(c, '.' | '_' | '-'))
}

pub fn valid_source_url(url: &str) -> bool {
    let lower = url.to_ascii_lowercase();
    (lower.starts_with("http://") || lower.starts_with("https://"))
        && !url.contains(char::is_whitespace)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn override_wins() {
        let p = resolve_sidecar(Some("/opt/p".into()), Some(Path::new("/nonexistent")));
        assert_eq!(p, PathBuf::from("/opt/p"));
    }

    #[test]
    fn falls_back_to_path_lookup() {
        let p = resolve_sidecar(None, Some(Path::new("/definitely/not/here")));
        assert_eq!(p, PathBuf::from(BIN_NAME));
    }

    #[test]
    fn prefers_sibling_binary() {
        let dir = std::env::temp_dir().join(format!("primary-sidecar-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        std::fs::write(dir.join(BIN_NAME), b"").unwrap();
        assert_eq!(resolve_sidecar(None, Some(&dir)), dir.join(BIN_NAME));
        std::fs::remove_dir_all(&dir).unwrap();
    }

    #[test]
    fn error_prefers_error_lines() {
        let msg = error_message("warning: x\nerror: sing-box not found\n", "", Some(1));
        assert_eq!(msg, "sing-box not found");
        assert_eq!(
            error_message("", "", Some(3)),
            "primary exited with status 3"
        );
        assert_eq!(error_message("boom\n", "", Some(1)), "boom");
    }

    #[test]
    fn name_validation() {
        assert!(valid_profile_name("work-1.sub_2"));
        assert!(!valid_profile_name(""));
        assert!(!valid_profile_name("-rf"));
        assert!(!valid_profile_name("a b"));
        assert!(!valid_profile_name(&"a".repeat(65)));
        assert!(valid_profile_name(&"a".repeat(64)));
    }

    #[test]
    fn url_validation() {
        assert!(valid_source_url("https://example.com/sub?token=1"));
        assert!(valid_source_url("HTTP://example.com"));
        assert!(!valid_source_url("file:///etc/passwd"));
        assert!(!valid_source_url("/etc/passwd"));
        assert!(!valid_source_url("https://a b"));
    }

    #[cfg(unix)]
    #[test]
    fn run_bin_reports_stdout_and_errors() {
        use std::os::unix::fs::PermissionsExt;
        let dir = std::env::temp_dir().join(format!("primary-fake-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        let bin = dir.join("fake");
        std::fs::write(
            &bin,
            "#!/bin/sh\nif [ \"$1\" = ok ]; then echo hello; else echo 'error: nope' >&2; exit 1; fi\n",
        )
        .unwrap();
        std::fs::set_permissions(&bin, std::fs::Permissions::from_mode(0o755)).unwrap();
        assert_eq!(run_bin(&bin, &["ok"]).unwrap().trim(), "hello");
        assert_eq!(run_bin(&bin, &["bad"]).unwrap_err(), "nope");
        assert!(run_bin(&dir.join("missing"), &[]).is_err());
        std::fs::remove_dir_all(&dir).unwrap();
    }
}
