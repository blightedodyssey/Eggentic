//! `eggentic-theme wallpaper <file>`: writes a dark Omarchy theme folder from a wallpaper and
//! lists what it wrote, with the lowest contrasts. Apply it with `omarchy-theme-set <name>`.
//! `eggentic-theme mood ...` reshapes the current theme for a mood (see `MOODS.md`), and
//! `eggentic-theme skin ...` gives the whole desktop a drawn look (see `SKINS.md`).

use std::io::Write;
use std::path::PathBuf;
use std::process::ExitCode;

use eggentic_theme::env::Env;
use eggentic_theme::modes::Mode;
use eggentic_theme::mood;
use eggentic_theme::omarchy;
use eggentic_theme::skin;

const USAGE: &str = "usage: eggentic-theme wallpaper <file> [--out DIR] [--name N] [--mode M] [--vibrance N] [--contrast N] [--preset NAME] [--force]\n  writes a dark Omarchy theme folder (default ~/.config/omarchy/themes/<name>); apply it with omarchy-theme-set <name>\n       eggentic-theme mood \"WORDS\" | last | use NAME | save NAME | list | off   (eggentic-theme mood --help)\n       eggentic-theme skin NAME | mode NAME | list | off   (eggentic-theme skin --help)";

fn main() -> ExitCode {
    let args: Vec<String> = std::env::args().skip(1).collect();
    if args.first().map(String::as_str) == Some("skin") {
        if args.get(1).map(String::as_str) == Some("left") && std::env::var_os(skin::desktop::BUSY).is_some() {
            return ExitCode::SUCCESS; // the hook, called by a change of our own
        }
        if let Some(code) = skin::cli::in_background(&args[1..]) {
            return code;
        }
    }
    let env = Env::from_vars(std::env::vars_os());
    let result = run(args, &env);
    report(result, &mut std::io::stdout().lock(), &mut std::io::stderr().lock())
}

/// The result on stdout, or the reason on stderr; a result that cannot be written is a failure too.
fn report(result: Result<String, String>, out: &mut dyn Write, err: &mut dyn Write) -> ExitCode {
    let written = result.and_then(|text| writeln!(out, "{text}").and_then(|_| out.flush()).map_err(|e| format!("cannot write the output: {e}")));
    match written {
        Ok(()) => ExitCode::SUCCESS,
        Err(e) => {
            let _ = writeln!(err, "eggentic-theme: {e}");
            ExitCode::FAILURE
        }
    }
}

fn run(args: Vec<String>, env: &Env) -> Result<String, String> {
    match args.split_first() {
        Some((cmd, rest)) if cmd == "wallpaper" => wallpaper_cmd(rest, env),
        Some((cmd, rest)) if cmd == "mood" => {
            let agent = mood::agent::command(env.mood_agent.as_deref());
            let mut ask = |prompt: &str| mood::agent::ask(&agent, prompt, mood::agent::TIMEOUT);
            let mut world = mood::cli::World { env, runner: &mut mood::desktop::SystemRunner, ask: &mut ask, stdin: &mut std::io::stdin() };
            mood::cli::run(rest, &mut world)
        }
        Some((cmd, rest)) if cmd == "skin" => skin::cli::run(rest, env, &mut mood::desktop::SystemRunner),
        Some((cmd, _)) if cmd == "--help" || cmd == "-h" => Ok(USAGE.into()),
        Some((cmd, _)) => Err(format!("unknown command {cmd}\n{USAGE}")),
        None => Err(USAGE.into()),
    }
}

fn wallpaper_cmd(rest: &[String], env: &Env) -> Result<String, String> {
    let (mut wallpaper, mut out, mut name, mut force) = (None, None, None, false);
    let mut opts = omarchy::Options::default();
    let mut it = rest.iter();
    while let Some(a) = it.next() {
        let mut value = || it.next().ok_or_else(|| format!("{a} needs a value\n{USAGE}"));
        match a.as_str() {
            "--out" => out = Some(PathBuf::from(value()?)),
            "--name" => name = Some(value()?.clone()),
            "--mode" => opts.mode = Mode::parse(value()?)?,
            "--vibrance" => opts.vibrance = number(a, value()?)?,
            "--contrast" => opts.contrast = number(a, value()?)?,
            "--preset" => opts.preset = Some(value()?.clone()),
            "--force" => force = true,
            "--light" => return Err("only dark themes are written".into()),
            _ if wallpaper.is_none() && !a.starts_with("--") => wallpaper = Some(PathBuf::from(a)),
            _ => return Err(format!("unknown argument {a}\n{USAGE}")),
        }
    }
    let wallpaper = wallpaper.ok_or(USAGE)?;
    let name = name.map(|n| omarchy::slug(std::path::Path::new(&n))).unwrap_or_else(|| omarchy::slug(&wallpaper));
    let dir = match out {
        Some(d) => d,
        None => env.home.as_ref().ok_or("HOME is not set; give --out")?.join(".config/omarchy/themes").join(&name),
    };
    let picker = omarchy::find_share_picker_template(env);
    let w = omarchy::write(&wallpaper, &dir, &opts, force, picker.as_deref())?;
    let mut lines = vec![format!("wrote {}", w.dir.display())];
    lines.extend(w.files.iter().map(|f| format!("  {}", f.strip_prefix(&w.dir).unwrap_or(f).display())));
    lines.push(format!("lowest text contrast {:.2}:1, color8 {:.2}:1", w.lowest_text, w.color8));
    lines.extend(w.notes.iter().map(|n| format!("note: {n}")));
    let theme_name = w.dir.file_name().map(|n| n.to_string_lossy().into_owned()).unwrap_or(name);
    lines.push(format!("apply with: omarchy-theme-set {theme_name}"));
    Ok(lines.join("\n"))
}

fn number(flag: &str, s: &str) -> Result<f64, String> {
    s.parse::<f64>().ok().filter(|n| n.is_finite()).ok_or_else(|| format!("{flag} needs a number, got {s:?}"))
}

#[cfg(test)]
mod tests {
    use std::io;

    use super::*;

    struct ClosedPipe;

    impl io::Write for ClosedPipe {
        fn write(&mut self, _: &[u8]) -> io::Result<usize> {
            Err(io::Error::from(io::ErrorKind::BrokenPipe))
        }

        fn flush(&mut self) -> io::Result<()> {
            Ok(())
        }
    }

    #[test]
    fn a_result_is_one_line_on_stdout() {
        let (mut out, mut err) = (Vec::new(), Vec::new());
        assert_eq!(report(Ok("Nord\nTokyo Night".into()), &mut out, &mut err), ExitCode::SUCCESS);
        assert_eq!(out, b"Nord\nTokyo Night\n");
        assert!(err.is_empty());
    }

    #[test]
    fn an_error_is_named_on_stderr() {
        let (mut out, mut err) = (Vec::new(), Vec::new());
        assert_eq!(report(Err(USAGE.into()), &mut out, &mut err), ExitCode::FAILURE);
        assert!(out.is_empty());
        assert_eq!(err, format!("eggentic-theme: {USAGE}\n").as_bytes());
    }

    #[test]
    fn a_closed_stdout_fails_without_a_panic() {
        let mut err = Vec::new();
        assert_eq!(report(Ok("Nord".into()), &mut ClosedPipe, &mut err), ExitCode::FAILURE);
        let text = String::from_utf8_lossy(&err).into_owned();
        assert!(text.starts_with("eggentic-theme: cannot write the output: "), "{text}");
    }

    #[test]
    fn light_themes_and_unknown_commands_are_refused() {
        let env = Env::default();
        let args = |a: &[&str]| a.iter().map(|s| s.to_string()).collect();
        assert_eq!(run(args(&["wallpaper", "x.png", "--light"]), &env).unwrap_err(), "only dark themes are written");
        assert!(run(args(&["omarchy"]), &env).unwrap_err().starts_with("unknown command omarchy"));
        assert!(run(args(&["wallpaper", "x.png"]), &env).unwrap_err().contains("HOME is not set"));
    }
}
