//! WSL2 on Windows (AD-10, D-12): read `wsl.exe -l -v`, pick the distro the
//! daemon lives in, and decide when WSL2 is missing.

use crate::target::{Cmd, Runner, WSL_EXE};

/// `wsl.exe` writes UTF-16LE to a pipe (with or without a BOM); newer builds
/// honour `WSL_UTF8=1`. Decode either.
pub fn decode_output(bytes: &[u8]) -> String {
    let zeros = bytes.iter().filter(|b| **b == 0).count();
    let bom = bytes.starts_with(&[0xFF, 0xFE]);
    if !bom && zeros == 0 {
        return String::from_utf8_lossy(bytes).into_owned();
    }
    let body = bytes.strip_prefix(&[0xFF, 0xFE]).unwrap_or(bytes);
    if body.len().is_multiple_of(2) && body.iter().step_by(2).all(|b| *b != 0 || body.len() < 2) {
        let units: Vec<u16> = body.chunks_exact(2).map(|c| u16::from_le_bytes([c[0], c[1]])).collect();
        let s = String::from_utf16_lossy(&units);
        if !s.contains('\0') {
            return s;
        }
    }
    // Mangled on the way (a line reader split the UTF-16 stream): drop the
    // NULs — distro names are ASCII.
    String::from_utf8_lossy(&body.iter().copied().filter(|b| *b != 0).collect::<Vec<u8>>()).into_owned()
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Distro {
    pub name: String,
    pub running: bool,
    pub version: u8,
    pub default: bool,
}

/// Distros that are someone's plumbing, not a place for the daemon.
pub fn is_service_distro(name: &str) -> bool {
    let n = name.to_ascii_lowercase();
    n.starts_with("docker-desktop") || n.starts_with("rancher-desktop") || n.starts_with("podman-machine")
}

/// Rows of `wsl.exe -l -v`:
///
/// ```text
///   NAME            STATE           VERSION
/// * Ubuntu          Running         2
///   docker-desktop  Stopped         2
/// ```
pub fn parse_list_verbose(text: &str) -> Vec<Distro> {
    let mut out = Vec::new();
    for line in text.lines() {
        let line = line.trim_matches(|c: char| c == '\u{feff}' || c == '\0' || c.is_whitespace());
        if line.is_empty() {
            continue;
        }
        let (default, rest) = match line.strip_prefix('*') {
            Some(r) => (true, r.trim_start()),
            None => (false, line),
        };
        let cols: Vec<&str> = rest.split_whitespace().collect();
        if cols.len() < 3 {
            continue;
        }
        let Ok(version) = cols[cols.len() - 1].parse::<u8>() else { continue };
        let state = cols[cols.len() - 2];
        let name = cols[..cols.len() - 2].join(" ");
        if name.eq_ignore_ascii_case("NAME") {
            continue;
        }
        out.push(Distro { name, running: state.eq_ignore_ascii_case("Running"), version, default });
    }
    out
}

/// WSL2 distributions the daemon can live in, default first.
pub fn usable(distros: &[Distro]) -> Vec<String> {
    let mut v: Vec<&Distro> = distros.iter().filter(|d| d.version == 2 && !is_service_distro(&d.name)).collect();
    v.sort_by_key(|d| !d.default);
    v.into_iter().map(|d| d.name.clone()).collect()
}

/// `wsl.exe -l -v`.
pub fn list_cmd() -> Cmd {
    Cmd::new(WSL_EXE, &["-l", "-v"])
}

/// The outcome of looking for WSL2.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum WslLookup {
    /// `wsl.exe` is absent, failed, or lists no usable WSL2 distro.
    Missing,
    Found(Vec<String>),
}

/// List usable distros through `runner`. The runner returns text; a real
/// runner on Windows sets `WSL_UTF8=1`, and `decode_output` copes otherwise.
pub fn lookup(runner: &dyn Runner) -> WslLookup {
    let out = runner.run(&list_cmd());
    if !out.ok() {
        return WslLookup::Missing;
    }
    let names = usable(&parse_list_verbose(&decode_output(out.stdout.as_bytes())));
    if names.is_empty() {
        WslLookup::Missing
    } else {
        WslLookup::Found(names)
    }
}

/// Which distro to use (D-12).
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum DistroPick {
    Use(String),
    Ask(Vec<String>),
}

/// - a saved choice that still exists wins;
/// - else the one distro that has the daemon;
/// - several with the daemon → ask among them;
/// - none with it → the only usable distro (the first-run screen follows),
///   or ask among all of them.
pub fn choose(saved: Option<&str>, usable: &[String], with_daemon: &[String]) -> DistroPick {
    if let Some(s) = saved {
        if usable.iter().any(|u| u == s) {
            return DistroPick::Use(s.to_string());
        }
    }
    match with_daemon.len() {
        1 => DistroPick::Use(with_daemon[0].clone()),
        n if n > 1 => DistroPick::Ask(with_daemon.to_vec()),
        _ if usable.len() == 1 => DistroPick::Use(usable[0].clone()),
        _ => DistroPick::Ask(usable.to_vec()),
    }
}
