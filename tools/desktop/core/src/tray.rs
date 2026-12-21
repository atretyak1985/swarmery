//! The tray badge (AD-9, data-model.md TrayState). `core` polls
//! `GET /api/needs-you` every 5 s; this module turns each answer into the
//! state and paints the icon — one code path for macOS and Windows.

use crate::http::{Http, DAEMON_TIMEOUT};
use serde::Serialize;
use std::time::Duration;

/// Poll period (FR-14: the badge follows the queue within 5 s).
pub const POLL_INTERVAL: Duration = Duration::from_secs(5);

/// Kinds that make the icon urgent (D-11).
pub const URGENT_KINDS: [&str; 2] = ["approval", "question"];

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum DaemonHealth {
    Up,
    Down,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct TrayState {
    pub count: usize,
    pub urgent: bool,
    pub daemon: DaemonHealth,
    pub update: Option<String>,
}

impl Default for TrayState {
    fn default() -> Self {
        TrayState { count: 0, urgent: false, daemon: DaemonHealth::Up, update: None }
    }
}

/// `items[].kind` of a `/api/needs-you` body; `None` when it is not that shape.
pub fn parse_needs_you(body: &str) -> Option<Vec<String>> {
    let v: serde_json::Value = serde_json::from_str(body).ok()?;
    let items = v.get("items")?.as_array()?;
    Some(
        items
            .iter()
            .map(|it| it.get("kind").and_then(|k| k.as_str()).unwrap_or("").to_string())
            .collect(),
    )
}

/// One poll: the kinds, or `None` when the daemon did not answer 200.
pub fn poll(origin: &str, http: &dyn Http) -> Option<Vec<String>> {
    match http.get(&format!("{origin}/api/needs-you"), DAEMON_TIMEOUT) {
        Ok((200, body)) => parse_needs_you(&body),
        _ => None,
    }
}

/// Folds poll results into the state: `down` only after two failed polls in a
/// row, the last good count kept meanwhile.
#[derive(Debug, Default)]
pub struct TrayTracker {
    failures: u32,
    state: TrayState,
}

impl TrayTracker {
    pub fn observe(&mut self, snapshot: Option<Vec<String>>) -> &TrayState {
        match snapshot {
            Some(kinds) => {
                self.failures = 0;
                self.state.count = kinds.len();
                self.state.urgent = kinds.iter().any(|k| URGENT_KINDS.contains(&k.as_str()));
                self.state.daemon = DaemonHealth::Up;
            }
            None => {
                self.failures = self.failures.saturating_add(1);
                if self.failures >= 2 {
                    self.state.daemon = DaemonHealth::Down;
                }
            }
        }
        &self.state
    }

    pub fn set_update(&mut self, latest: Option<String>) -> &TrayState {
        self.state.update = latest;
        &self.state
    }

    pub fn state(&self) -> &TrayState {
        &self.state
    }
}

/// The badge text: none for 0, `1`…`9`, then `9+`.
pub fn badge_text(count: usize) -> Option<String> {
    match count {
        0 => None,
        1..=9 => Some(count.to_string()),
        _ => Some("9+".into()),
    }
}

/// Which base the icon is painted on. `down` wins over everything.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum IconBase {
    Normal,
    Urgent,
    Down,
}

pub fn icon_base(state: &TrayState) -> IconBase {
    match (state.daemon, state.urgent) {
        (DaemonHealth::Down, _) => IconBase::Down,
        (_, true) => IconBase::Urgent,
        _ => IconBase::Normal,
    }
}

pub const NORMAL_RGB: [u8; 3] = [0x6d, 0x5d, 0xf5];
pub const URGENT_RGB: [u8; 3] = [0xf5, 0x9e, 0x0b];
pub const DOWN_RGB: [u8; 3] = [0x80, 0x80, 0x80];
pub const DIGIT_RGB: [u8; 3] = [0xff, 0xff, 0xff];

/// 3×5 glyphs for 0-9 and '+', rows top to bottom, bits left to right.
fn glyph(c: char) -> [u8; 5] {
    match c {
        '0' => [0b111, 0b101, 0b101, 0b101, 0b111],
        '1' => [0b010, 0b110, 0b010, 0b010, 0b111],
        '2' => [0b111, 0b001, 0b111, 0b100, 0b111],
        '3' => [0b111, 0b001, 0b111, 0b001, 0b111],
        '4' => [0b101, 0b101, 0b111, 0b001, 0b001],
        '5' => [0b111, 0b100, 0b111, 0b001, 0b111],
        '6' => [0b111, 0b100, 0b111, 0b101, 0b111],
        '7' => [0b111, 0b001, 0b010, 0b010, 0b010],
        '8' => [0b111, 0b101, 0b111, 0b101, 0b111],
        '9' => [0b111, 0b101, 0b111, 0b001, 0b111],
        '+' => [0b000, 0b010, 0b111, 0b010, 0b000],
        _ => [0; 5],
    }
}

/// Paint the tray icon: a filled disc in the base colour (a hollow ring when
/// the daemon is down), the badge number on top. RGBA, `size`×`size`.
pub fn render_icon(state: &TrayState, size: u32) -> Vec<u8> {
    let size = size.max(16);
    let mut px = vec![0u8; (size * size * 4) as usize];
    let base = icon_base(state);
    let rgb = match base {
        IconBase::Normal => NORMAL_RGB,
        IconBase::Urgent => URGENT_RGB,
        IconBase::Down => DOWN_RGB,
    };
    let c = (size as f32 - 1.0) / 2.0;
    let r = size as f32 / 2.0 - 0.5;
    let ring = size as f32 / 8.0;
    for y in 0..size {
        for x in 0..size {
            let d = ((x as f32 - c).powi(2) + (y as f32 - c).powi(2)).sqrt();
            let inside = d <= r && (base != IconBase::Down || d >= r - ring);
            if inside {
                let i = ((y * size + x) * 4) as usize;
                px[i..i + 3].copy_from_slice(&rgb);
                px[i + 3] = 0xff;
            }
        }
    }
    if base != IconBase::Down {
        if let Some(text) = badge_text(state.count) {
            draw_text(&mut px, size, &text);
        }
    }
    px
}

fn draw_text(px: &mut [u8], size: u32, text: &str) {
    let chars: Vec<char> = text.chars().collect();
    let n = chars.len() as u32;
    // Scale so the text fits in ~70% of the width and ~50% of the height.
    let scale = ((size * 7 / 10) / (n * 4 - 1)).min(size / 2 / 5).max(1);
    let w = (n * 4 - 1) * scale;
    let h = 5 * scale;
    let x0 = (size - w) / 2;
    let y0 = (size - h) / 2;
    for (ci, ch) in chars.iter().enumerate() {
        let g = glyph(*ch);
        for (row, bits) in g.iter().enumerate() {
            for col in 0..3u32 {
                if bits & (0b100 >> col) == 0 {
                    continue;
                }
                for dy in 0..scale {
                    for dx in 0..scale {
                        let x = x0 + (ci as u32 * 4 + col) * scale + dx;
                        let y = y0 + row as u32 * scale + dy;
                        if x < size && y < size {
                            let i = ((y * size + x) * 4) as usize;
                            px[i..i + 3].copy_from_slice(&DIGIT_RGB);
                            px[i + 3] = 0xff;
                        }
                    }
                }
            }
        }
    }
}
