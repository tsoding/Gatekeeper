# Just rewrite this shit in Go. Bash is a janky crap.

- STATUS: OPEN
- PRIORITY: 100
- TAGS: inflitrate

Turn all these commands into subcommands of some command line tool written in a normal language.
Though bootstrapping such command line tool is still an issue, cause you need to compile it.
Bash is simply installed by default on many systems.
Maybe Python then? Still a toy dynamic scripting language, but miles better than Bash.
Or we can still use simple POSIX compatible sh script that bootstraps the command line tool.
It simply needs to download the Go compiler, the source code of the cool and compile it.
Nothing super fancy is required. I just don't want the project to depend on too many languages.

---

One useful command we can have is something like `inflitrate shell ...` which runs the shell
from the inflitrated environment.

I just need a shorter name than `inflitrate`...
