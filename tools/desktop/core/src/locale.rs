//! The shell's own strings in English and Ukrainian (FR-19, D-10). Before the
//! dashboard first reports its language the system language decides (`uk` for
//! Ukrainian, else `en`); afterwards the dashboard's choice, kept in settings.

use serde::Serialize;
use std::collections::BTreeMap;
use std::sync::OnceLock;

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum Locale {
    En,
    Uk,
}

impl Locale {
    pub fn code(self) -> &'static str {
        match self {
            Locale::En => "en",
            Locale::Uk => "uk",
        }
    }

    pub fn from_code(code: &str) -> Option<Locale> {
        match code {
            "en" => Some(Locale::En),
            "uk" => Some(Locale::Uk),
            _ => None,
        }
    }
}

/// A system locale tag (`uk-UA`, `uk_UA.UTF-8`, `en-US`) → `uk` or `en`.
pub fn from_system(tag: Option<&str>) -> Locale {
    match tag {
        Some(t) if t.to_ascii_lowercase().starts_with("uk") => Locale::Uk,
        _ => Locale::En,
    }
}

/// Settings first, then the system language.
pub fn resolve(saved: Option<&str>, system: Option<&str>) -> Locale {
    saved.and_then(Locale::from_code).unwrap_or_else(|| from_system(system))
}

pub const EN_JSON: &str = include_str!("../../strings/en.json");
pub const UK_JSON: &str = include_str!("../../strings/uk.json");

fn table(locale: Locale) -> &'static BTreeMap<String, String> {
    static EN: OnceLock<BTreeMap<String, String>> = OnceLock::new();
    static UK: OnceLock<BTreeMap<String, String>> = OnceLock::new();
    let (cell, src) = match locale {
        Locale::En => (&EN, EN_JSON),
        Locale::Uk => (&UK, UK_JSON),
    };
    cell.get_or_init(|| serde_json::from_str(src).expect("strings/*.json is a flat string map"))
}

/// The string for `key`; English when the Ukrainian one is missing; the key
/// itself when neither has it.
pub fn t(locale: Locale, key: &str) -> String {
    table(locale)
        .get(key)
        .or_else(|| table(Locale::En).get(key))
        .cloned()
        .unwrap_or_else(|| key.to_string())
}

/// `t` with `{name}` placeholders filled.
pub fn tf(locale: Locale, key: &str, args: &[(&str, &str)]) -> String {
    let mut s = t(locale, key);
    for (k, v) in args {
        s = s.replace(&format!("{{{k}}}"), v);
    }
    s
}

/// Every string of one locale, for the bundled `ui/` screens.
pub fn all(locale: Locale) -> &'static BTreeMap<String, String> {
    table(locale)
}
