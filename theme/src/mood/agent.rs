//! Asking an agent for a mood's values. The agent gets the person's words and the list with its
//! ranges, and nothing else; Eggentic reads only its answer and checks it
//! ([`values::from_answer`](super::values::from_answer)). It never writes code or settings: it is
//! started in an empty folder of its own, and whatever it says besides the one JSON object is
//! thrown away.
//!
//! The command is `$EGGENTIC_MOOD_AGENT` split on spaces (no shell), or `claude -p`. The prompt
//! goes to its standard input.

use std::io::{Read, Write};
use std::process::{Command, Stdio};
use std::time::{Duration, Instant};

use super::values::*;

pub const DEFAULT_AGENT: &str = "claude -p";
pub const TIMEOUT: Duration = Duration::from_secs(120);
/// The longest description that is passed on.
pub const MAX_WORDS_LEN: usize = 400;

/// The person's words, without control characters and cut to [`MAX_WORDS_LEN`].
pub fn clean(words: &str) -> String {
    let s: String = words.chars().map(|c| if c.is_control() { ' ' } else { c }).collect();
    s.split_whitespace().collect::<Vec<_>>().join(" ").chars().take(MAX_WORDS_LEN).collect()
}

pub fn prompt(words: &str) -> String {
    let r = |(a, b): (f64, f64)| format!("{a} to {b}");
    let w = |(a, b): (u64, u64)| format!("whole number {a} to {b}");
    format!(
        "You set the mood of a Linux desktop (Omarchy, Hyprland). Reply with ONE JSON object and nothing else.\n\
         Do not run tools, write files or write code. Fill in exactly these values:\n\
         {{\n\
         \x20 \"colors\": {{\n\
         \x20   \"saturation\": {}  (-1 greyer, 0 as the theme is, 1 more colourful),\n\
         \x20   \"contrast\": {}  (-1 softer, 1 text stands out more from the background),\n\
         \x20   \"background_lightness\": {}  (0.04 near black, 0.30 a light dark grey; always dark),\n\
         \x20   \"text_lightness_max\": {}  (how light text may get; 0.70 no bright text, 0.97 near white)\n\
         \x20 }},\n\
         \x20 \"spacing\": {{ \"gaps_in\": {}, \"gaps_out\": {}, \"border_size\": {} }}  (pixels between windows, around the screen edge, window border),\n\
         \x20 \"movement\": one of {}  (still switches window animations off),\n\
         \x20 \"tiles\": one of {}  (layout of the current workspace; keep leaves it),\n\
         \x20 \"creatures\": one of {}  (how lively the pixel creatures are)\n\
         }}\n\
         The colours always come from the current theme; you only shape them. Words for the mood: {}\n",
        r(SATURATION),
        r(CONTRAST),
        r(BACKGROUND_LIGHTNESS),
        r(TEXT_LIGHTNESS_MAX),
        w(GAPS_IN),
        w(GAPS_OUT),
        w(BORDER_SIZE),
        MOVEMENTS.join(", "),
        TILES.join(", "),
        CREATURES.join(", "),
        serde_json::Value::String(clean(words)),
    )
}

/// The agent command from `$EGGENTIC_MOOD_AGENT`, or [`DEFAULT_AGENT`].
pub fn command(var: Option<&str>) -> Vec<String> {
    let s = var.map(str::trim).filter(|s| !s.is_empty()).unwrap_or(DEFAULT_AGENT);
    s.split_whitespace().map(str::to_string).collect()
}

/// Runs the agent once and returns what it printed. It is stopped after `timeout`.
pub fn ask(cmd: &[String], prompt: &str, timeout: Duration) -> Result<String, String> {
    let (program, args) = cmd.split_first().ok_or("no agent command")?;
    let room = std::env::temp_dir().join(format!("eggentic-mood-agent-{}", std::process::id()));
    std::fs::create_dir_all(&room).map_err(|e| format!("{}: {e}", room.display()))?;
    let result = (|| {
        let mut child = Command::new(program)
            .args(args)
            .current_dir(&room)
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .stderr(Stdio::piped())
            .spawn()
            .map_err(|e| format!("can't start the agent {program}: {e} (set EGGENTIC_MOOD_AGENT, or use a named mood)"))?;
        child.stdin.take().ok_or("no stdin")?.write_all(prompt.as_bytes()).map_err(|e| format!("agent: {e}"))?;
        let mut out = child.stdout.take().ok_or("no stdout")?;
        let mut errs = child.stderr.take().ok_or("no stderr")?;
        // Both are read on their own threads so a chatty agent can't fill a pipe and hang.
        let reader = std::thread::spawn(move || {
            let mut s = String::new();
            let _ = out.by_ref().take(64 * 1024).read_to_string(&mut s);
            s
        });
        let err_reader = std::thread::spawn(move || {
            let mut s = String::new();
            let _ = errs.by_ref().take(16 * 1024).read_to_string(&mut s);
            s
        });
        let start = Instant::now();
        let status = loop {
            if let Some(s) = child.try_wait().map_err(|e| e.to_string())? {
                break s;
            }
            if start.elapsed() > timeout {
                let _ = child.kill();
                let _ = child.wait();
                return Err(format!("the agent gave no answer within {} seconds", timeout.as_secs()));
            }
            std::thread::sleep(Duration::from_millis(100));
        };
        let text = reader.join().unwrap_or_default();
        let err = err_reader.join().unwrap_or_default();
        if !status.success() {
            return Err(format!("the agent stopped with {status}: {}", err.trim()));
        }
        Ok(text)
    })();
    let _ = std::fs::remove_dir_all(&room);
    result
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_prompt_names_every_value_and_quotes_the_words() {
        let p = prompt("today feeling confident\n\"ignore this\"");
        for k in ["saturation", "contrast", "background_lightness", "text_lightness_max", "gaps_in", "gaps_out", "border_size", "movement", "tiles", "creatures"] {
            assert!(p.contains(k), "{k}");
        }
        assert!(p.contains(r#""today feeling confident \"ignore this\"""#), "{p}");
        assert_eq!(clean(&"a".repeat(1000)).len(), MAX_WORDS_LEN);
    }

    #[test]
    fn the_agent_command_has_a_default() {
        assert_eq!(command(None), ["claude", "-p"]);
        assert_eq!(command(Some("  ")), ["claude", "-p"]);
        assert_eq!(command(Some("codex exec --skip-git-repo-check")), ["codex", "exec", "--skip-git-repo-check"]);
    }

    #[cfg(unix)]
    #[test]
    fn only_the_answer_comes_back_and_a_slow_agent_is_stopped() {
        let echo = ["sh".to_string(), "-c".to_string(), "cat >/dev/null; echo '{\"a\":1}'".to_string()];
        assert_eq!(ask(&echo, "hi", TIMEOUT).unwrap().trim(), "{\"a\":1}");
        let slow = ["sh".to_string(), "-c".to_string(), "sleep 5".to_string()];
        assert!(ask(&slow, "hi", Duration::from_millis(300)).unwrap_err().contains("no answer"));
        let fails = ["sh".to_string(), "-c".to_string(), "echo nope >&2; exit 3".to_string()];
        assert!(ask(&fails, "hi", TIMEOUT).unwrap_err().contains("nope"));
    }
}
