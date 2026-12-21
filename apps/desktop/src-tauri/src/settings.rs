//! Preferences (`primary settings --json`) and what they mean for connecting.
//! The values live in the Go core's data directory so the CLI and the app see
//! the same ones.

use serde::{Deserialize, Serialize};

pub const MODE_PROXY: &str = "proxy";
pub const MODE_SYSTEM: &str = "system";
pub const MODE_TUN: &str = "tun";

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct Settings {
    pub mode: String,
    pub auto_update_hours: u32,
    pub close_to_tray: bool,
    /// Data directory, passed explicitly to elevated runs where `$HOME` differs.
    #[serde(default)]
    pub home: String,
}

pub fn valid_mode(mode: &str) -> bool {
    matches!(mode, MODE_PROXY | MODE_SYSTEM | MODE_TUN)
}

pub fn parse(json: &str) -> Result<Settings, String> {
    serde_json::from_str(json).map_err(|e| format!("unreadable settings: {e}"))
}

/// Flags that make `primary start` capture traffic the way `mode` says.
pub fn start_flags(mode: &str) -> &'static [&'static str] {
    match mode {
        MODE_SYSTEM => &["--system-proxy"],
        MODE_TUN => &["--tun"],
        _ => &[],
    }
}

/// How traffic is captured right now, from `primary status --json`.
pub fn mode_from_status(tun: bool, system_proxy: bool) -> &'static str {
    if tun {
        MODE_TUN
    } else if system_proxy {
        MODE_SYSTEM
    } else {
        MODE_PROXY
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_cli_output() {
        let s = parse(r#"{"mode":"tun","auto_update_hours":6,"close_to_tray":false,"home":"/h"}"#)
            .unwrap();
        assert_eq!(s.mode, MODE_TUN);
        assert_eq!(s.auto_update_hours, 6);
        assert!(!s.close_to_tray);
        assert_eq!(s.home, "/h");
        assert!(parse("nope").is_err());
    }

    #[test]
    fn mode_maps_to_start_flags() {
        assert!(start_flags(MODE_PROXY).is_empty());
        assert_eq!(start_flags(MODE_SYSTEM), ["--system-proxy"]);
        assert_eq!(start_flags(MODE_TUN), ["--tun"]);
        assert!(start_flags("bogus").is_empty());
    }

    #[test]
    fn status_to_mode() {
        assert_eq!(mode_from_status(true, false), MODE_TUN);
        assert_eq!(mode_from_status(false, true), MODE_SYSTEM);
        assert_eq!(mode_from_status(false, false), MODE_PROXY);
    }

    #[test]
    fn mode_validation() {
        assert!(valid_mode("system"));
        assert!(!valid_mode(""));
        assert!(!valid_mode("--tun"));
    }
}
