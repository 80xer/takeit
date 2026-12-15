---
name: takeit
description: Take over work from a Claude Code session that stopped in this directory (usage limit, crash, or the user switched agents). Use when the user says "takeit", "take it from Claude", "handoff", "continue from Claude", "pick up where Claude left off", "이어서 해줘", or "클로드가 하던 일 이어받아". Not for starting new work.
---

# takeit

1. Run `takeit` in the project directory. It prints a brief: the git state plus the request, the latest messages and the last actions of the most recent Claude Code session there.
2. If the command is missing, tell the user to install it, then stop: `curl -fsSL https://raw.githubusercontent.com/80xer/takeit/main/install.sh | sh`
3. Check the brief against reality with `git status` and `git diff`. The working tree is the truth; the brief can be stale.
4. Tell the user in two or three lines what you understood: the goal, what is done, what you will do next.
5. Continue the work. Do not redo finished steps. If the brief is not enough, read the transcript file it names, from the end.
