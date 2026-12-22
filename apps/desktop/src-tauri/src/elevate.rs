//! Running the `primary` CLI with administrator rights. Only TUN needs this:
//! creating a network device is a privileged operation, and the app itself
//! never runs elevated. The operating system asks the user for permission each
//! time (polkit on Linux, the system dialog on macOS, UAC on Windows).

use std::path::Path;

/// Shown when the user dismisses or refuses the permission dialog. The front
/// end recognises this text.
pub const DENIED: &str = "administrator permission was not granted";

/// Exit code of the Windows wrapper script when UAC was refused
/// (`ERROR_CANCELLED`). Used instead of the error text, which is localised.
pub const WIN_DENIED_CODE: i32 = 1223;

/// Exit code of the wrapper script when the elevated process did not finish
/// within [`WIN_WAIT_MS`] (`ERROR_TIMEOUT`).
pub const WIN_TIMEOUT_CODE: i32 = 1460;

/// How long the Windows wrapper waits for the elevated process itself. The
/// UAC dialog is not part of this: `Start-Process` returns only after it was
/// answered.
pub const WIN_WAIT_MS: u32 = 180_000;

/// PowerShell run by `powershell.exe -Command` on Windows. It deliberately
/// avoids `Start-Process -Wait`: Windows PowerShell 5.1 then also waits for
/// every descendant of the elevated process, and `primary start --tun` leaves
/// sing-box (and the watcher) running as descendants, so it would never
/// return. Waiting on the process handle returns as soon as that one process
/// exits. No double quotes here: the script travels on a command line.
const WIN_SCRIPT: &str = "$ErrorActionPreference = 'Stop'; \
try { $p = Start-Process -FilePath @PROGRAM@ -ArgumentList @ARGS@ -Verb RunAs -WindowStyle Hidden -PassThru } \
catch { $e = $_.Exception; \
while ($e) { if (($e -is [System.ComponentModel.Win32Exception]) -and ($e.NativeErrorCode -eq @DENIED@)) { exit @DENIED@ }; $e = $e.InnerException }; \
[Console]::Error.WriteLine('error: ' + $_.Exception.Message); exit 1 }; \
$null = $p.Handle; \
if (-not $p.WaitForExit(@WAIT@)) { [Console]::Error.WriteLine('error: the elevated process did not finish in time'); exit @TIMEOUT@ }; \
exit $p.ExitCode";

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
    let prog = program.to_string_lossy().into_owned();
    if os != Os::Windows && !prog.starts_with('/') {
        return Err(format!("cannot elevate {prog}: the path is not absolute"));
    }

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
            let script = WIN_SCRIPT
                .replace("@PROGRAM@", &ps_quote(&prog))
                .replace("@ARGS@", &ps_quote(&arg_list))
                .replace("@DENIED@", &WIN_DENIED_CODE.to_string())
                .replace("@WAIT@", &WIN_WAIT_MS.to_string())
                .replace("@TIMEOUT@", &WIN_TIMEOUT_CODE.to_string());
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
            code == Some(WIN_DENIED_CODE)
                || lower.contains("canceled by the user")
                || lower.contains("cancelled by the user")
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
    fn windows_script_does_not_wait_for_descendants() {
        let p = plan(Os::Windows, None, &abs(), &args(&["start", "--tun"])).unwrap();
        let script = p.args.last().unwrap();
        assert!(!script.contains("-Wait"), "-Wait blocks on sing-box");
        assert!(script.contains("-PassThru"));
        assert!(script.contains("$p.WaitForExit(180000)"));
        assert!(
            !WIN_SCRIPT.contains('"'),
            "double quotes break the command line"
        );
        assert!(!script.contains('@'), "unfilled placeholder: {script}");
        assert!(script.contains("exit 1223"));
        assert!(script.contains("exit 1460"));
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
        assert!(is_denied(Os::Windows, Some(WIN_DENIED_CODE), ""));
        assert!(!is_denied(Os::Windows, Some(WIN_TIMEOUT_CODE), ""));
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

    /// The regression: an elevated child that leaves a long-running
    /// descendant behind (like `primary start --tun` leaves sing-box) must not
    /// keep `run` waiting. GitHub's Windows runners are administrators with UAC
    /// off, so `-Verb RunAs` succeeds there without a dialog.
    #[cfg(windows)]
    #[test]
    fn run_returns_while_an_elevated_descendant_keeps_running() {
        let root = std::env::var("SystemRoot").unwrap_or_else(|_| r"C:\Windows".into());
        let ps = PathBuf::from(root).join(r"System32\WindowsPowerShell\v1.0\powershell.exe");
        let started = std::time::Instant::now();
        let err = run(
            &ps,
            &args(&[
                "-NoProfile",
                "-Command",
                "Start-Process ping -ArgumentList '-n 40 127.0.0.1' -WindowStyle Hidden; exit 3",
            ]),
        )
        .unwrap_err();
        assert!(
            started.elapsed() < std::time::Duration::from_secs(25),
            "run waited for the descendant: {:?}",
            started.elapsed()
        );
        assert_eq!(err, "primary exited with status 3");
    }
}
