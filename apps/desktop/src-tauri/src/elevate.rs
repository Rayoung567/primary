//! Running the `primary` CLI with administrator rights. Only TUN needs this:
//! creating a network device is a privileged operation, and the app itself
//! never runs elevated. The operating system asks the user for permission each
//! time (polkit on Linux, the system dialog on macOS, UAC on Windows).

use std::path::Path;

/// Shown when the user dismisses or refuses the permission dialog. The front
/// end recognises this text.
pub const DENIED: &str = "administrator permission was not granted";

/// Environment variable naming a command to put in front of the program
/// instead of the platform's own mechanism (Linux / macOS), e.g. `sudo -n`.
/// Meant for development and automated tests.
pub const ENV_ELEVATE: &str = "PRIMARY_ELEVATE";

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Os {
    Linux,
    Darwin,
    Windows,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Plan {
    pub program: String,
    pub args: Vec<String>,
}

pub fn current_os() -> Os {
    if cfg!(windows) {
        Os::Windows
    } else if cfg!(target_os = "macos") {
        Os::Darwin
    } else {
        Os::Linux
    }
}

/// POSIX shell quoting with single quotes.
fn sh_quote(s: &str) -> String {
    format!("'{}'", s.replace('\'', r"'\''"))
}

/// PowerShell single-quoted string.
fn ps_quote(s: &str) -> String {
    format!("'{}'", s.replace('\'', "''"))
}

/// One argument in a Windows command line.
fn win_arg(s: &str) -> String {
    format!("\"{}\"", s.replace('"', "\\\""))
}

/// Builds the command that runs `program args...` with administrator rights.
/// `override_prefix` replaces the mechanism on Linux and macOS.
pub fn plan(
    os: Os,
    override_prefix: Option<&str>,
    program: &Path,
    args: &[String],
) -> Result<Plan, String> {
    if os != Os::Windows && !program.is_absolute() {
        return Err(format!(
            "cannot elevate {}: the path is not absolute",
            program.display()
        ));
    }
    let prog = program.to_string_lossy().into_owned();

    if os != Os::Windows {
        if let Some(prefix) = override_prefix.map(str::trim).filter(|p| !p.is_empty()) {
            let mut words = prefix.split_whitespace().map(str::to_owned);
            let first = words.next().unwrap_or_default();
            let mut rest: Vec<String> = words.collect();
            rest.push(prog);
            rest.extend(args.iter().cloned());
            return Ok(Plan {
                program: first,
                args: rest,
            });
        }
    }

    match os {
        Os::Linux => {
            let mut a = vec![prog];
            a.extend(args.iter().cloned());
            Ok(Plan {
                program: "pkexec".into(),
                args: a,
            })
        }
        Os::Darwin => {
            let line = std::iter::once(prog.as_str())
                .chain(args.iter().map(String::as_str))
                .map(sh_quote)
                .collect::<Vec<_>>()
                .join(" ");
            let escaped = line.replace('\\', "\\\\").replace('"', "\\\"");
            Ok(Plan {
                program: "osascript".into(),
                args: vec![
                    "-e".into(),
                    format!("do shell script \"{escaped}\" with administrator privileges"),
                ],
            })
        }
        Os::Windows => {
            let arg_list = args
                .iter()
                .map(|a| win_arg(a))
                .collect::<Vec<_>>()
                .join(" ");
            let script = format!(
                "$p = Start-Process -FilePath {} -ArgumentList {} -Verb RunAs -WindowStyle Hidden -Wait -PassThru; exit $p.ExitCode",
                ps_quote(&prog),
                ps_quote(&arg_list)
            );
            Ok(Plan {
                program: "powershell.exe".into(),
                args: vec![
                    "-NoProfile".into(),
                    "-NonInteractive".into(),
                    "-WindowStyle".into(),
                    "Hidden".into(),
                    "-Command".into(),
                    script,
                ],
            })
        }
    }
}

/// Recognises "the user said no" in the way each mechanism reports it.
pub fn is_denied(os: Os, code: Option<i32>, stderr: &str) -> bool {
    let lower = stderr.to_ascii_lowercase();
    match os {
        // pkexec: 126 = dialog dismissed, 127 = not authorized or no agent.
        Os::Linux => matches!(code, Some(126) | Some(127)),
        Os::Darwin => lower.contains("user canceled") || lower.contains("(-128)"),
        Os::Windows => {
            lower.contains("canceled by the user") || lower.contains("cancelled by the user")
        }
    }
}

/// Runs `program args...` elevated and returns its stdout.
pub fn run(program: &Path, args: &[String]) -> Result<String, String> {
    let os = current_os();
    let override_prefix = std::env::var(ENV_ELEVATE).ok();
    let p = plan(os, override_prefix.as_deref(), program, args)?;
    let refs: Vec<&str> = p.args.iter().map(String::as_str).collect();
    let out = crate::cli::exec(Path::new(&p.program), &refs).map_err(|e| {
        if os == Os::Linux && p.program == "pkexec" {
            format!("{e} (install polkit / pkexec to use TUN mode)")
        } else {
            e
        }
    })?;
    let stdout = String::from_utf8_lossy(&out.stdout).into_owned();
    let stderr = String::from_utf8_lossy(&out.stderr).into_owned();
    if out.status.success() {
        return Ok(stdout);
    }
    if override_prefix.is_none() && is_denied(os, out.status.code(), &stderr) {
        return Err(DENIED.to_string());
    }
    Err(crate::cli::error_message(
        &stderr,
        &stdout,
        out.status.code(),
    ))
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::path::PathBuf;

    fn abs() -> PathBuf {
        PathBuf::from(r"C:\Program Files\primary\primary.exe")
    }

    fn args(a: &[&str]) -> Vec<String> {
        a.iter().map(|s| s.to_string()).collect()
    }

    #[test]
    fn linux_uses_pkexec_with_separate_arguments() {
        let p = plan(
            Os::Linux,
            None,
            Path::new("/usr/bin/primary"),
            &args(&["--home", "/home/a b/.config/primary", "start", "--tun"]),
        )
        .unwrap();
        assert_eq!(p.program, "pkexec");
        assert_eq!(
            p.args,
            args(&[
                "/usr/bin/primary",
                "--home",
                "/home/a b/.config/primary",
                "start",
                "--tun"
            ])
        );
    }

    #[test]
    fn override_prefix_wins_on_unix_only() {
        let p = plan(
            Os::Linux,
            Some("sudo -n"),
            Path::new("/usr/bin/primary"),
            &args(&["stop"]),
        )
        .unwrap();
        assert_eq!(p.program, "sudo");
        assert_eq!(p.args, args(&["-n", "/usr/bin/primary", "stop"]));
        let w = plan(Os::Windows, Some("sudo -n"), &abs(), &args(&["stop"])).unwrap();
        assert_eq!(w.program, "powershell.exe");
        assert!(
            plan(Os::Linux, Some("   "), Path::new("/usr/bin/primary"), &[])
                .unwrap()
                .program
                == "pkexec"
        );
    }

    #[test]
    fn relative_program_is_rejected() {
        assert!(plan(Os::Linux, None, Path::new("primary"), &[]).is_err());
    }

    #[test]
    fn macos_quotes_for_shell_and_applescript() {
        let p = plan(
            Os::Darwin,
            None,
            Path::new("/Applications/My App/primary"),
            &args(&["--home", "/Users/o'neil/x", "start", "--tun"]),
        )
        .unwrap();
        assert_eq!(p.program, "osascript");
        assert_eq!(p.args[0], "-e");
        assert_eq!(
            p.args[1],
            r#"do shell script "'/Applications/My App/primary' '--home' '/Users/o'\\''neil/x' 'start' '--tun'" with administrator privileges"#
        );
        let q = plan(Os::Darwin, None, Path::new("/p"), &args(&["a\"b"])).unwrap();
        assert!(q.args[1].contains(r#"'a\"b'"#));
    }

    #[test]
    fn windows_builds_a_run_as_script() {
        let p = plan(
            Os::Windows,
            None,
            &abs(),
            &args(&["--home", r"C:\Users\o'neil\primary", "start", "--tun"]),
        )
        .unwrap();
        assert_eq!(p.program, "powershell.exe");
        let script = p.args.last().unwrap();
        assert!(script.contains(r"-FilePath 'C:\Program Files\primary\primary.exe'"));
        assert!(script
            .contains(r#"-ArgumentList '"--home" "C:\Users\o''neil\primary" "start" "--tun"'"#));
        assert!(script.contains("-Verb RunAs"));
        assert!(script.ends_with("exit $p.ExitCode"));
    }

    #[test]
    fn denial_detection() {
        assert!(is_denied(Os::Linux, Some(126), ""));
        assert!(is_denied(Os::Linux, Some(127), ""));
        assert!(!is_denied(Os::Linux, Some(1), "error: boom"));
        assert!(is_denied(
            Os::Darwin,
            Some(1),
            "execution error: User canceled. (-128)"
        ));
        assert!(is_denied(
            Os::Windows,
            Some(1),
            "The operation was canceled by the user."
        ));
        assert!(!is_denied(Os::Windows, Some(1), "something else"));
    }

    #[cfg(unix)]
    #[test]
    fn run_passes_output_and_errors_through_the_override() {
        use std::os::unix::fs::PermissionsExt;
        let dir = std::env::temp_dir().join(format!("primary-elev-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        let bin = dir.join("fake");
        std::fs::write(&bin, "#!/bin/sh\nif [ \"$1\" = ok ]; then echo fine; else echo 'error: nope' >&2; exit 1; fi\n").unwrap();
        std::fs::set_permissions(&bin, std::fs::Permissions::from_mode(0o755)).unwrap();
        let wrap = dir.join("wrap");
        std::fs::write(&wrap, "#!/bin/sh\nexec \"$@\"\n").unwrap();
        std::fs::set_permissions(&wrap, std::fs::Permissions::from_mode(0o755)).unwrap();
        let prefix = wrap.to_string_lossy().into_owned();
        let p = plan(Os::Linux, Some(&prefix), &bin, &args(&["ok"])).unwrap();
        let refs: Vec<&str> = p.args.iter().map(String::as_str).collect();
        assert_eq!(
            crate::cli::run_bin(Path::new(&p.program), &refs)
                .unwrap()
                .trim(),
            "fine"
        );
        std::fs::remove_dir_all(&dir).unwrap();
    }
}
