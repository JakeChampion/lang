use zed_extension_api::{self as zed, LanguageServerId, Result};

struct Fern;

impl zed::Extension for Fern {
    fn new() -> Self {
        Fern
    }

    fn language_server_command(
        &mut self,
        _id: &LanguageServerId,
        worktree: &zed::Worktree,
    ) -> Result<zed::Command> {
        Ok(zed::Command {
            command: worktree
                .which("fern")
                .ok_or("The program `fern` is not on the PATH.")?,
            args: vec!["-lsp".to_string()],
            env: worktree.shell_env(),
        })
    }
}

zed::register_extension!(Fern);
