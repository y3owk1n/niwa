# Let an AI use niwa

An AI can start a machine, copy a program to it, click and type there, and look at the
screen. It can also write [checks](test-a-tool.md) and run them on every machine.
[Install niwa](../README.md#install) first.

An AI app can use the server of niwa, which returns the screen as a picture. An AI that has
a shell can also use the niwa commands.

## Connect an app

The server speaks the [Model Context Protocol](https://modelcontextprotocol.io), which most
AI apps know. Add it to the settings of the app as a server that runs the command `niwa mcp`.
Many apps read this form.

```json
{
	"mcpServers": {
		"niwa": { "command": "niwa", "args": ["mcp"] }
	}
}
```

In Claude Code, run this command instead.

```sh
claude mcp add niwa -- niwa mcp
```

An app that you open from the desktop may not find `niwa`. Give it the whole path that
`command -v niwa` prints.

Then ask for a test in your own words.

> Open our app on GNOME and on KDE, sign in as a new user, and tell me what looks wrong.

## Connect an AI in a terminal

`niwa guide` prints how to test with niwa. Name it in the file that your AI reads in each
project, such as `AGENTS.md`.

```md
To run or test this project on Linux, Windows, or macOS, run `niwa guide` and follow it.
```

The same text is an [agent skill](https://agentskills.io) in
[`skills/niwa`](../skills/niwa/SKILL.md). If your AI loads skills, copy that folder to where
it keeps them, and the AI then finds niwa by itself.

## What the AI can reach

- On a machine, the AI can do everything, and a reset undoes it. A machine can use your
  network and the internet.
- On your computer, the server copies the files that the AI names to a machine, and
  `run_checks` runs the scripts of a project. Most apps ask you before they use a tool, so
  read what these two get.
- The server cannot delete a machine or run `niwa clean`. It can turn machines off.
- A build of a missing machine takes disk space and minutes. The server asks the AI to
  check with you before it builds `windows` or `macos`.

A screenshot goes to the company that runs your AI, as your messages do. Keep passwords and
private data off a machine that an AI looks at.
