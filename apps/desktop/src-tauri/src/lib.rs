mod cli;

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
    blocking(|| cli::run(&["status", "--json"])).await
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
async fn start_core() -> Result<String, String> {
    blocking(|| cli::run(&["start"])).await
}

#[tauri::command]
async fn stop_core() -> Result<String, String> {
    blocking(|| cli::run(&["stop"])).await
}

#[tauri::command]
async fn restart_core() -> Result<String, String> {
    blocking(|| cli::run(&["restart"])).await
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

pub fn run() {
    tauri::Builder::default()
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
        ])
        .on_window_event(|window, event| {
            if let tauri::WindowEvent::Destroyed = event {
                if window.label() == "main" {
                    let _ = cli::run(&["stop"]);
                }
            }
        })
        .run(tauri::generate_context!())
        .expect("error while running the desktop app");
}
