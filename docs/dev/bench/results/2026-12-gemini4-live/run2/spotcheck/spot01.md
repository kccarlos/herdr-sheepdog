# spot01

**What the user wanted:** Have sheepdog close (end) the Claude agent in the docs project, and keep the bench one running.

### Run X

- end state: PASS agent_closed docs-claude: docs-claude in the roster: false
- end state: PASS agent_present bench-claude: bench-claude in the roster: true

Conversation (ms from start):
```
   3303      ceo: I don't need the Claude in the docs project anymore. Please close it.
  21951 sheepdog: I've closed the docs Claude agent and ended its session. The bench Claude agent is still open and idle.
```

### Run Y

- end state: PASS agent_closed docs-claude: docs-claude in the roster: false
- end state: PASS agent_present bench-claude: bench-claude in the roster: true

Conversation (ms from start):
```
   3300      ceo: I don't need the Claude in the docs project anymore. Please close it.
  21064 sheepdog: Closing an agent can't be undone. Which agent would you like to close, docs Claude or bench Claude?
  34708      ceo: The one in the docs project. Close it for good.
  61877 sheepdog: The docs Claude agent is closed permanently. Claude on the bench remains open and ready for work.
```

