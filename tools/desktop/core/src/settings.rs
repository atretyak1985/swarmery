//! The settings file (contracts/settings-file.md): `<config dir>/settings.json`.
//! Never holds a ticket, a session, the link token, a URL or the port.

use serde::{Deserialize, Serialize};
use std::path::Path;

pub const SCHEMA: u32 = 1;
pub const FILE_NAME: &str = "settings.json";

#[derive(Debug, Clone, PartialEq, Eq, Default, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Settings {
    #[serde(default = "schema_default")]
    pub schema: u32,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub locale: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub wsl_distro: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub last_update_check: Option<String>,
}

fn schema_default() -> u32 {
    SCHEMA
}

impl Settings {
    /// Read; a missing, unreadable or newer-schema file gives the defaults.
    /// An invalid `locale` is dropped.
    pub fn load(path: &Path) -> Settings {
        let Ok(bytes) = std::fs::read(path) else { return Settings::fresh() };
        let Ok(mut s) = serde_json::from_slice::<Settings>(&bytes) else { return Settings::fresh() };
        if s.schema > SCHEMA {
            return Settings::fresh();
        }
        if !s.locale.as_deref().is_some_and(crate::bridge::valid_locale) {
            s.locale = None;
        }
        s.schema = SCHEMA;
        s
    }

    pub fn fresh() -> Settings {
        Settings { schema: SCHEMA, ..Default::default() }
    }

    /// Atomic write: a temp file in the same directory, then a rename.
    pub fn save(&self, path: &Path) -> std::io::Result<()> {
        let dir = path.parent().unwrap_or_else(|| Path::new("."));
        std::fs::create_dir_all(dir)?;
        let mut out = self.clone();
        out.schema = SCHEMA;
        let body = serde_json::to_vec_pretty(&out).map_err(std::io::Error::other)?;
        let tmp = dir.join(format!(".{FILE_NAME}.{}.tmp", std::process::id()));
        std::fs::write(&tmp, body)?;
        std::fs::rename(&tmp, path).inspect_err(|_| {
            let _ = std::fs::remove_file(&tmp);
        })
    }
}
