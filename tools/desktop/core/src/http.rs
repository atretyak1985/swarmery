//! The two kinds of GET the shell sends: unauthenticated reads on the daemon's
//! loopback origin (`/api/health`, `/api/needs-you`) and the public GitHub
//! releases list. No request carries an Origin header, a session or anything
//! about the user beyond `User-Agent: swarmery-desktop/<version>`.

use std::time::Duration;

/// Timeout of one daemon read (contracts/daemon-surface.md).
pub const DAEMON_TIMEOUT: Duration = Duration::from_secs(3);

pub trait Http: Send + Sync {
    /// GET `url`; `Ok((status, body))` for any HTTP answer, `Err` when none came.
    fn get(&self, url: &str, timeout: Duration) -> Result<(u16, String), String>;
}

pub struct UreqHttp {
    agent: ureq::Agent,
}

impl UreqHttp {
    pub fn new(app_version: &str) -> Self {
        let agent = ureq::AgentBuilder::new()
            .user_agent(&format!("swarmery-desktop/{app_version}"))
            .redirects(0)
            .build();
        UreqHttp { agent }
    }
}

impl Http for UreqHttp {
    fn get(&self, url: &str, timeout: Duration) -> Result<(u16, String), String> {
        match self.agent.get(url).timeout(timeout).call() {
            Ok(resp) => {
                let status = resp.status();
                resp.into_string().map(|b| (status, b)).map_err(|e| e.to_string())
            }
            Err(ureq::Error::Status(code, resp)) => Ok((code, resp.into_string().unwrap_or_default())),
            Err(e) => Err(e.to_string()),
        }
    }
}
