mod cli;
mod elevate;
mod ops;
mod settings;
mod tray;

use std::time::Duration;

use tauri::{AppHandle, Emitter, Manager, RunEvent, WindowEvent};

use tauri::async_runtime::spawn_blocking;

async fn blocking<F>(f: F) -> Result<String, String>
where
    F: FnOnce() -> Result<String, String> + Send + 'static,
{
    spawn_blocking(f).await.map_err(|e| e.to_string())?
}

fn check_name(name: &str) -> Result<(), String> {
    if cli::valid_profile_name(name) {
        Ok(())
    } else {
        Err(format!(
            "invalid profile name {name:?} (letters, digits, '.', '_' and '-', max 64 characters)"
        ))
    }
}

#[tauri::command]
async fn list_profiles() -> Result<String, String> {
    blocking(|| cli::run(&["list", "--json"])).await
}

#[tauri::command]
async fn list_nodes(profile: String) -> Result<String, String> {
    check_name(&profile)?;
    blocking(move || cli::run(&["list", "--json", "--", &profile])).await
}

#[tauri::command]
async fn status() -> Result<String, String> {
    blocking(|| cli::run(&["status", "--json", "--repair"])).await
}

#[tauri::command]
async fn import_profile(name: String, url: String) -> Result<String, String> {
    check_name(&name)?;
    if !cli::valid_source_url(&url) {
        return Err("subscription URL must start with http:// or https://".into());
    }
    blocking(move || cli::run(&["import", "--", &name, &url])).await
}

#[tauri::command]
async fn update_profile(name: String) -> Result<String, String> {
    check_name(&name)?;
    blocking(move || cli::run(&["update", "--", &name])).await
}

#[tauri::command]
async fn use_profile(name: String) -> Result<String, String> {
    check_name(&name)?;
    blocking(move || cli::run(&["use", "--", &name])).await
}

#[tauri::command]
async fn remove_profile(name: String) -> Result<String, String> {
    check_name(&name)?;
    blocking(move || cli::run(&["remove", "--", &name])).await
}

#[tauri::command]
async fn select_node(profile: String, node: String) -> Result<String, String> {
    check_name(&profile)?;
    if node.is_empty() {
        return Err("node name is empty".into());
    }
    blocking(move || cli::run(&["select", "-p", &profile, "--", &node])).await
}

#[tauri::command]
async fn start_core(app: AppHandle) -> Result<String, String> {
    let r = blocking(|| ops::connect().map(|_| String::new())).await;
    tray::sync(&app);
    r
}

#[tauri::command]
async fn stop_core(app: AppHandle) -> Result<String, String> {
    let r = blocking(|| ops::disconnect().map(|_| String::new())).await;
    tray::sync(&app);
    r
}

#[tauri::command]
async fn restart_core(app: AppHandle) -> Result<String, String> {
    let r = blocking(|| ops::restart().map(|_| String::new())).await;
    tray::sync(&app);
    r
}

#[tauri::command]
async fn get_settings() -> Result<String, String> {
    blocking(|| cli::run(&["settings", "--json"])).await
}

#[tauri::command]
async fn set_mode(app: AppHandle, mode: String) -> Result<String, String> {
    let r = blocking(move || ops::set_mode(&mode).map(|_| String::new())).await;
    tray::sync(&app);
    r
}

#[tauri::command]
async fn set_preferences(
    auto_update_hours: Option<u32>,
    close_to_tray: Option<bool>,
) -> Result<String, String> {
    if auto_update_hours.is_some_and(|h| h > 24 * 30) {
        return Err("auto-update interval must be at most 720 hours".into());
    }
    blocking(move || ops::set_settings(auto_update_hours, close_to_tray).map(|_| String::new()))
        .await
}

#[tauri::command]
async fn core_info() -> Result<String, String> {
    blocking(|| cli::run(&["core", "info", "--json"])).await
}

#[tauri::command]
async fn core_install() -> Result<String, String> {
    blocking(|| cli::run(&["core", "install"])).await
}

#[tauri::command]
fn set_language(app: AppHandle, lang: String) {
    tray::set_language(&app, tray::Lang::parse(&lang));
}

#[tauri::command]
async fn logs(lines: u32) -> Result<String, String> {
    let n = lines.clamp(1, 2000).to_string();
    blocking(move || match cli::run(&["logs", "-n", &n]) {
        Err(e) if e.contains("no log yet") => Ok(String::new()),
        other => other,
    })
    .await
}

/// Keeps the tray in step with the core and refreshes subscriptions on the
/// schedule from the settings. Both loops live as long as the app.
fn start_background(app: AppHandle) {
    let a = app.clone();
    std::thread::spawn(move || loop {
        tray::sync(&a);
        std::thread::sleep(Duration::from_secs(3));
    });
    std::thread::spawn(move || {
        std::thread::sleep(Duration::from_secs(15));
        loop {
            if matches!(ops::scheduled_update(), Ok(true)) {
                let _ = app.emit(tray::EVENT_CHANGED, ());
            }
            std::thread::sleep(Duration::from_secs(60));
        }
    });
}

fn close_to_tray(app: &AppHandle) -> bool {
    app.tray_by_id(tray::TRAY_ID).is_some()
        && ops::load_settings()
            .map(|s| s.close_to_tray)
            .unwrap_or(true)
}

pub fn run() {
    let app = tauri::Builder::default()
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            tray::show_window(app)
        }))
        .manage(tray::TrayState::default())
        .invoke_handler(tauri::generate_handler![
            list_profiles,
            list_nodes,
            status,
            import_profile,
            update_profile,
            use_profile,
            remove_profile,
            select_node,
            start_core,
            stop_core,
            restart_core,
            logs,
            get_settings,
            set_mode,
            set_preferences,
            core_info,
            core_install,
            set_language,
        ])
        .setup(|app| {
            if let Err(e) = tray::create(app.handle()) {
                eprintln!("tray icon unavailable: {e}");
            }
            std::thread::spawn(ops::recover_on_launch);
            start_background(app.handle().clone());
            Ok(())
        })
        .on_window_event(|window, event| {
            if let WindowEvent::CloseRequested { api, .. } = event {
                if window.label() == "main" && close_to_tray(window.app_handle()) {
                    api.prevent_close();
                    let _ = window.hide();
                }
            }
        })
        .build(tauri::generate_context!())
        .expect("error while building the desktop app");

    app.run(|_app, event| {
        if let RunEvent::Exit = event {
            let _ = ops::disconnect();
        }
    });
}
