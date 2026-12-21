//! Where the daemon lives and how its commands are run (data-model.md,
//! DaemonTarget). HTTP always goes to `origin()`; commands run either directly
//! (macOS) or through `wsl.exe -d <distro> --exec …` (Windows).

use std::path::{Path, PathBuf};

/// The default daemon port when `SWARMERY_PORT` is unset or invalid.
pub const DEFAULT_PORT: u16 = 7777;

/// `SWARMERY_PORT` → port; unset, empty, zero or garbage → 7777.
pub fn port_from_env(value: Option<&str>) -> u16 {
    value
        .and_then(|v| v.trim().parse::<u16>().ok())
        .filter(|p| *p != 0)
        .unwrap_or(DEFAULT_PORT)
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum TargetKind {
    /// The daemon runs on this machine (macOS).
    Local { home: PathBuf },
    /// The daemon runs inside a WSL2 distribution (Windows).
    Wsl { distro: String },
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct DaemonTarget {
    pub kind: TargetKind,
    pub port: u16,
}

/// A command line to run, with optional bytes on stdin.
#[derive(Clone, PartialEq, Eq)]
pub struct Cmd {
    pub program: String,
    pub args: Vec<String>,
    pub stdin: Option<Vec<u8>>,
}

impl std::fmt::Debug for Cmd {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.debug_struct("Cmd")
            .field("program", &self.program)
            .field("args", &self.args)
            .field("stdin_bytes", &self.stdin.as_ref().map(|b| b.len()))
            .finish()
    }
}

impl Cmd {
    pub fn new(program: impl Into<String>, args: &[&str]) -> Self {
        Cmd { program: program.into(), args: args.iter().map(|a| a.to_string()).collect(), stdin: None }
    }
}

/// The WSL launcher on Windows.
pub const WSL_EXE: &str = "wsl.exe";

/// Inside a distro, `$HOME/.swarmery/bin/swarmery` resolved by `sh`, with the
/// rest of the arguments passed through untouched ("$@").
fn wsl_sh(distro: &str, script: &str, args: &[&str]) -> Cmd {
    let mut all = vec!["-d", distro, "--exec", "sh", "-c", script, "sh"];
    all.extend_from_slice(args);
    Cmd::new(WSL_EXE, &all)
}

impl DaemonTarget {
    pub fn local(home: impl Into<PathBuf>, port: u16) -> Self {
        DaemonTarget { kind: TargetKind::Local { home: home.into() }, port }
    }

    pub fn wsl(distro: impl Into<String>, port: u16) -> Self {
        DaemonTarget { kind: TargetKind::Wsl { distro: distro.into() }, port }
    }

    /// Always `http://127.0.0.1:<port>`: the unlock ticket is bound to an IP
    /// literal (linksig.UnlockOrigin), never the name localhost.
    pub fn origin(&self) -> String {
        format!("http://127.0.0.1:{}", self.port)
    }

    /// The installed daemon binary on a local target.
    pub fn local_bin(home: &Path) -> PathBuf {
        home.join(".swarmery").join("bin").join("swarmery")
    }

    /// Run the installed daemon (`~/.swarmery/bin/swarmery`) with `args`.
    pub fn daemon_cmd(&self, args: &[&str]) -> Cmd {
        match &self.kind {
            TargetKind::Local { home } => Cmd::new(Self::local_bin(home).to_string_lossy(), args),
            TargetKind::Wsl { distro } => wsl_sh(distro, r#"exec "$HOME/.swarmery/bin/swarmery" "$@""#, args),
        }
    }

    /// `swarmery open --print --port <p>`: prints the unlock URL (AD-2).
    pub fn open_print_cmd(&self) -> Cmd {
        let port = self.port.to_string();
        self.daemon_cmd(&["open", "--print", "--port", &port])
    }

    /// On WSL, a command that exits 0 iff the daemon binary exists; a local
    /// target checks the path directly (`None`).
    pub fn installed_check_cmd(&self) -> Option<Cmd> {
        match &self.kind {
            TargetKind::Local { .. } => None,
            TargetKind::Wsl { distro } => Some(wsl_sh(distro, r#"test -x "$HOME/.swarmery/bin/swarmery""#, &[])),
        }
    }

    /// `scripts/install.sh` fed on stdin to `bash -s` (FR-10: never fetched).
    pub fn install_script_cmd(&self, script: &[u8]) -> Cmd {
        let mut cmd = match &self.kind {
            TargetKind::Local { .. } => Cmd::new("/bin/bash", &["-s"]),
            TargetKind::Wsl { distro } => Cmd::new(WSL_EXE, &["-d", distro, "--exec", "bash", "-s"]),
        };
        cmd.stdin = Some(script.to_vec());
        cmd
    }

    /// `~/.local/bin/swarmery install`: registers the service and copies the
    /// binary into `~/.swarmery/bin` (contracts/daemon-surface.md).
    pub fn service_install_cmd(&self) -> Cmd {
        match &self.kind {
            TargetKind::Local { home } => {
                Cmd::new(home.join(".local").join("bin").join("swarmery").to_string_lossy(), &["install"])
            }
            TargetKind::Wsl { distro } => wsl_sh(distro, r#"exec "$HOME/.local/bin/swarmery" install"#, &[]),
        }
    }

    /// WSL only: exits 0 iff PID 1 of the distro is systemd (the daemon's
    /// service runs under `systemd --user`).
    pub fn systemd_check_cmd(&self) -> Option<Cmd> {
        match &self.kind {
            TargetKind::Local { .. } => None,
            TargetKind::Wsl { distro } => {
                Some(wsl_sh(distro, r#"[ "$(cat /proc/1/comm 2>/dev/null)" = systemd ]"#, &[]))
            }
        }
    }

    /// WSL only: a child that keeps the distro (and the daemon in it) alive
    /// while the app runs (AD-10; WSL stops an idle distro after ~15 s).
    pub fn keepalive_cmd(&self) -> Option<Cmd> {
        match &self.kind {
            TargetKind::Local { .. } => None,
            TargetKind::Wsl { distro } => Some(Cmd::new(WSL_EXE, &["-d", distro, "--exec", "sleep", "infinity"])),
        }
    }
}

/// What a finished command returned. `Debug` never prints stdout: for
/// `open --print` it holds the unlock URL, which must not reach a log (AD-2).
#[derive(Clone, PartialEq, Eq, Default)]
pub struct RunOutput {
    /// `None` when the process could not be started or was killed by a signal.
    pub code: Option<i32>,
    pub stdout: String,
    pub stderr: String,
}

impl std::fmt::Debug for RunOutput {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.debug_struct("RunOutput")
            .field("code", &self.code)
            .field("stdout_bytes", &self.stdout.len())
            .field("stderr", &self.stderr)
            .finish()
    }
}

impl RunOutput {
    pub fn ok(&self) -> bool {
        self.code == Some(0)
    }
}

/// Runs commands. The real one spawns processes; tests substitute a fake.
pub trait Runner: Send + Sync {
    fn run(&self, cmd: &Cmd) -> RunOutput;

    /// Run and report every output line as it arrives (install progress).
    /// The default runs to completion and replays the lines.
    fn run_streaming(&self, cmd: &Cmd, on_line: &mut dyn FnMut(&str)) -> RunOutput {
        let out = self.run(cmd);
        for line in out.stdout.lines().chain(out.stderr.lines()) {
            on_line(line);
        }
        out
    }
}

/// Spawns real processes. On Windows no console window flashes up.
#[derive(Debug, Default, Clone, Copy)]
pub struct SystemRunner;

impl SystemRunner {
    fn command(cmd: &Cmd) -> std::process::Command {
        let mut c = std::process::Command::new(&cmd.program);
        c.args(&cmd.args);
        // wsl.exe writes UTF-16 to a pipe unless told otherwise.
        c.env("WSL_UTF8", "1");
        #[cfg(windows)]
        {
            use std::os::windows::process::CommandExt;
            const CREATE_NO_WINDOW: u32 = 0x0800_0000;
            c.creation_flags(CREATE_NO_WINDOW);
        }
        c
    }

    /// Start a long-lived child (the WSL keep-alive) and hand it back.
    pub fn spawn_detached(cmd: &Cmd) -> std::io::Result<std::process::Child> {
        use std::process::Stdio;
        Self::command(cmd).stdin(Stdio::null()).stdout(Stdio::null()).stderr(Stdio::null()).spawn()
    }
}

impl Runner for SystemRunner {
    fn run(&self, cmd: &Cmd) -> RunOutput {
        let mut noop = |_: &str| {};
        self.run_streaming(cmd, &mut noop)
    }

    fn run_streaming(&self, cmd: &Cmd, on_line: &mut dyn FnMut(&str)) -> RunOutput {
        use std::io::{BufRead, BufReader, Write};
        use std::process::Stdio;
        use std::sync::mpsc;

        let mut c = Self::command(cmd);
        c.stdin(if cmd.stdin.is_some() { Stdio::piped() } else { Stdio::null() })
            .stdout(Stdio::piped())
            .stderr(Stdio::piped());
        let mut child = match c.spawn() {
            Ok(child) => child,
            Err(e) => return RunOutput { code: None, stdout: String::new(), stderr: e.to_string() },
        };
        if let (Some(bytes), Some(mut stdin)) = (cmd.stdin.clone(), child.stdin.take()) {
            std::thread::spawn(move || {
                let _ = stdin.write_all(&bytes);
            });
        }
        let (tx, rx) = mpsc::channel::<(bool, String)>();
        let mut readers = Vec::new();
        if let Some(out) = child.stdout.take() {
            let tx = tx.clone();
            readers.push(std::thread::spawn(move || {
                for line in BufReader::new(out).lines().map_while(Result::ok) {
                    let _ = tx.send((false, line));
                }
            }));
        }
        if let Some(err) = child.stderr.take() {
            let tx = tx.clone();
            readers.push(std::thread::spawn(move || {
                for line in BufReader::new(err).lines().map_while(Result::ok) {
                    let _ = tx.send((true, line));
                }
            }));
        }
        drop(tx);
        let (mut stdout, mut stderr) = (String::new(), String::new());
        for (is_err, line) in rx {
            on_line(&line);
            let buf = if is_err { &mut stderr } else { &mut stdout };
            buf.push_str(&line);
            buf.push('\n');
        }
        for r in readers {
            let _ = r.join();
        }
        let code = child.wait().ok().and_then(|s| s.code());
        RunOutput { code, stdout, stderr }
    }
}
