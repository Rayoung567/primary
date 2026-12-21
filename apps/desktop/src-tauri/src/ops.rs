//! What the app does with the CLI, shared by the window and the tray: connect
//! and disconnect with the saved traffic mode, switch the mode, and refresh
//! subscriptions on a schedule. Every function is a thin sequence of CLI
//! calls; the decisions are in small pure functions that are unit tested.

use std::path::PathBuf;
use std::sync::Mutex;

use serde::Deserialize;

use crate::settings::{self, Settings, MODE_SYSTEM, MODE_TUN};
use crate::{cli, elevate};

/// Serialises connect / disconnect / mode changes so that a tray click and a
/// button press (or a scheduled update restarting the core) cannot interleave.
static LOCK: Mutex<()> = Mutex::new(());

fn lock() -> std::sync::MutexGuard<'static, ()> {
    LOCK.lock().unwrap_or_else(|e| e.into_inner())
}

#[derive(Debug, Clone, Default, Deserialize)]
pub struct Status {
    #[serde(default)]
    pub running: bool,
    #[serde(default)]
    pub tun: bool,
    #[serde(default)]
    pub system_proxy: bool,
    #[serde(default)]
    pub profile: Option<String>,
    #[serde(default)]
    pub current: Option<String>,
}

impl Status {
    pub fn mode(&self) -> &'static str {
        settings::mode_from_status(self.tun, self.system_proxy)
    }
}

pub fn status() -> Result<Status, String> {
    let out = cli::run(&["status", "--json"])?;
    serde_json::from_str(&out).map_err(|e| format!("unreadable status: {e}"))
}

pub fn load_settings() -> Result<Settings, String> {
    settings::parse(&cli::run(&["settings", "--json"])?)
}

/// What changing the traffic mode of a running core takes.
#[derive(Debug, PartialEq, Eq)]
pub enum ModeChange {
    Nothing,
    /// TUN is on one side of the change: the core has to be started again.
    Restart,
    SystemProxyOn,
    SystemProxyOff,
}

pub fn plan_mode_change(running: bool, from: &str, to: &str) -> ModeChange {
    if !running || from == to {
        return ModeChange::Nothing;
    }
    if from == MODE_TUN || to == MODE_TUN {
        return ModeChange::Restart;
    }
    if to == MODE_SYSTEM {
        ModeChange::SystemProxyOn
    } else {
        ModeChange::SystemProxyOff
    }
}

fn to_strings(args: &[&str]) -> Vec<String> {
    args.iter().map(|s| s.to_string()).collect()
}

/// Arguments of `primary start` for a mode.
pub fn start_args(mode: &str) -> Vec<String> {
    let mut a = vec!["start"];
    a.extend_from_slice(settings::start_flags(mode));
    to_strings(&a)
}

/// Elevated runs get the data directory explicitly: the elevated process has
/// a different home directory and would otherwise use its own.
fn with_home(home: &str, args: Vec<String>) -> Vec<String> {
    let mut v = vec!["--home".to_string(), home.to_string()];
    v.extend(args);
    v
}

fn run(args: &[String]) -> Result<String, String> {
    let refs: Vec<&str> = args.iter().map(String::as_str).collect();
    cli::run(&refs)
}

fn run_elevated(home: &str, args: Vec<String>) -> Result<String, String> {
    if home.is_empty() {
        return Err("the data directory is unknown".into());
    }
    let bin: PathBuf = std::fs::canonicalize(cli::sidecar()).unwrap_or_else(|_| cli::sidecar());
    elevate::run(&bin, &with_home(home, args))
}

fn start_locked(settings: &Settings) -> Result<(), String> {
    let args = start_args(&settings.mode);
    if settings.mode == MODE_TUN {
        run_elevated(&settings.home, args)?;
        // Windows cannot hand back the output of the elevated process.
        if !status()?.running {
            return Err("TUN mode did not start; see the log for details".into());
        }
    } else {
        run(&args)?;
    }
    Ok(())
}

fn stop_locked(st: &Status, home: &str) -> Result<(), String> {
    if st.running && st.tun {
        run_elevated(home, to_strings(&["stop"]))?;
    } else {
        // Also puts the system proxy back if a crash left it behind.
        cli::run(&["stop"])?;
    }
    Ok(())
}

/// Starts the core the way the saved settings say.
pub fn connect() -> Result<(), String> {
    let _g = lock();
    let s = load_settings()?;
    start_locked(&s)
}

/// Stops the core; asks for permission again when it is running with TUN.
pub fn disconnect() -> Result<(), String> {
    let _g = lock();
    let st = status()?;
    stop_locked(&st, &load_settings()?.home)
}

/// Stops (if running) and starts again with the saved settings, so a changed
/// profile or mode takes effect.
pub fn restart() -> Result<(), String> {
    let _g = lock();
    restart_locked()
}

fn restart_locked() -> Result<(), String> {
    let st = status()?;
    if !st.running {
        return Ok(());
    }
    let s = load_settings()?;
    stop_locked(&st, &s.home)?;
    start_locked(&s)
}

/// Saves the traffic mode and applies it to a running core.
pub fn set_mode(mode: &str) -> Result<(), String> {
    if !settings::valid_mode(mode) {
        return Err(format!("unknown mode {mode:?}"));
    }
    let _g = lock();
    let before = status()?;
    cli::run(&["settings", "--mode", mode])?;
    let result = match plan_mode_change(before.running, before.mode(), mode) {
        ModeChange::Nothing => Ok(()),
        ModeChange::SystemProxyOn => cli::run(&["sysproxy", "on"]).map(|_| ()),
        ModeChange::SystemProxyOff => cli::run(&["sysproxy", "off"]).map(|_| ()),
        ModeChange::Restart => restart_locked(),
    };
    if result.is_err() {
        // Keep the saved mode in line with what is actually active, and bring
        // back a connection that the failed switch interrupted. Going back to a
        // mode without TUN never needs permission.
        let _ = cli::run(&["settings", "--mode", before.mode()]);
        if before.running && before.mode() != MODE_TUN && status().is_ok_and(|s| !s.running) {
            if let Ok(s) = load_settings() {
                let _ = start_locked(&s);
            }
        }
    }
    result
}

pub fn set_settings(
    auto_update_hours: Option<u32>,
    close_to_tray: Option<bool>,
) -> Result<(), String> {
    let mut args = vec!["settings".to_string()];
    if let Some(h) = auto_update_hours {
        args.push("--auto-update-hours".into());
        args.push(h.to_string());
    }
    if let Some(c) = close_to_tray {
        args.push(format!("--close-to-tray={c}"));
    }
    run(&args).map(|_| ())
}

#[derive(Debug, Deserialize)]
struct UpdateRow {
    name: String,
    #[serde(default)]
    changed: bool,
}

/// Names of the profiles a scheduled update actually changed.
pub fn parse_update_rows(json: &str) -> Result<Vec<String>, String> {
    let rows: Vec<UpdateRow> =
        serde_json::from_str(json).map_err(|e| format!("unreadable update result: {e}"))?;
    Ok(rows
        .into_iter()
        .filter(|r| r.changed)
        .map(|r| r.name)
        .collect())
}

/// One scheduled-update pass. Returns true when something changed. A running
/// core is restarted to pick the new nodes up, except with TUN: that would
/// ask the user for permission in the background, so it waits for the next
/// connection.
pub fn scheduled_update() -> Result<bool, String> {
    let s = load_settings()?;
    if s.auto_update_hours == 0 {
        return Ok(false);
    }
    let age = format!("{}h", s.auto_update_hours);
    let changed = parse_update_rows(&cli::run(&["update", "--json", "--if-older", &age])?)?;
    if changed.is_empty() {
        return Ok(false);
    }
    let _g = lock();
    let st = status()?;
    if st.running
        && !st.tun
        && st
            .profile
            .as_deref()
            .is_some_and(|p| changed.iter().any(|c| c == p))
    {
        restart_locked()?;
    }
    Ok(true)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn mode_changes_on_a_running_core() {
        use ModeChange::*;
        assert_eq!(plan_mode_change(false, "proxy", "tun"), Nothing);
        assert_eq!(plan_mode_change(true, "tun", "tun"), Nothing);
        assert_eq!(plan_mode_change(true, "proxy", "system"), SystemProxyOn);
        assert_eq!(plan_mode_change(true, "system", "proxy"), SystemProxyOff);
        assert_eq!(plan_mode_change(true, "proxy", "tun"), Restart);
        assert_eq!(plan_mode_change(true, "system", "tun"), Restart);
        assert_eq!(plan_mode_change(true, "tun", "proxy"), Restart);
        assert_eq!(plan_mode_change(true, "tun", "system"), Restart);
    }

    #[test]
    fn start_arguments_follow_the_mode() {
        assert_eq!(start_args("proxy"), ["start"]);
        assert_eq!(start_args("system"), ["start", "--system-proxy"]);
        assert_eq!(start_args("tun"), ["start", "--tun"]);
    }

    #[test]
    fn elevated_runs_name_the_data_directory() {
        assert_eq!(
            with_home("/home/u/.config/primary", start_args("tun")),
            ["--home", "/home/u/.config/primary", "start", "--tun"]
        );
    }

    #[test]
    fn status_parsing_tolerates_missing_fields() {
        let st: Status = serde_json::from_str(
            r#"{"running":true,"tun":false,"system_proxy":true,"profile":"a","extra":1}"#,
        )
        .unwrap();
        assert!(st.running);
        assert_eq!(st.mode(), "system");
        let empty: Status = serde_json::from_str("{}").unwrap();
        assert!(!empty.running);
        assert_eq!(empty.mode(), "proxy");
    }

    #[test]
    fn update_rows_keep_changed_profiles() {
        let json = r#"[{"name":"a","changed":true,"skipped":false,"nodes":3},{"name":"b","changed":false,"skipped":true,"nodes":1,"error":"x"}]"#;
        assert_eq!(parse_update_rows(json).unwrap(), ["a"]);
        assert!(parse_update_rows("[]").unwrap().is_empty());
        assert!(parse_update_rows("oops").is_err());
    }
}
