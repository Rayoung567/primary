//! System tray icon: quick connect / disconnect, the traffic mode, and a way
//! back to the window. The menu follows the language of the window.

use std::sync::Mutex;

use tauri::menu::{CheckMenuItem, Menu, MenuItem, PredefinedMenuItem};
use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
use tauri::{AppHandle, Emitter, Manager, Wry};

use crate::ops::{self, Status};
use crate::settings::{MODE_SYSTEM, MODE_TUN};

pub const TRAY_ID: &str = "main";
/// Event the window listens to: something changed behind its back.
pub const EVENT_CHANGED: &str = "primary://changed";
/// Event carrying an error message from an action started in the tray.
pub const EVENT_ERROR: &str = "primary://error";
/// Sent when the core died on its own; the payload says whether the system
/// proxy was put back.
pub const EVENT_CORE_EXITED: &str = "primary://core-exited";

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Lang {
    Zh,
    En,
}

impl Lang {
    pub fn parse(s: &str) -> Lang {
        if s.to_ascii_lowercase().starts_with("en") {
            Lang::En
        } else {
            Lang::Zh
        }
    }
}

pub struct Labels {
    pub connected: &'static str,
    pub disconnected: &'static str,
    pub connect: &'static str,
    pub disconnect: &'static str,
    pub system_proxy: &'static str,
    pub tun: &'static str,
    pub show: &'static str,
    pub quit: &'static str,
}

pub fn labels(lang: Lang) -> Labels {
    match lang {
        Lang::Zh => Labels {
            connected: "已连接",
            disconnected: "未连接",
            connect: "连接",
            disconnect: "断开",
            system_proxy: "系统代理",
            tun: "TUN 模式",
            show: "打开主窗口",
            quit: "退出",
        },
        Lang::En => Labels {
            connected: "Connected",
            disconnected: "Disconnected",
            connect: "Connect",
            disconnect: "Disconnect",
            system_proxy: "System proxy",
            tun: "TUN mode",
            show: "Open window",
            quit: "Quit",
        },
    }
}

/// Text for the (disabled) first menu line and the tooltip.
pub fn status_line(l: &Labels, st: &Status) -> String {
    if !st.running {
        return l.disconnected.to_string();
    }
    match st
        .current
        .as_deref()
        .filter(|c| !c.is_empty() && *c != "auto")
    {
        Some(node) => format!("{} · {}", l.connected, node),
        None => l.connected.to_string(),
    }
}

struct Items {
    status: MenuItem<Wry>,
    connect: MenuItem<Wry>,
    disconnect: MenuItem<Wry>,
    system_proxy: CheckMenuItem<Wry>,
    tun: CheckMenuItem<Wry>,
    show: MenuItem<Wry>,
    quit: MenuItem<Wry>,
}

pub struct TrayState {
    lang: Mutex<Lang>,
    last: Mutex<Status>,
    items: Mutex<Option<Items>>,
}

impl Default for TrayState {
    fn default() -> Self {
        TrayState {
            lang: Mutex::new(Lang::Zh),
            last: Mutex::new(Status::default()),
            items: Mutex::new(None),
        }
    }
}

pub fn show_window(app: &AppHandle) {
    if let Some(w) = app.get_webview_window("main") {
        let _ = w.show();
        let _ = w.unminimize();
        let _ = w.set_focus();
    }
}

/// Runs a tray action off the UI thread and reports the outcome to the window.
fn spawn_action<F>(app: &AppHandle, f: F)
where
    F: FnOnce() -> Result<(), String> + Send + 'static,
{
    let app = app.clone();
    std::thread::spawn(move || {
        if let Err(e) = f() {
            show_window(&app);
            let _ = app.emit(EVENT_ERROR, e);
        }
        sync(&app);
        let _ = app.emit(EVENT_CHANGED, ());
    });
}

fn on_menu(app: &AppHandle, id: &str) {
    match id {
        "show" => show_window(app),
        "quit" => app.exit(0),
        "connect" => spawn_action(app, ops::connect),
        "disconnect" => spawn_action(app, ops::disconnect),
        "system_proxy" | "tun" => {
            let target = if id == "tun" { MODE_TUN } else { MODE_SYSTEM };
            let st = app
                .state::<TrayState>()
                .last
                .lock()
                .map(|s| s.clone())
                .unwrap_or_default();
            // Clicking the active mode turns it off; anything else switches to it.
            let mode = if st.mode() == target {
                crate::settings::MODE_PROXY
            } else {
                target
            };
            spawn_action(app, move || ops::set_mode(mode));
        }
        _ => {}
    }
}

pub fn create(app: &AppHandle) -> tauri::Result<()> {
    let l = labels(Lang::Zh);
    let status = MenuItem::with_id(app, "status", l.disconnected, false, None::<&str>)?;
    let connect = MenuItem::with_id(app, "connect", l.connect, true, None::<&str>)?;
    let disconnect = MenuItem::with_id(app, "disconnect", l.disconnect, false, None::<&str>)?;
    let system_proxy = CheckMenuItem::with_id(
        app,
        "system_proxy",
        l.system_proxy,
        true,
        false,
        None::<&str>,
    )?;
    let tun = CheckMenuItem::with_id(app, "tun", l.tun, true, false, None::<&str>)?;
    let show = MenuItem::with_id(app, "show", l.show, true, None::<&str>)?;
    let quit = MenuItem::with_id(app, "quit", l.quit, true, None::<&str>)?;
    let sep1 = PredefinedMenuItem::separator(app)?;
    let sep2 = PredefinedMenuItem::separator(app)?;
    let sep3 = PredefinedMenuItem::separator(app)?;
    let menu = Menu::with_items(
        app,
        &[
            &status,
            &sep1,
            &connect,
            &disconnect,
            &sep2,
            &system_proxy,
            &tun,
            &sep3,
            &show,
            &quit,
        ],
    )?;

    let mut builder = TrayIconBuilder::with_id(TRAY_ID)
        .menu(&menu)
        .show_menu_on_left_click(false)
        .tooltip("primary")
        .on_menu_event(|app, event| on_menu(app, event.id.as_ref()))
        .on_tray_icon_event(|tray, event| {
            if let TrayIconEvent::Click {
                button: MouseButton::Left,
                button_state: MouseButtonState::Up,
                ..
            } = event
            {
                show_window(tray.app_handle());
            }
        });
    if let Some(icon) = app.default_window_icon() {
        builder = builder.icon(icon.clone());
    }
    builder.build(app)?;

    *app.state::<TrayState>().items.lock().unwrap() = Some(Items {
        status,
        connect,
        disconnect,
        system_proxy,
        tun,
        show,
        quit,
    });
    Ok(())
}

fn apply(app: &AppHandle, st: &Status) {
    let state = app.state::<TrayState>();
    let lang = *state.lang.lock().unwrap();
    let l = labels(lang);
    let line = status_line(&l, st);
    if let Some(items) = state.items.lock().unwrap().as_ref() {
        let _ = items.status.set_text(&line);
        let _ = items.connect.set_text(l.connect);
        let _ = items.connect.set_enabled(!st.running);
        let _ = items.disconnect.set_text(l.disconnect);
        let _ = items.disconnect.set_enabled(st.running);
        let _ = items.system_proxy.set_text(l.system_proxy);
        let _ = items.system_proxy.set_checked(st.mode() == MODE_SYSTEM);
        let _ = items.tun.set_text(l.tun);
        let _ = items.tun.set_checked(st.mode() == MODE_TUN);
        let _ = items.show.set_text(l.show);
        let _ = items.quit.set_text(l.quit);
    }
    if let Some(tray) = app.tray_by_id(TRAY_ID) {
        let _ = tray.set_tooltip(Some(format!("primary — {line}")));
    }
    *state.last.lock().unwrap() = st.clone();
}

/// Reads the current state from the CLI and updates the tray to match. When
/// the core is not running the saved mode is shown instead.
pub fn sync(app: &AppHandle) {
    if let Ok(mut st) = ops::status() {
        if let Some(exit) = ops::take_new_exit(&st) {
            show_window(app);
            let _ = app.emit(EVENT_CORE_EXITED, exit);
            let _ = app.emit(EVENT_CHANGED, ());
        }
        if !st.running {
            if let Ok(s) = ops::load_settings() {
                st.tun = s.mode == MODE_TUN;
                st.system_proxy = s.mode == MODE_SYSTEM;
            }
        }
        apply(app, &st);
    }
}

pub fn set_language(app: &AppHandle, lang: Lang) {
    *app.state::<TrayState>().lang.lock().unwrap() = lang;
    let st = app.state::<TrayState>().last.lock().unwrap().clone();
    apply(app, &st);
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn language_detection() {
        assert_eq!(Lang::parse("en"), Lang::En);
        assert_eq!(Lang::parse("en-US"), Lang::En);
        assert_eq!(Lang::parse("zh"), Lang::Zh);
        assert_eq!(Lang::parse("zh-CN"), Lang::Zh);
        assert_eq!(Lang::parse(""), Lang::Zh);
    }

    #[test]
    fn status_line_shows_the_node_when_connected() {
        let zh = labels(Lang::Zh);
        let mut st = Status::default();
        assert_eq!(status_line(&zh, &st), "未连接");
        st.running = true;
        assert_eq!(status_line(&zh, &st), "已连接");
        st.current = Some("Tokyo".into());
        assert_eq!(status_line(&zh, &st), "已连接 · Tokyo");
        st.current = Some("auto".into());
        assert_eq!(status_line(&zh, &st), "已连接");
        st.current = Some("Tokyo".into());
        assert_eq!(status_line(&labels(Lang::En), &st), "Connected · Tokyo");
    }
}
