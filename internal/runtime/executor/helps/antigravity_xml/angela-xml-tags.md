# Angela: XML tags in and around a user turn

Angela normally sends the request as **plain user text**, not as a request element. Text attachments add siblings after that text. The harness can put several other user-role messages before it, insert more between steps, or start a turn without a new human message. A skill command, a background result and a summary all take different paths.

This is a static study of the **locally modified working tree** in `../angela`, based on `2e7cb4c2899fad4f7598a3d2319a172d568cf955`, not a clean snapshot of that commit. Links point to the inspected files. The boundary here is Angela's message store and its calls into Fantasy, not a capture of every provider's HTTP request. The [Fantasy dependency is replaced by an external fork](../../angela/go.mod#L313). The [optional masking layer](../../angela/internal/agent/masking.go#L26-L72) can also transform message parts before transmission.

## Scope and XPath conventions

The ordinary coding session has **13 distinct element names in built-in user-role formatters**: `system_info`, `file`, `loaded_skill`, `name`, `description`, `location`, `instructions`, `system-reminder`, `agent-notification`, `agent-id`, `status`, `summary`, `result`. This includes generated messages, not just what a person typed. Tool results, system context, specialized requests and a filtered channel event are listed separately. Reused names are not new roles.

- Each XML fence is an independent, abbreviated fixture. **Angela never emits the `<turn>` root.** It groups recognized blocks for XPath 1.0, sometimes across separate messages as noted. Direct paths express formatter relationships, not an API envelope.
- Keep role, source, message boundaries, generated flags, tool-call IDs and media parts outside this tree. For example, `/turn/file` alone cannot distinguish a user attachment from a tool's answer. Select the right message first.
- Angela mixes prose, Markdown, arbitrary files and XML-like fragments. Escape literal data in fixtures, including paths and markup in examples. Do not feed raw transcripts to a general XML parser or treat matched tags as proof of origin. The skill formatter performs XML escaping, while several other formatters only neutralize specific strings or interpolate raw content.

## Ordinary requests and attachments

The [terminal UI](../../angela/internal/ui/model/send.go#L60-L79) queues prompt text, attachments and a rendered editor snapshot. The [coordinator](../../angela/internal/agent/coordinator.go#L424-L458) carries those separately. The [store](../../angela/internal/agent/agent.go#L1872-L1918) writes one user message per introductory notice, then the request as `TextContent` with `Generated: !call.typed` and separate `BinaryContent` entries. That flag is not a universal source identifier: introductory rows are created separately, and the submission API can mark expanded text as typed.

At [stream creation](../../angela/internal/agent/agent.go#L1011-L1020), `Prompt` is the current text, `Files` holds native attachments and `Messages` contains prior history plus the introductions. There is no `user_query`, `user_request`, `attachments` or generic `message` element. If the text is empty but native files remain, the current request uses [“Review the attached file(s).”](../../angela/internal/agent/agent.go#L66-L69). This substitution does not rewrite the stored original.

| Tag or field | XPath | Meaning |
|---|---|---|
| Plain request | `/turn/text()[1]` | In this fixture the first text node contains the request. There is no product tag. A text attachment can also arrive without a typed request. |
| `<system_info>` | `/turn/system_info` | One fixed introduction before the first attachment whose MIME type starts with `text/`. It is part of user text, not a system message. |
| `<file>` | `/turn/system_info/following-sibling::file` | One sibling per text attachment, preserving their relative order. Its body is the supplied content, not a line-numbered Read result. |
| `path` | `/turn/file/@path` | Present only when `FilePath` is nonempty. The actual formatter uses single quotes. It does not substitute `FileName` here. |
| Pathless file | `/turn/file[not(@path)]` | An attachment without a path, for example standard input in one translation mode. |

```xml
<turn>Compare these two inputs.
<system_info>The files below have been attached by the user, consider them in your response</system_info>
<file path='src/check.go'>if a &lt; b { return true }</file>
<file>Expected: a &amp; b</file>
</turn>
```

The [text test](../../angela/internal/message/attachment.go#L12) and [attachment writer](../../angela/internal/message/content.go#L718-L740) show that `system_info` closes **before** the files. Both path and body are interpolated without general XML escaping. The [history converter](../../angela/internal/message/content.go#L742-L786) trims stored prompt text, reconstructs the same text-attachment layout, then appends any bang-mode shell context as `$ command`, ANSI-stripped output and `(exit code N)`. It emits other attachments as native `FilePart` values. [History preparation](../../angela/internal/agent/history_prepare.go#L154-L186) filters non-text files for models without image support and builds current native files separately.

### What different entry points supply

| Entry point | Actual input to the coding session |
|---|---|
| Noninteractive run | [Standard input](../../angela/internal/cmd/run.go#L166-L183) normally precedes the prompt with a blank line between them. With translation enabled, input alone becomes the prompt. With both inputs it becomes a `text/plain` attachment named `stdin` without `FilePath`. |
| Agent Client Protocol (ACP) | [Text blocks and resources](../../angela/internal/acp/turn.go#L218-L296) become newline-joined text followed by `@` references, plus separate attachments. Embedded text defaults to `text/plain` if the type is absent. Links and unsupported non-image resources become references. Unsupported images are rejected here. [Command expansion precedes submission](../../angela/internal/acp/turn.go#L56-L90). |
| Custom command or project initialization | [Terminal commands](../../angela/internal/ui/model/dialogs.go#L455-L465) can substitute arguments. [Initialization](../../angela/internal/agent/prompts.go#L119-L136) renders a [Markdown task](../../angela/internal/agent/templates/initialize.md.tpl#L1-L37) and submits it to the ordinary agent, not a separate initialization model. See [terminal submission](../../angela/internal/ui/model/onboarding.go#L187-L197) and [ACP expansion](../../angela/internal/acp/builtins.go#L62-L74). |
| Model Context Protocol (MCP) prompt | On explicit retrieval, Angela keeps [only remote user-role text parts](../../angela/internal/agent/tools/mcp/prompts.go#L19-L43), [joins them with spaces](../../angela/internal/commands/commands.go#L228-L239) and passes the resulting text through the [terminal generated-prompt path](../../angela/internal/ui/model/ui.go#L2291-L2304) or [ACP expansion](../../angela/internal/acp/commands.go#L296-L319). No fixed MCP prompt element is added. This is not the push channel described below. |

## A skill can arrive in different forms

Only the [terminal command handler's skill branch](../../angela/internal/ui/model/dialogs.go#L455-L463) replaces the command content with the [invocation formatter](../../angela/internal/skills/skills.go#L292-L312) in this path. The resulting generated user prompt contains these direct children, in order.

| Tag | XPath | Meaning |
|---|---|---|
| `<loaded_skill>` | `/turn/loaded_skill` | A command invocation with the body already present, not the system catalog. |
| `<name>` | `/turn/loaded_skill/name` | Skill name. |
| `<description>` | `/turn/loaded_skill/description` | Description from the skill metadata. |
| `<location>` | `/turn/loaded_skill/location` | Skill file path or built-in location identifier. |
| `<instructions>` | `/turn/loaded_skill/instructions` | Full instruction text. Embedded examples are text, not structural children. |

```xml
<turn>
  <loaded_skill>
    <name>review-tests</name>
    <description>Explain test failures.</description>
    <location>/work/skills/review-tests/SKILL.md</location>
    <instructions>Compare actual &amp; expected. Treat &lt;case&gt; as data.</instructions>
  </loaded_skill>
</turn>
```

The [shared replacer](../../angela/internal/skills/skills.go#L28-L31) escapes ampersands, angle brackets and both quote characters. `IsInvocation` checks the trimmed opening prefix, not XML validity. The invocation has no catalog-only `type` child.

- **Attaching a skill** in the [terminal editor](../../angela/internal/ui/model/editor.go#L197-L219) or invoking an [ACP skill command](../../angela/internal/acp/commands.go#L287-L294) instead makes a `text/markdown` attachment with the skill name as path. ACP keeps the command's remaining input as prompt text. These use the `system_info` and `file` siblings above.
- **Reading a skill** via the model's Read tool produces a tool result. [Complete disk reads](../../angela/internal/agent/tools/read.go#L214-L232) and [built-in reads](../../angela/internal/agent/tools/read.go#L462-L505) can register a skill. The [per-request skill index](../../angela/internal/agent/skill_index.go#L19-L77) can replace an identical repeated eligible read with a plain reuse notice when the limit was unspecified. An incomplete read can invalidate that record. The optimization is off without a tracker or with server-side context editing.
- **Discovering a skill** produces metadata in the system prompt. A post-compaction reminder only lists previously loaded names. Neither action invokes the skill.

## User-role reminders and insertion order

The [canonical tag](../../angela/internal/reminder/reminder.go#L13-L14) is `system-reminder`. [Collection and wrapping](../../angela/internal/reminder/reminder.go#L66-L118) drop empty outputs and wrap each nonempty default notice. Source names guide logging, not XML attributes. [Message classification](../../angela/internal/message/content.go#L262-L286) requires role `user` and exactly one text part, ignoring `Finish` and rejecting other parts. It checks trimmed, case-sensitive opening and closing strings. A copied pair can pass that lexical test.

| Tag or variant | XPath | Meaning |
|---|---|---|
| `<system-reminder>` | `/turn/system-reminder` | A harness notice. Ordinarily the entire text of its own user message, not a child of the request. |
| Text-only reminder | `/turn/system-reminder[not(*)]` | Prose or Markdown, including lists, file paths, fences and headings. This predicate assumes literal payload markup has been escaped. |
| Editor snapshot | `/turn/system-reminder[starts-with(normalize-space(.), "The user's VS Code editor")]` | Recognizable prose heading, not a typed XML subtype. |
| Fold announcement | `/turn/system-reminder[starts-with(normalize-space(.), 'The user sent more messages')]` | The following messages are queued requests, not more tool output. |

```xml
<turn>
  <system-reminder>You are running in a sandbox: file and network access may be restricted.</system-reminder>
  <system-reminder>The user's VS Code editor as of the message that follows:
Active file: src/check.go
Selected line 12:
````
if a &lt; b { return true }
````
Other files the user looked at recently, newest first:
- src/check_test.go
  </system-reminder>
  <system-reminder>The user sent more messages while you were working. The user messages that follow are new requests, not tool output. Address them now, then continue with your task.</system-reminder>
</turn>
```

The fixture collects separate illustrative messages from different moments. No `editor`, `selection`, `todo`, `server` or `source` element is implied. In a real turn the [initial assembly](../../angela/internal/agent/agent.go#L906-L977) uses the following conditional default sources in this order.

| Source | When it contributes a reminder | Payload |
|---|---|---|
| [Standing notices](../../angela/internal/reminder/user.go#L14-L49) | Nonblank configuration entries, including on subagent turns. | [One heading](../../angela/internal/reminder/templates/user.md.tpl#L1-L3) and trimmed entries joined by blank lines, otherwise verbatim. |
| [Todo recency](../../angela/internal/reminder/todo.go#L14-L49) | The tool is available and the [assistant-message count since its last call](../../angela/internal/agent/history_prepare.go#L81-L100) is a positive multiple of three. | [A nudge](../../angela/internal/reminder/templates/todo_recency.md.tpl#L1), not evidence the list is empty. |
| [Unavailable MCP servers](../../angela/internal/reminder/mcp.go#L34-L59) | [Error or authentication-needed servers and starting servers](../../angela/internal/agent/history_prepare.go#L33-L59) are sorted separately. Disabled servers are excluded. | [Failures with reasons](../../angela/internal/reminder/templates/mcp_failed.md.tpl#L1-L4), then [pending names](../../angela/internal/reminder/templates/mcp_pending.md.tpl#L1-L4), in one reminder if both occur. |
| [Resume](../../angela/internal/reminder/resume.go#L28-L33) | An adopted summary is present and no subsequent [assistant message](../../angela/internal/agent/history_prepare.go#L20-L31) has appeared. | [The summary is not a new request](../../angela/internal/reminder/templates/resume_after_compaction.md.tpl#L1-L5). |
| [Previously loaded skills](../../angela/internal/reminder/skills.go#L31-L49) | Same post-compaction condition and a nonempty skill list. | [Names and reread guidance](../../angela/internal/reminder/templates/skills_after_compaction.md.tpl#L1-L4), not full instructions. |
| [Running background agents](../../angela/internal/reminder/background.go#L31-L51) | Same post-compaction condition and outstanding work. | [List and delivery guidance](../../angela/internal/reminder/templates/background_agents_after_compaction.md.tpl#L1-L4), not terminal notification elements. |
| [Delegation](../../angela/internal/reminder/dispatch.go#L35-L44) | The agent can dispatch. | [Prose guidance](../../angela/internal/reminder/templates/dispatch.md.tpl#L1), not an actual delegation. |
| [Sandbox](../../angela/internal/reminder/sandbox.go#L5-L23) | Sandbox active. | Restriction notice, plus an inspection hint only if the inspection tool is available. |

**Editor context** follows default notices when supplied on a [non-wake, non-internal start](../../angela/internal/agent/agent.go#L800-L804). The [UI](../../angela/internal/ui/model/send.go#L60-L69) takes a [connected snapshot](../../angela/internal/editorcontext/notice.go#L5-L14). The [renderer](../../angela/internal/reminder/editor.go#L58-L139) requires an active file, removes it from the recent list, and fences selected text with more backticks than it contains. [Selection limits](../../angela/internal/reminder/editor.go#L10-L20) are 50 lines or 2,000 runes, whichever comes first. The [template](../../angela/internal/reminder/templates/vscode_context.md.tpl#L1-L19) appends a truncation note when needed. [Visible history](../../angela/internal/message/prompt_context.go#L8-L27) suppresses unchanged or empty snapshots. Undo or compaction can reset this comparison.

**Between steps**, [queue draining](../../angela/internal/agent/agent.go#L1037-L1089) folds eligible prompts without a `RunID` into the active turn. One [announcement](../../angela/internal/agent/agent.go#L1921-L1928) precedes the accepted batch. Each queued request can have its own changed editor notice. The user texts follow as separate messages, not children of the announcement. Calls with run IDs keep their own turns. Pending agent notifications come after the folded batch. [Carried messages](../../angela/internal/agent/agent.go#L982-L989) preserve the insertions across step rebuilds.

**Escaping is selective.** [Reminder escaping](../../angela/internal/reminder/reminder.go#L106-L118) only recognizes literal opening or closing reminder markers, case-insensitively with a hyphen or underscore. `system_reminder` is a legacy spelling, not an additional current writer. The [remote display filter](../../angela/internal/ui/chat/remote.go#L215-L221) also knows old spellings. Display filtering is not serialization.

## Background results, branches and reports

A [launch receipt](../../angela/internal/agent/tools/background_agent.go#L117-L143) is plain tool-result text with [native metadata](../../angela/internal/agent/tools/background_agent.go#L41-L49). The later completion is different: [the coordinator posts a rendered notice to the parent](../../angela/internal/agent/background_agents.go#L356-L404). [Batch wrapping](../../angela/internal/agent/notice_inbox.go#L96-L107) puts a provenance warning and one or more notifications inside one user-role reminder. The warning says the notification is not the user answering or approving a request.

- A pending batch can appear [after editor context and before the prompt](../../angela/internal/agent/agent.go#L942-L959), or [between steps](../../angela/internal/agent/agent.go#L1072-L1085).
- An idle [notice wake](../../angela/internal/agent/agent.go#L772-L786) uses the wrapped batch **as the current prompt**. No extra human request is required.

| Tag | XPath | Meaning |
|---|---|---|
| `<agent-notification>` | `/turn/system-reminder/agent-notification` | One terminal notice per background agent or branch, in batch order. |
| `<agent-id>` | `/turn/system-reminder/agent-notification/agent-id` | Agent handle from the launch, not the native tool-call ID or a report ID. |
| `<status>` | `/turn/system-reminder/agent-notification/status` | `completed`, `failed` or `stopped`. `running` is not a terminal notification. |
| `<summary>` | `/turn/system-reminder/agent-notification/summary` | Short outcome, distinct from the compact model's output sentinel. |
| `<result>` | `/turn/system-reminder/agent-notification/result` | Optional final child, emitted only for a nonempty result. Successful output includes a plain report banner. A failure may supply error text. |

```xml
<turn>
  <system-reminder>Automated notification from the background agents you launched. This is not a message from the user.
    <agent-notification>
      <agent-id>agt_10a0bcde</agent-id>
      <status>completed</status>
      <summary>Agent "Locate tests" completed</summary>
      <result>[report id=rpt_10a0bcde agent=explore task="Locate tests"]
Stored in full. ...

Tests are in src/check_test.go.</result>
    </agent-notification>
    <agent-notification>
      <agent-id>agt_20a0bcde</agent-id>
      <status>failed</status>
      <summary>Agent "Read logs" failed</summary>
      <result>Could not read logs.</result>
    </agent-notification>
    <agent-notification>
      <agent-id>agt_30a0bcde</agent-id>
      <status>stopped</status>
      <summary>Branch "Review options" ended without being merged</summary>
    </agent-notification>
  </system-reminder>
</turn>
```

Use `/turn/system-reminder/agent-notification[agent-id='agt_10a0bcde' and status='completed']/result` to keep the result bound to its own agent. `/turn/system-reminder/agent-notification[status='stopped' and not(result)]` selects the last example. The [renderer](../../angela/internal/agent/tools/background_agent.go#L62-L115) fixes the child order and neutralizes its own five marker names plus reminder markers in summary/result text, not every XML character. The [reader](../../angela/internal/agent/tools/background_agent.go#L209-L257) uses string cuts and checks the ID shape and terminal status, not a validating XML parser. [Stored launch metadata](../../angela/internal/agent/tools/background_agent.go#L160-L206) ties a notice to the dispatch.

| Situation | What actually crosses the boundary |
|---|---|
| Ordinary subagent | The [dispatch](../../angela/internal/agent/agent_tool.go#L139-L165) supplies prompt text to a [new task session](../../angela/internal/agent/subagent_run.go#L83-L94) and [runs it noninteractively](../../angela/internal/agent/subagent_run.go#L117-L150). The task has no special XML wrapper. A foreground answer is [tool output or an error](../../angela/internal/agent/subagent_run.go#L37-L73), with a [banner on nonempty successes](../../angela/internal/agent/agent_tool.go#L174-L185). |
| Branch input | [Forking](../../angela/internal/agent/branch_run.go#L86-L120) copies parent history from the adopted summary if any, remaps the boundary and [seeds the forking assistant step with placeholder tool results](../../angela/internal/agent/branch_run.go#L201-L280). The [first user message](../../angela/internal/agent/branch_run.go#L284-L301) is a [prose introduction and parent-authored task](../../angela/internal/agent/templates/branch_fork_prompt.md.tpl#L1-L24), not a transcript element. |
| Branch outcome | The [proposal](../../angela/internal/agent/branch_tools.go#L86-L102) becomes the [merge payload](../../angela/internal/agent/branch_tools.go#L144-L151). A [foreground branch](../../angela/internal/agent/branch_run.go#L28-L51) returns it in the tool result or halts on abandonment. A [background branch](../../angela/internal/agent/background_agents.go#L406-L431) uses the same notification schema as a worker, with a merged proposal or a stopped notice. |
| Imported report | The [full banner and body](../../angela/internal/agent/tools/report.go#L426-L455) are stored as a `system` row, which the [history converter](../../angela/internal/message/content.go#L742-L851) does not emit. A separate [user-role reminder](../../angela/internal/agent/tools/report.go#L350-L372) gives a reference and load guidance. An identical existing report can be announced again. [LoadReport](../../angela/internal/agent/tools/report.go#L461-L482) returns the text as tool output. |

The [agent handle](../../angela/internal/agent/tools/background_agent.go#L16-L38) and [report banner](../../angela/internal/agent/tools/report.go#L63-L77) serve different purposes. The bracketed `report id=...` header and task label are not XML attributes or children of `result`.

## Compaction and continuation

| Stage | Representation |
|---|---|
| Request to compact | [A generated prose prompt](../../angela/internal/agent/summarize.go#L290-L323) can include Markdown lists of todos and running agents. The [format requirement](../../angela/internal/agent/agent.go#L71-L91) normally belongs to the compact system prompt. When [borrowing the host prefix](../../angela/internal/agent/internal_agents.go#L82-L95), the compact instructions and output-format reminder instead travel in [the final user prompt](../../angela/internal/agent/summarize.go#L90-L148). Literal mentions of tags here describe the desired answer. |
| Answer and storage | The compact model is asked for `<summary>...</summary>`. The row starts as a [summary-marked assistant message](../../angela/internal/agent/summarize.go#L102-L108). [Extraction](../../angela/internal/agent/agent.go#L1769-L1786) takes the nonempty trimmed text between the first opening and last closing marker. [Adoption](../../angela/internal/agent/summarize.go#L212-L273) stores the interior, not the outer pair. Truncated or rejected attempts do not become the boundary. |
| Next coding request | [History loading](../../angela/internal/agent/history_prepare.go#L304-L334) excludes unadopted summary attempts, starts at the adopted summary when found and changes its in-memory role to `user`. The initial text is a generated summary, **not** a top-level `summary` element. Separate post-compaction reminders follow. |
| Interrupted turn | When there is pending tool use, [the resume queue](../../angela/internal/agent/agent.go#L1558-L1585) can substitute the most recent folded prompt and attachments for the original ones. The [idempotent restatement](../../angela/internal/message/interrupted.go#L20-L54) uses prose and backticks rather than XML. It is distinct from the resume reminder. |

The following normalized sequence shows a replayed summary, a separate notice and a generated continuation. The text nodes stand for separate user messages, not one concatenated string. `/turn/system-reminder[contains(., 'automatic summary')]` finds the notice, not the summary itself.

```xml
<turn>Current work: inspect the test failure.
  <system-reminder>The message above is an automatic summary that replaced the earlier conversation, not something the user just said.</system-reminder>
  The previous session was interrupted ... The initial user request was: `Explain the failed test.`
</turn>
```

## Tool feedback, not a human user message

[Assistant calls and tool results](../../angela/internal/message/content.go#L787-L849) use native `ToolCallPart` and `ToolResultPart` with `ToolCallID`, not XML. Outputs can be text, error or media. [Replay](../../angela/internal/agent/history_prepare.go#L102-L169) places results after their issuing assistant message, removes orphaned and surplus results, and [synthesizes an interruption error](../../angela/internal/agent/history_prepare.go#L261-L301) for a missing result. [Stored text and error outputs](../../angela/internal/agent/history_prepare.go#L207-L259) have reminder markers neutralized for replay without changing the stored bytes. This is not universal XML escaping of live results or media captions.

| Tag | XPath within one normalized tool output | Meaning |
|---|---|---|
| `<file>` | `/turn/file` | [Read](../../angela/internal/agent/tools/read.go#L193-L232) wraps [line-numbered text](../../angela/internal/agent/tools/read.go#L280-L300) and read notices. [Built-in files](../../angela/internal/agent/tools/read.go#L488-L505) have the same outer tag. No `path` attribute is added here. An image can be native media instead. |
| `<result>` | `/turn/result` | Committed [Edit](../../angela/internal/agent/tools/edit.go#L267-L274), [MultiEdit](../../angela/internal/agent/tools/multiedit.go#L280-L296) or [Write](../../angela/internal/agent/tools/write.go#L179-L189) status. Not a generic tool envelope. |
| `<file_diagnostics>` | `/turn/file_diagnostics` | Language server diagnostics whose path matches the selected file. |
| `<project_diagnostics>` | `/turn/project_diagnostics` | Diagnostics from other paths. These are not children of the current file's diagnostics. |
| `<diagnostic_summary>` | `/turn/diagnostic_summary` | Counts of errors and warnings for both groups, emitted if either group has entries. The two lines are prose. |
| `<cwd>` | `/turn/cwd` | [Normalized working directory](../../angela/internal/agent/tools/bash.go#L411-L416) after nonempty formatted Bash output, both for a [quickly finished background request](../../angela/internal/agent/tools/bash.go#L231-L268) and [synchronous completion](../../angela/internal/agent/tools/bash.go#L314-L352). No such suffix on the no-output return or a still-running job receipt. |

```xml
<turn>
  <file>     1|package catalog
     2|var ready = true</file>
  <project_diagnostics>Warn: /work/other.go:4:1 [gopls] Unused variable</project_diagnostics>
  <diagnostic_summary>Current file: 0 errors, 0 warnings
Project: 0 errors, 1 warnings</diagnostic_summary>
</turn>
```

```xml
<turn>
  <result>File successfully written: /work/main.go</result>
  <file_diagnostics>Error: /work/main.go:8:2 [gopls] undefined: total</file_diagnostics>
  <project_diagnostics>Warn: /work/other.go:4:1 [gopls] Unused variable</project_diagnostics>
  <diagnostic_summary>Current file: 1 errors, 0 warnings
Project: 0 errors, 1 warnings</diagnostic_summary>
</turn>
```

```xml
<turn>ok   catalog
<cwd>/work/catalog</cwd></turn>
```

The [diagnostic formatter](../../angela/internal/agent/tools/diagnostics.go#L129-L203) builds both group names dynamically. It skips empty groups, sorts errors first, shows at most ten entries per group and counts the full lists. `/turn/result/following-sibling::file_diagnostics` and `/turn/file/following-sibling::diagnostic_summary` illustrate the sibling relationship. [LSPDiagnostics](../../angela/internal/agent/tools/diagnostics.go#L26-L36) can return diagnostics alone. [Rename](../../angela/internal/agent/tools/lsp_rename.go#L142-L155) and [symbol replacement](../../angela/internal/agent/tools/lsp_replace_symbol.go#L308-L327) append them to prose without the `result` wrapper.

### Other native or plain-text paths

- **Tool media as user input.** [Step finalization](../../angela/internal/agent/agent.go#L128-L150) can first reduce generated or edited images to [captions](../../angela/internal/agent/tool_results.go#L60-L96). The [media workaround](../../angela/internal/agent/tool_results.go#L123-L223) bypasses the named Anthropic and Bedrock routes. On other image-capable routes it replaces decodable media results with text retaining the call ID and any caption. After the consecutive run of tool messages it inserts a synthetic user message, “Here is the media content from the tool result:”, with native files named `tool-result-` plus the call ID. A text-only route in that workaround gets a placeholder and any caption, not the extra user message.
- **Hook feedback.** The [tool wrapper stack](../../angela/internal/agent/coordinator.go#L790-L812) applies `PreToolUse` to ordinary and delegated calls. [Native hook JSON](../../angela/internal/hooks/input.go#L95-L171) accepts `context` as a string or array. [Compatibility JSON](../../angela/internal/hooks/input.go#L174-L198) maps `hookSpecificOutput.additionalContext` to the same value. [Aggregation](../../angela/internal/hooks/hooks.go#L131-L161) joins contexts. [The consumer](../../angela/internal/agent/hooked_tool.go#L55-L101) can rewrite tool input before execution or return a denial/halt error. On return without a Go error it appends context to response content with a newline if needed. Hook metadata is separate. No dedicated XML hook wrapper or new user message is created here.
- **Question answers.** [The Question tool](../../angela/internal/agent/tools/question.go#L136-L195) formats the user's answers as a text tool response with numbered questions. Translated display text can be held separately as metadata. This is human input without a new user-role prompt.
- **Truncation and web content.** [Oversized nonexempt outputs](../../angela/internal/agent/spilling_tool.go#L39-L69) can become a [preview](../../angela/internal/agent/spilling_tool.go#L84-L96) plus a [bracketed notice](../../angela/internal/agent/spilling_tool.go#L138-L153). [Fetch's HTML mode](../../angela/internal/agent/tools/fetch.go#L137-L160) returns page data, not a conversation schema. The web helper's [untrusted-content section](../../angela/internal/agent/templates/web_fetch_prompt.md.tpl#L15-L19) is a static policy, not a per-page envelope.

## Adjacent system context

The [resolved agent](../../angela/internal/agent/resolved.go#L172-L192) builds a system prompt and [passes it and tools separately](../../angela/internal/agent/agent.go#L163-L173). A [provider prefix](../../angela/internal/agent/agent.go#L144-L151) can be a separate system message. The following are relevant dynamic sections of the default coding prompt, not fields attached to every user request. This does not imply a particular provider's `developer` role or an exhaustive list of headings in all [overridable templates](../../angela/internal/agent/prompts.go#L97-L117).

| Tag | XPath | Meaning |
|---|---|---|
| `<env>` | `/turn/env` | [Working directory, Git status indicator, platform, date and optional Git snapshot](../../angela/internal/agent/templates/coder.md.tpl#L162-L172), all prose. Other agents can use a [shorter version](../../angela/internal/agent/templates/general.md.tpl#L20-L26). |
| `<lsp>` | `/turn/lsp` | [Conditional language-server guidance](../../angela/internal/agent/templates/coder.md.tpl#L174-L180) if the configuration has servers, not diagnostic records. |
| `<available_skills>` | `/turn/available_skills` | Catalog inserted when the rendered catalog string is nonempty. |
| `<skill>` | `/turn/available_skills/skill` | One model-invocable entry. No full instructions here. |
| `<name>` | `/turn/available_skills/skill/name` | Catalog skill identifier. |
| `<description>` | `/turn/available_skills/skill/description` | When the skill is relevant. |
| `<location>` | `/turn/available_skills/skill/location` | Read target, not an invocation. |
| `<type>` | `/turn/available_skills/skill/type` | Only for built-ins, with the value `builtin`. |
| `<skills_usage>` | `/turn/available_skills/following-sibling::skills_usage` | [Sibling instructions](../../angela/internal/agent/templates/coder.md.tpl#L181-L203). Literal references to tag names in the Markdown are not nested catalog nodes. |
| `<project_context>` | `/turn/project_context` | Project context group when files are available. |
| `<user_preferences>` | `/turn/user_preferences` | Global personal context group when files are available. Its name does not imply user-message placement. |
| `<file path="…">` | `/turn/project_context/file/@path`, `/turn/user_preferences/file/@path` | [Repeated context files](../../angela/internal/agent/prompt/templates/context_files.md.tpl#L1-L23), with paths and bodies interpolated by the template. |
| `<mcp-instructions>` | `/turn/mcp-instructions` | [Connected servers' nonempty initialization instructions](../../angela/internal/agent/agent.go#L109-L126) joined in one system suffix, without a child element per server. |

```xml
<turn>
  <env>Working directory: /work/catalog
Is directory a git repo: yes
Platform: linux
Today's date: 12/27/2026</env>
  <lsp>Diagnostics (lint/typecheck) included in tool output.</lsp>
  <available_skills>
    <skill>
      <name>jq</name>
      <description>Query JSON.</description>
      <location>angela://skills/jq/SKILL.md</location>
      <type>builtin</type>
    </skill>
    <skill>
      <name>review-tests</name>
      <description>Explain test failures.</description>
      <location>/work/skills/review-tests/SKILL.md</location>
    </skill>
  </available_skills>
  <skills_usage>Read the exact &lt;location&gt; from &lt;available_skills&gt;.</skills_usage>
  <project_context><file path="/work/catalog/AGENTS.md">Use the local test runner.</file></project_context>
  <user_preferences><file path="/home/dev/ANGELA.md">Keep replies concise.</file></user_preferences>
  <mcp-instructions>Use the issue server for project tickets.</mcp-instructions>
</turn>
```

[Prompt data preparation](../../angela/internal/agent/prompt/prompt.go#L248-L323) loads project and global paths separately, discovers skills, deduplicates and filters before rendering. [The catalog writer](../../angela/internal/skills/skills.go#L265-L290) skips entries with model invocation disabled after opening the container, so a nonempty input list can produce an empty catalog. [File loading](../../angela/internal/agent/prompt/prompt.go#L157-L179) and [template execution](../../angela/internal/agent/prompt/prompt.go#L120-L155) do not guarantee XML-safe file contents. The [discovery log](../../angela/internal/agent/skills_usage.go#L105-L126) measures the XML, not a second injection.

## Specialist inputs and replay

### Side question

A [side question](../../angela/internal/agent/side_question.go#L15-L65) borrows visible history and the host's formal tools, but disables tool execution and does not append the exchange to main history. [Its policy](../../angela/internal/agent/side_question.go#L83-L93) is wrapped and [prepended with two newlines](../../angela/internal/agent/resolved.go#L69-L91) to the question **in the same final user prompt**. `/turn/system-reminder/following-sibling::text()[normalize-space()]` selects the question, not a child of the policy.

```xml
<turn><system-reminder>The user is asking a side question ... Do not call any tools.</system-reminder>

What does that diagnostic mean?</turn>
```

### Translation helper

[Automatic translation](../../angela/internal/agent/translate.go#L15-L68) considers nonblank typed user text, excluding generated text, summaries, shell commands, recognized reminders, interrupted resumes and skill invocations. On success the working-language text replaces the prompt and stored text, with the original retained separately. [Replies](../../angela/internal/agent/translate.go#L70-L95) can be translated in the opposite direction. The coding model does **not** receive the translator's request wrapper merely because translation ran. The [explicitly dispatched translation agent](../../angela/internal/agent/resolved.go#L159-L171) has a [distinct plain-text contract](../../angela/internal/agent/templates/translate.md.tpl#L1-L10).

| Tag or field | XPath | Meaning |
|---|---|---|
| `<context>` | `/turn/context` | Optional separate user message containing escaped glossary or owner-summary text before replayed translation pairs, if it fits. |
| `<request>` | `/turn/request` | A translator user message, even when translating an assistant reply. |
| `speaker` | `/turn/request/@speaker` | `user` for communication language to working language, `assistant` for the reverse. It describes the original speaker, not the API role. |
| `source`, `target` | `/turn/request/@source`, `/turn/request/@target` | Escaped language labels for this direction. |
| `<input>` | `/turn/request/input` | Direct child containing text in CDATA. The renderer splits literal CDATA terminators. CDATA is not another element. |
| `<translation>` | `/turn/translation` | Text-mode answer, also reconstructed as a separate **assistant** message in translator history. Not a request child. |

The fixture groups optional context, a completed user/assistant pair, and a new user-role request translating an assistant reply. `/turn/request[@speaker='assistant']/input` selects that last source, including the literal `]]>` sequence.

```xml
<turn>
  <context>Catalog &amp; inventory terminology.</context>
  <request speaker="user" source="French" target="English">
    <input><![CDATA[Où est le test ?]]></input>
  </request>
  <translation>Where is the test?</translation>
  <request speaker="assistant" source="English" target="French">
    <input><![CDATA[Look for ]]]]><![CDATA[> in the fixture.]]></input>
  </request>
</turn>
```

See [rendering](../../angela/internal/agent/translation_history.go#L17-L29), [role reconstruction](../../angela/internal/agent/translation_history.go#L43-L77), [history selection](../../angela/internal/agent/translation_history.go#L127-L168), [request preparation](../../angela/internal/agent/translation_request.go#L66-L103) and [streaming and extraction](../../angela/internal/agent/translation_request.go#L207-L245). Replayed translation bodies are concatenated, not generally escaped. The [translator's own compaction](../../angela/internal/agent/translation_compact.go#L126-L151) asks in prose for a bilingual glossary and [extracts a summary](../../angela/internal/agent/translation_compact.go#L256-L269) before reuse as context.

[Question labels and answers](../../angela/internal/agent/translation_question.go#L42-L98) can instead use a JSON array **inside the same input text** and an [object response with a translations array](../../angela/internal/agent/translation_request.go#L273-L312). That is not an XML list of translation elements. [Proposal previews and rejection reasons](../../angela/internal/agent/translation_proposal.go#L26-L45) use the text translation path.

### Title generation and other one-off requests

The [title builder](../../angela/internal/agent/title.go#L288-L331) appends a real whitespace-only `<think>` pair to the title helper's [user prompt](../../angela/internal/agent/title.go#L349-L366), after the content and any title guidance. `/turn/think[not(normalize-space())]` selects it. It is not a transcript of reasoning or a wrapper on the main request.

```xml
<turn>Generate a concise title for the following content:

Explain the failing test.
 <think>

</think></turn>
```

The [commit helper](../../angela/internal/agent/commit.go#L34-L51) and [change-description helper](../../angela/internal/agent/describe.go#L33-L54) supply prose and change text. [Agent generation](../../angela/internal/agent/generate.go#L57) uses a quoted description. Static output-format instructions do not establish more user fields.

## A real formatter without confirmed session delivery

**Do not count `channel` as a user-turn tag in this checkout.** The MCP transport [intercepts notifications](../../angela/internal/agent/tools/mcp/channel.go#L299-L318), checks [explicit opt-in](../../angela/internal/agent/tools/mcp/init.go#L625-L626) and [server capability](../../angela/internal/agent/tools/mcp/init.go#L1388-L1401), and [publishes a rendered event](../../angela/internal/agent/tools/mcp/channel.go#L171-L187). But [the shared subscriber filters out channel events](../../angela/internal/agent/tools/mcp/init.go#L321-L342) because they lack session identity. The [application subscribes to that filtered stream](../../angela/internal/app/app.go#L745-L754). No production path delivering the event to a session was identified. This is an event fixture only, with no asserted model role or enclosing reminder.

| Tag or field | XPath | Meaning |
|---|---|---|
| `<channel>` | `/turn/channel` | Fixed element name. The event's `content` is XML character data, not nested elements. |
| `source` | `/turn/channel/@source` | Client-supplied configured server name. Not replaceable through `meta`. |
| Additional attributes | `/turn/channel/@*[name() != 'source']` | Optional accepted `meta` entries, emitted in sorted key order after `source`. No `meta` child. |

```xml
<turn><channel source="builds" job_id="42" stage="test &amp; lint">Expected &lt;ok&gt;.</channel></turn>
```

The [parser](../../angela/internal/agent/tools/mcp/channel.go#L37-L109) rejects unknown fields and empty or over-64-KiB bodies. It retains at most 32 metadata entries, with values up to 1,024 bytes and keys matching `^[A-Za-z_][A-Za-z0-9_]*$` except `source`, `xmlns` and `xml`. The [XML encoder](../../angela/internal/agent/tools/mcp/channel.go#L111-L142) escapes attributes and body. This stronger escaping and the existence of a formatter do not establish delivery or authorization.
