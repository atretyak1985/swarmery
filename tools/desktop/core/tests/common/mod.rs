#![allow(dead_code)]
//! Fakes for the two seams of the core: the command runner and HTTP.

use std::collections::VecDeque;
use std::sync::Mutex;
use std::time::Duration;
use swarmery_desktop_core::http::Http;
use swarmery_desktop_core::target::{Cmd, RunOutput, Runner};

/// Answers commands by matching a substring of the joined command line; every
/// call is recorded.
#[derive(Default)]
pub struct FakeRunner {
    pub rules: Mutex<Vec<(String, RunOutput)>>,
    pub calls: Mutex<Vec<Cmd>>,
}

impl FakeRunner {
    pub fn on(self, needle: &str, code: i32, stdout: &str, stderr: &str) -> Self {
        self.rules.lock().unwrap().push((
            needle.to_string(),
            RunOutput { code: Some(code), stdout: stdout.into(), stderr: stderr.into() },
        ));
        self
    }

    pub fn lines(&self) -> Vec<String> {
        self.calls.lock().unwrap().iter().map(line).collect()
    }
}

pub fn line(cmd: &Cmd) -> String {
    let mut s = cmd.program.clone();
    for a in &cmd.args {
        s.push(' ');
        s.push_str(a);
    }
    s
}

impl Runner for FakeRunner {
    fn run(&self, cmd: &Cmd) -> RunOutput {
        self.calls.lock().unwrap().push(cmd.clone());
        let l = line(cmd);
        for (needle, out) in self.rules.lock().unwrap().iter() {
            if l.contains(needle.as_str()) {
                return out.clone();
            }
        }
        RunOutput { code: Some(127), stdout: String::new(), stderr: format!("no fake for {l}") }
    }
}

type Answer = Result<(u16, String), String>;

/// Answers GETs from a queue per URL suffix; the last answer repeats.
#[derive(Default)]
pub struct FakeHttp {
    pub answers: Mutex<Vec<(String, VecDeque<Answer>)>>,
    pub urls: Mutex<Vec<String>>,
}

impl FakeHttp {
    pub fn on(self, suffix: &str, answer: Result<(u16, &str), &str>) -> Self {
        let a = answer.map(|(c, b)| (c, b.to_string())).map_err(|e| e.to_string());
        {
            let mut all = self.answers.lock().unwrap();
            if let Some((_, q)) = all.iter_mut().find(|(s, _)| s == suffix) {
                q.push_back(a);
            } else {
                all.push((suffix.to_string(), VecDeque::from([a])));
            }
        }
        self
    }
}

impl Http for FakeHttp {
    fn get(&self, url: &str, _timeout: Duration) -> Result<(u16, String), String> {
        self.urls.lock().unwrap().push(url.to_string());
        let mut all = self.answers.lock().unwrap();
        for (suffix, q) in all.iter_mut() {
            if url.ends_with(suffix.as_str()) {
                return if q.len() > 1 { q.pop_front().unwrap() } else { q.front().cloned().unwrap() };
            }
        }
        Err("connection refused".into())
    }
}
