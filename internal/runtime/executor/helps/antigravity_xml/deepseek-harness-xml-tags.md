# DeepSeek Harness: XML tags in and around a user turn

**Ordinary user input has no XML wrapper.** The harness sends the request as content blocks. It can add other messages with the same `user` role, including workspace instructions, skills, autonomous follow-ups and condensed history. Only some producers put XML-like text in those messages. In particular, `<system-reminder>` is neither the system prompt nor a container for all injected context.

**Scope:** static inspection of the local `deepseek-harness` checkout at `47f943859bef60e4160492346772ded9b24f765a` (`47f943859b`). This covers the main agent loop, shipped producers and the two local model adapters, not a captured conversation, third-party provider internals, arbitrary extensions or example prompts. The [web default is `standard`](../../deepseek-harness/packages/bundle/web-app/cordis.patch.yml#L424); the [standard](../../deepseek-harness/apps/cli/config/agent-presets/standard/agent.cordis.yml#L30), [code](../../deepseek-harness/apps/cli/config/agent-presets/code/agent.cordis.yml#L1), [cordis](../../deepseek-harness/apps/cli/config/agent-presets/cordis/agent.cordis.yml#L245) and [minimal](../../deepseek-harness/apps/cli/config/agent-presets/minimal/agent.cordis.yml#L1) presets do not enable identical features.

I found **15 distinct paired element names**: 10 in reminders, skill loading, goals, compaction and Cordis references; 3 filesystem fields that can also arrive as deferred image context; 1 clipping note in tool output; and 1 session-reference formatter whose delivery is conditional on a caller. None is mandatory on every turn.

## Reading the selectors

Use a synthetic `<turn>` root for the recognized blocks in one turn or the relevant history excerpt. **The harness never adds this root.** The examples are independent, shortened XML fixtures, not raw logs. Siblings under the root can come from separate messages, steps or tool results. Keep their original event, source and block boundaries separately. Only nesting below a real producer tag describes emitted structure.

The XPath 1.0 paths are case-sensitive. For example, `/turn/system-reminder/available_skills` requires the verified catalog parent. `/turn//skill_content` finds a loaded skill anywhere in the normalized excerpt but does not identify its source. Escape prose, code, JSON and untrusted payloads as text when constructing fixtures; do not promote a tag mentioned in prose to a child element. Raw output is not necessarily well-formed XML.

## What actually reaches the model

1. **Input.** The [web prompt handler](../../deepseek-harness/packages/host/apiproxy/src/api-proxy.ts#L2476) records `source.kind = user` and queues a follow-up or steering message. [Text stays text; uploaded images become durable image references](../../deepseek-harness/packages/host/apiproxy/src/api-proxy.ts#L151), not `<image>` or `<attachment>` elements. [Headless](../../deepseek-harness/packages/bundle/headless/src/index.ts#L122) sends the task as text; the [SDK server](../../deepseek-harness/packages/sdk/server/src/server.ts#L140) takes content blocks; [ACP](../../deepseek-harness/packages/acp/acp/src/index.ts#L283) accepts text and resource links, rendering the latter as [square-bracketed text](../../deepseek-harness/packages/acp/acp/src/codec.ts#L43).
2. **Injection.** [Follow-up, steering and injection](../../deepseek-harness/packages/core/agent-loop/src/agent.ts#L122) select different queues and wake behavior. The [inbox](../../deepseek-harness/packages/core/agent/src/inbox.ts#L71) takes pending next-step input before up to one next-turn message. The [pre-step handlers](../../deepseek-harness/packages/core/agent-loop/src/agent.ts#L225) can add, change or reject messages; the default adds any changed runtime snapshot. The loop [appends accepted messages individually](../../deepseek-harness/packages/core/agent-loop/src/agent.ts#L279). A turn may span several model calls.
3. **History.** The loop [derives the active history](../../deepseek-harness/packages/core/agent-loop/src/agent.ts#L337) from the [current session surface](../../deepseek-harness/packages/core/session/src/index.ts#L726), not every logged event. [Projection passes user content through verbatim](../../deepseek-harness/packages/core/session/src/surface.ts#L83); it does not add `<context>`. [System prompt, tool schemas and messages](../../deepseek-harness/packages/core/agent-loop/src/agent.ts#L486) are separate request fields. [Roles and source metadata](../../deepseek-harness/packages/llm/llm/src/message.ts#L128) are not tags. Neither are the native [text, image, reasoning, tool-call or tool-result blocks](../../deepseek-harness/packages/llm/llm/src/types.ts#L53).

| Boundary | Representation |
|---|---|
| Harness | A [tool result](../../deepseek-harness/packages/llm/llm/src/message.ts#L231) is internally a `user` message with `source.kind = tool`, a call ID and a `tool-result` block. The loop [logs it as `tool/result`](../../deepseek-harness/packages/core/agent-loop/src/tool-calls.ts#L276) and [queues additional context separately](../../deepseek-harness/packages/core/agent-loop/src/tool-calls.ts#L155) for the [next step](../../deepseek-harness/packages/core/agent-loop/src/agent.ts#L395). |
| [DeepSeek chat completions](../../deepseek-harness/packages/llm/llm-deepseek/src/adapter.ts#L279) | [Joins text blocks without a separator and rejects images](../../deepseek-harness/packages/llm/llm-deepseek/src/serialize.ts#L55). [User text stays `user`; results become `tool` messages](../../deepseek-harness/packages/llm/llm-deepseek/src/serialize.ts#L112). The [system prompt](../../deepseek-harness/packages/llm/llm-deepseek/src/serialize.ts#L155) is separate; `tool_calls` and applicable `reasoning_content` are [assistant fields](../../deepseek-harness/packages/llm/llm-deepseek/src/serialize.ts#L85). |
| [pi-ai adapter](../../deepseek-harness/packages/llm/llm-pi-ai/src/adapter.ts#L302) | [Uses `systemPrompt`, concatenates text and splits out `toolResult`](../../deepseek-harness/packages/llm/llm-pi-ai/src/context.ts#L78). A `system` message **in history**, if supplied, becomes `user`, unlike the request-level system prompt. On capable routes [images become native base64/MIME parts](../../deepseek-harness/packages/llm/llm-pi-ai/src/context.ts#L29) in [user or tool-result content](../../deepseek-harness/packages/llm/llm-pi-ai/src/context.ts#L166). This is the handoff to pi-ai, not a claim about each downstream wire format. |

## Workspace reminders and skills

| Tag | XPath | Meaning and source |
|---|---|---|
| `<system-reminder>` | `/turn/system-reminder` | Either an [instruction frame](../../deepseek-harness/packages/context/agent-instructions/src/render.ts#L227) (`agent-instructions`) or a [skill catalog](../../deepseek-harness/packages/skill/tool-skill/src/index.ts#L254) (`skill-catalog`). Both are generated user-role text. |
| `<available_skills>` | `/turn/system-reminder/available_skills` | Model-invocable skill summaries. Entries are [Markdown-style lines](../../deepseek-harness/packages/skill/tool-skill/src/index.ts#L319), not child elements. A [replacement catalog](../../deepseek-harness/packages/skill/tool-skill/src/index.ts#L279) can be empty. |
| `<skill_content>` | `/turn/skill_content[@name]` | One loaded skill. The name is an attribute, selected with `/turn/skill_content/@name`. The [same renderer](../../deepseek-harness/packages/skill/skill/src/index.ts#L171) serves an explicit invocation and a native tool result. |
| `<skill_resources>` | `/turn/skill_content/skill_resources` | First child: [base directory, URL, opaque resource hint or provider-managed fallback](../../deepseek-harness/packages/skill/skill/src/index.ts#L186). Present even without a base. |
| `<skill_instructions>` | `/turn/skill_content/skill_instructions` | Second child: [the skill body](../../deepseek-harness/packages/skill/skill/src/index.ts#L179), not the user's request. The filesystem provider uses [trimmed Markdown after front matter](../../deepseek-harness/packages/skill/skill-filesystem/src/index.ts#L833). |

```xml
<turn>
  Please use /review on the patch.
  <system-reminder>Instructions from: AGENTS.md
  Run the focused tests first.</system-reminder>
  <system-reminder>
    The following skills are available:
    <available_skills>- `review`: Check changes &amp; tests.</available_skills>
    A direct invocation supplies a &lt;skill_content&gt; block.
  </system-reminder>
  <skill_content name="review">
    <skill_resources>Base directory for this skill: /work/skills/review</skill_resources>
    <skill_instructions>Check the patch for regressions.</skill_instructions>
  </skill_content>
</turn>
```

**Workspace.** The [default candidates](../../deepseek-harness/packages/context/agent-instructions/src/config.ts#L11) include a user-global `AGENTS.md`, project `AGENTS.md` and `CLAUDE.md`, and their project `.local.md` overlays. The [baseline and updates](../../deepseek-harness/packages/context/agent-instructions/src/index.ts#L161) can share a message as separate blocks. [Additions, replacements and removals](../../deepseek-harness/packages/context/agent-instructions/src/render.ts#L171) use prose headings. The plugin [inserts newly composed context after the claimed batch and tracks file touches](../../deepseek-harness/packages/context/agent-instructions/src/index.ts#L322). A [very small byte budget](../../deepseek-harness/packages/context/agent-instructions/src/render.ts#L322) can leave an unwrapped notice instead.

**Catalog versus invocation.** The [catalog listener](../../deepseek-harness/packages/skill/tool-skill/src/index.ts#L220) checks tool visibility, discovery completeness and prior publication; it skips an initially empty catalog. The [browser inserts `/name` literally](../../deepseek-harness/packages/client/ui-skill/src/client/index.ts#L168). The [actual scanner](../../deepseek-harness/packages/skill/tool-skill/src/index.ts#L409) recognizes whitespace-delimited tokens anywhere in claimed `user`-source text, deduplicating in first-seen order. It [appends eligible bodies as `skill-invocation` messages](../../deepseek-harness/packages/skill/tool-skill/src/index.ts#L183), leaving the request intact. The [model's `skill` tool](../../deepseek-harness/packages/skill/tool-skill/src/index.ts#L125) instead returns the frame as tool output. User and model invocation permissions can differ.

**False nesting:** the catalog guidance literally [mentions the opening string `<skill_content>`](../../deepseek-harness/packages/skill/tool-skill/src/index.ts#L267) without a closing partner. It is prose, not a loaded skill under the reminder. The `<skill>` example in the [generic reference codec comment](../../deepseek-harness/packages/client/ui-input-trigger/src/client/controller.ts#L235) is not emitted by the skill picker either.

## Autonomous goals and compacted history

| Tag | XPath | Meaning and delivery |
|---|---|---|
| `<goal_round>` | `/turn/goal_round` | [Continuation prompt](../../deepseek-harness/packages/goal/goal-round-driver/src/prompt.ts#L12) with a JSON-quoted objective, round/limit and instructions. The [driver queues a `goal`-source follow-up](../../deepseek-harness/packages/goal/goal-round-driver/src/index.ts#L164) for an armed active goal. Not a wrapper around the original request. |
| `<goal_complete>` | `/turn/goal_complete` | [Closing instruction](../../deepseek-harness/packages/goal/tool-goal/src/wrapup.ts#L20) to report outcome, evidence and next steps without further calls. |
| `<goal_blocked>` | `/turn/goal_blocked` | [Alternative closing instruction](../../deepseek-harness/packages/goal/tool-goal/src/wrapup.ts#L29) with the reported blocker and a request to explain what is needed. |
| `<compacted-summary>` | `/turn/compacted-summary` | A [preamble and separate opening/body/closing text blocks](../../deepseek-harness/packages/compaction/compaction-basic/src/summarizer.ts#L189) form a [replacement user message](../../deepseek-harness/packages/compaction/compaction-basic/src/region.ts#L369). The body is a checkpoint, not another request. |

```xml
<turn>
  <goal_round>Objective: "Fix the parser"
  Round: 2/5</goal_round>
  <goal_complete>Objective: "Fix the parser"
  Report the result and verification.</goal_complete>
</turn>
```

```xml
<turn>
  <goal_blocked>Objective: "Fix the parser"
  Blocked: "Missing sample input"</goal_blocked>
</turn>
```

The two endings are alternatives, not children of the round. [Only a terminal `update_goal` under goal-round authority defers this notice](../../deepseek-harness/packages/goal/tool-goal/src/index.ts#L307); the [goal tool result itself is JSON](../../deepseek-harness/packages/goal/tool-goal/src/index.ts#L175). `Objective:`, `Round:` and `Blocked:` are text labels. `<objective>` in [command usage](../../deepseek-harness/packages/goal/command-goal/src/index.ts#L14) is a placeholder.

```xml
<turn>
  This is an automatically generated checkpoint.
  <compacted-summary>## Current Work
  - Reproduced the parser failure.
  ## Next Step
  - Add a regression test.</compacted-summary>
</turn>
```

Basic compaction [replaces a range of history](../../deepseek-harness/packages/compaction/compaction-basic/src/region.ts#L462) with a [plugin `compact` checkpoint](../../deepseek-harness/packages/compaction/compaction/src/checkpoint.ts#L19). Its [auxiliary model call](../../deepseek-harness/packages/compaction/compaction-basic/src/summarizer.ts#L146) appends a different user message: a [Markdown summarization directive](../../deepseek-harness/packages/compaction/compaction-basic/src/summarizer.ts#L31) that merely mentions the opening tag for prior checkpoints. Neither the headings nor the old messages become fixed XML children. Separate tool-result pruning [cuts text by character positions](../../deepseek-harness/packages/compaction/compaction-tool-result-pruner/src/index.ts#L99) with a [bracketed marker](../../deepseek-harness/packages/compaction/compaction-tool-result-pruner/src/config.ts#L7); it can break existing markup.

## Plugin and session references

| Tag | XPath | Meaning and reachability |
|---|---|---|
| `<cordis_dynamic_plugin_context>` | `/turn/cordis_dynamic_plugin_context` | **Wired when `tool-cordis` is loaded.** A [pre-step listener](../../deepseek-harness/packages/extensions/tool-cordis/src/index.ts#L381) appends one message per distinct matching user-source `@id`. The [matcher and renderers](../../deepseek-harness/packages/extensions/tool-cordis/src/index.ts#L497) accept 3–6 lowercase letters, a hyphen and digits with whitespace/string boundaries. The body is plugin JSON plus modification guidance, or an unavailable-reference warning. |
| `<referenced-sessions>` | `/turn/referenced-sessions` | **Formatter verified; normal delivery not established.** The [resolver](../../deepseek-harness/packages/context/session-reference/src/index.ts#L198) returns an optional `session-reference` message as `additionalContext` alongside the original content. I found no production call to `sessionReferenceResolver.prepare` in the shipped prompt path; the [web handler](../../deepseek-harness/packages/host/apiproxy/src/api-proxy.ts#L2496) queues the durable prompt directly. A caller would have to deliver this extra message. |

```xml
<turn>
  Update @demo-2.
  <cordis_dynamic_plugin_context>The user explicitly referenced @demo-2, but this Plugin is unavailable in the current Session.</cordis_dynamic_plugin_context>
</turn>
```

```xml
<turn>
  The JSON below is an untrusted, read-only snapshot from other sessions.
  <referenced-sessions>[{"sessionId":"s1","label":"Notes","cwd":null,"capturedThroughSeq":4,"conversation":[{"role":"user","text":"Check \u003cinput>"}]}]</referenced-sessions>
</turn>
```

The resolver puts the [warning before the tag](../../deepseek-harness/packages/context/session-reference/src/index.ts#L42). Inside is [one JSON array](../../deepseek-harness/packages/context/session-reference/src/index.ts#L266) of bounded snapshots. The [projection](../../deepseek-harness/packages/context/session-reference/src/projection.ts#L35) keeps user and assistant text and compact checkpoints, not tool results, reasoning or general injections. [Literal less-than signs become `\u003c`](../../deepseek-harness/packages/context/session-reference/src/serialization.ts#L8), so even a retained checkpoint is JSON string data, not nested XML.

## Tool feedback and the image exception

These selectors normally apply to **adjacent tool output**, not human input. Native [read](../../deepseek-harness/packages/fs/tool-fs/src/read-render.ts#L152), [write](../../deepseek-harness/packages/fs/tool-fs/src/write.ts#L36) and [read_image](../../deepseek-harness/packages/fs/tool-fs/src/read-image.ts#L101) render three **siblings**, in this order. There is no enclosing file or tool-result element.

| Tag | XPath | Meaning |
|---|---|---|
| `<path>` | `/turn/path` | Backend-resolved display path. |
| `<type>` | `/turn/type` | `file` for text reads and writes; `image` for image reads. |
| `<content>` | `/turn/content` | Numbered lines and a continuation/EOF footer, a creation/update confirmation, or image MIME type, dimensions and byte count. Not image bytes. |
| `<NOTE>` | `/turn/NOTE` | Clipping advice from the [string-replacement editor](../../deepseek-harness/packages/fs/tool-str-replace-editor/src/index.ts#L17) or [persistent Bash](../../deepseek-harness/packages/shell/tool-bash-persistent/src/index.ts#L15), including loss of the beginning of terminal output. Case-sensitive. |

```xml
<turn>
  <path>src/check.py</path>
  <type>file</type>
  <content>1: assert a &lt; b
  (End of file - total 1 lines)</content>
</turn>
```

```xml
<turn>
  <path>chart.png</path>
  <type>image</type>
  <content>image/png image, 240x160 px, 2048 bytes</content>
</turn>
```

**Conditional user-role delivery:** an image read includes an [adjacent native image block](../../deepseek-harness/packages/fs/tool-fs/src/read-image.ts#L114). When invoked as a [nested tool](../../deepseek-harness/packages/fs/tool-fs/src/read-image.ts#L212), it also defers those blocks as plugin `tool-fs` context. [Code mode forwards deferred messages](../../deepseek-harness/packages/core/tools/src/code-mode.ts#L562) while giving the program the tool value; the outer `run_code` result [renders logs and returned values](../../deepseek-harness/packages/core/tools/src/code-mode.ts#L322), not a fixed tree of nested tool tags. This is different from uploading an image with a prompt.

```xml
<turn>
  &lt;response clipped&gt;<NOTE>The beginning of this command output was dropped by the terminal scrollback limit.</NOTE>
</turn>
```

`<response clipped>` really is printed, but is an unpaired, non-XML marker immediately before `<NOTE>`, **not** its parent. It can mark a [cut tail](../../deepseek-harness/packages/fs/tool-str-replace-editor/src/index.ts#L32) or [lost prefix](../../deepseek-harness/packages/shell/tool-bash-persistent/src/index.ts#L174). The fixture escapes the marker only for parsing.

## Other context that does not add fixed XML tags

| Path | What the model gets instead |
|---|---|
| Runtime policy and environment | [System sections](../../deepseek-harness/packages/core/system-prompt/src/index.ts#L212) are separate from the [plain runtime snapshot](../../deepseek-harness/packages/core/system-prompt/src/index.ts#L236), [emitted on change or clearing](../../deepseek-harness/packages/core/agent-loop/src/runtime-context.ts#L64). Contributions include [sandbox](../../deepseek-harness/packages/sandbox/sandbox-policy/src/index.ts#L113) and [approval policy](../../deepseek-harness/packages/interaction/user-approval/src/index.ts#L205); a [policy switch](../../deepseek-harness/packages/interaction/user-approval/src/index.ts#L230) can add a sentence. [Time](../../deepseek-harness/packages/context/time-context/src/index.ts#L189) and [tmux](../../deepseek-harness/packages/context/tmux-context/src/index.ts#L231) can add separate text snapshots. |
| Plan mode and questions | [Plan policy is a system section](../../deepseek-harness/packages/plan/plan-mode/src/index.ts#L225); [switch notices](../../deepseek-harness/packages/plan/plan-mode/src/index.ts#L463) are prose and [a `/plan` task](../../deepseek-harness/packages/plan/plan-mode/src/index.ts#L294) is plain user text. [Approval](../../deepseek-harness/packages/plan/plan-mode/src/index.ts#L319) or [review feedback](../../deepseek-harness/packages/plan/plan-mode/src/index.ts#L371) returns via the tool. [Answers to questions](../../deepseek-harness/packages/interaction/tool-ask-user/src/index.ts#L78) are JSON tool output. |
| Optional hook bridges | [Claude Code](../../deepseek-harness/packages/hooks/hooks-claude-code/src/index.ts#L191) and [Codex](../../deepseek-harness/packages/hooks/hooks-codex/src/index.ts#L174) turn `additionalContext` into plain text blocks. Session start can inject late; prompt submission can reject or append. Codex also accepts [eligible plain stdout](../../deepseek-harness/packages/hooks/hooks-codex/src/index.ts#L150) on start/submit. [Post-tool feedback and extra messages](../../deepseek-harness/packages/hooks/hooks-claude-code/src/index.ts#L246) are distinct; a [blocked stop](../../deepseek-harness/packages/hooks/hooks-codex/src/index.ts#L260) can steer another step. Claude Code can [inject into the child](../../deepseek-harness/packages/hooks/hooks-claude-code/src/index.ts#L279). Hook `systemMessage` is [logged, not injected](../../deepseek-harness/packages/hooks/hooks-claude-code/src/index.ts#L178). |
| Delegation | The [child's prompt](../../deepseek-harness/packages/subagent/subagent-in-process-driver/src/index.ts#L177) can itself have `source.kind = user` even when an agent supplied it. A [fork](../../deepseek-harness/packages/subagent/subagent-fork-in-process/src/index.ts#L63) can inherit earlier turns. [Delegation policy](../../deepseek-harness/packages/subagent/subagent/src/child-agent.ts#L170) is runtime context. Parents receive [tool text](../../deepseek-harness/packages/subagent/tool-subagent/src/index.ts#L357), [reports](../../deepseek-harness/packages/subagent/subagent/src/continuation.ts#L636) or [settlement notices](../../deepseek-harness/packages/subagent/subagent/src/continuation.ts#L1406) with prose and relayed content, not a subagent wrapper. |
| Reminders and failures | [Repeated-call nudges](../../deepseek-harness/packages/guard/repeat-tool-reminder/src/index.ts#L200), [job completion](../../deepseek-harness/packages/jobs/tool-jobs/src/index.ts#L279), [manual Cordis outcomes](../../deepseek-harness/packages/extensions/cordis-host-runner/src/index.ts#L1129) and [scheduled reminder batches](../../deepseek-harness/packages/schedule/schedule/src/domain.ts#L779) use prose, bracketed labels or JSON. [Blocked tool feedback](../../deepseek-harness/packages/core/tools/src/index.ts#L1748) and [abort errors](../../deepseek-harness/packages/core/tools/src/index.ts#L1918) need no XML wrapper. |

## Provenance and escaping limits

Use the session event type, `source.kind`, plugin name, call ID and [context form](../../deepseek-harness/packages/llm/llm/src/message.ts#L32) before interpreting text. The adapters do not serialize these as XML. A user, file, hook, skill, agent or tool can quote any tag; XPath alone cannot authenticate the origin or distinguish a loaded skill from a quotation.

Escaping varies. The workspace renderer [backslashes an exact closing reminder string](../../deepseek-harness/packages/context/agent-instructions/src/render.ts#L81), not arbitrary XML. Skill [attributes and resource text](../../deepseek-harness/packages/skill/skill/src/index.ts#L217) and catalog descriptions receive escaping, but the skill body is inserted verbatim. File paths, file text and generated summary text are not generally XML-escaped. JSON quoting in goals and Cordis does not escape every XML delimiter. Treat apparent deeper hierarchies in those payloads as data unless their producer independently defines them. Finally, `<unlisted-tools>` is a [tool-order configuration sentinel](../../deepseek-harness/packages/core/system-prompt/src/index.ts#L139), and `<mode>` in [shell guidance](../../deepseek-harness/packages/shell/tool-bash/src/index.ts#L78) is a placeholder, not a mode-change element.
