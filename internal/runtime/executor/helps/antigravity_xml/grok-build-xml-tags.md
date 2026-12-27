# Grok Build: XML tags in and around a user turn

**Ordinary input goes in `<user_query>`.** A slash skill can add `<skill_information>` immediately after it. File and editor context follow in one or more `<system-reminder>` blocks. Saved image paths can precede the query. Session instructions, notifications and tool feedback can reach the model in **other messages**, including messages with the user role. The role alone does not identify the human's words.

Scope: local Rust checkout `grok-build` at Git `2bdd1d6a6369de0e8c68132ea4539e9abd9e14a8` (the repository's [SOURCE_REV](../../grok-build/SOURCE_REV#L1) is a separate upstream marker). This is a source trace of the shell, agent, tools, chat state and request adapters, not a captured session or a schema for remote services. It covers built-in framing, not every tag that custom prompts, extensions, users, files or tools could supply.

## Reading the selectors

Grok Build concatenates **XML-like text**. For XPath 1.0, put the recognized blocks from the indicated item or group under a synthetic `<turn>` root. Grok Build does not send that root. `/turn/user_query` selects a top-level query; `/turn//user_query` also finds a query copied into history. Keep item boundaries, roles, origin and prompt index separately. Each fixture is independent; examples shorten the text and sometimes combine alternatives to test selectors, not to imply simultaneous delivery.

Preserve only known formatter boundaries. Escape literal data such as `x < y && z` as `x &lt; y &amp;&amp; z`, and quote attribute values safely. [Query text](../../grok-build/crates/codegen/xai-grok-shell/src/session/user_message.rs#L6), [skill arguments](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/skills/skill.rs#L53) and [file bodies](../../grok-build/crates/codegen/xai-grok-workspace/src/file_system/attach_file.rs#L84) are interpolated, not generally XML-escaped. [Rule files](../../grok-build/crates/codegen/xai-grok-agent/src/prompt/user_message.rs#L24) and [reminder helpers](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/reminders.rs#L3) neutralize particular delimiters only. [Large-prompt truncation](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/prompt_offload.rs#L340) can cut through markup. A literal tag in data is not proof of runtime origin or authority.

### Which input reaches the model?

The shell [echoes ACP blocks before parsing](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L959), [selects a conversation item by origin](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L1188), [adds images and commits it](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L1229), then [requests a sample](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L2966) from [prepared history](../../grok-build/crates/codegen/xai-chat-state/src/actor/request_builder.rs#L72). A UI transcript need not show the same text.

| Layer | Meaning for attribution |
|---|---|
| Internal items | [System, User, Assistant and ToolResult](../../grok-build/crates/codegen/xai-grok-sampling-types/src/conversation.rs#L71) are distinct. There is [no separate Developer role](../../grok-build/crates/codegen/xai-grok-sampling-types/src/conversation.rs#L1360). A product instruction can be system text or a user-role injection. |
| User metadata | [SyntheticReason](../../grok-build/crates/codegen/xai-grok-sampling-types/src/conversation.rs#L101) distinguishes many injections. The [constructors](../../grok-build/crates/codegen/xai-grok-sampling-types/src/conversation.rs#L974) store supplied text; they do **not** add XML. Even `Human` can cover the [startup prefix, direct Bash or goal setup](../../grok-build/crates/codegen/xai-grok-sampling-types/src/conversation.rs#L158). |
| API adapters | [Chat Completions](../../grok-build/crates/codegen/xai-grok-sampling-types/src/conversation/chat_completions.rs#L70) uses user and [tool](../../grok-build/crates/codegen/xai-grok-sampling-types/src/conversation/chat_completions.rs#L138) messages. [Responses](../../grok-build/crates/codegen/xai-grok-sampling-types/src/conversation/responses.rs#L194) uses messages and [function-call outputs](../../grok-build/crates/codegen/xai-grok-sampling-types/src/conversation/responses.rs#L243). The Messages adapter puts [tool-result blocks](../../grok-build/crates/codegen/xai-grok-sampling-types/src/conversation/messages.rs#L208) in a [user-role message](../../grok-build/crates/codegen/xai-grok-sampling-types/src/conversation/messages.rs#L157). None of these requires an XML tool-result envelope. |

## The submitted user item

[ACP `verbatim` defaults to false](../../grok-build/crates/codegen/xai-grok-shell/src/agent/mvp_agent/acp_agent.rs#L1198). The parser [joins text with spaces, separates images and processes resources](../../grok-build/crates/codegen/xai-grok-shell/src/session/prompt_parser.rs#L128). In verbatim mode it [skips the query wrapper](../../grok-build/crates/codegen/xai-grok-shell/src/session/prompt_parser.rs#L225); this does not disable all other context. Despite comments about query-last mode, the [assembler fixes `context_first` to false](../../grok-build/crates/codegen/xai-grok-shell/src/session/prompt_parser.rs#L55).

| Tag | XPath | Meaning |
|---|---|---|
| `<image_files>` | `/turn/image_files` | [Prepended paths](../../grok-build/crates/codegen/xai-grok-shell/src/session/image_describe.rs#L378) for persisted user images. A [numbered text list](../../grok-build/crates/codegen/xai-chat-state/src/compaction_image_context.rs#L161), not nested file elements or the image bytes. |
| `<user_query>` | `/turn/user_query` | [Formatted request](../../grok-build/crates/codegen/xai-grok-shell/src/session/user_message.rs#L6), possibly including a slash invocation, `@` reference or runtime-generated text. |
| `<skill_information>` | `/turn/skill_information` | [Loaded skill expansions](../../grok-build/crates/codegen/xai-grok-shell/src/session/slash_commands.rs#L1444). Absent when no body loads. The [original prompt blocks are retained](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L821). |
| `<skills_referenced>` | `/turn/skill_information/skills_referenced` | [Index deduplicated by name and path](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/skills/skill.rs#L102). Can include a failed reference if another body loaded. |
| `<skill>` | `/turn/skill_information/skills_referenced/skill[@name and @path]` | [Self-closing reference](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/skills/skill.rs#L118) to a skill file. |
| `<skill>` | `/turn/skill_information/skill[@name]` | [Instruction body](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/skills/skill.rs#L50), with optional `args`, after [substitution](../../grok-build/crates/codegen/xai-grok-shell/src/session/slash_commands.rs#L1475). Bodies are siblings of the index, not its children. |
| `<system-reminder>` | `/turn/system-reminder` | [Additional context after the query and skills](../../grok-build/crates/codegen/xai-grok-shell/src/session/prompt_parser.rs#L229). The same spelling also occurs outside this item. |

```xml
<turn>
  <image_files>1. /session/assets/plot.png</image_files>
  <user_query>/review plot</user_query>
  <skill_information>
    <skills_referenced><skill name="review" path="/skills/review/SKILL.md"/></skills_referenced>
    <skill name="review" args="plot">Check the axis labels.</skill>
  </skill_information>
  <system-reminder><image_compression_notice>Image 1 resized.</image_compression_notice></system-reminder>
</turn>
```

### Files, editor state and image notices

[Embedded resources come before resolved file mentions](../../grok-build/crates/codegen/xai-grok-shell/src/session/prompt_parser.rs#L221). Model-authored untrusted input [does not get local file expansion](../../grok-build/crates/codegen/xai-grok-shell/src/session/prompt_parser.rs#L128). Ordinary resource links are [numbered prose](../../grok-build/crates/codegen/xai-grok-shell/src/session/prompt_parser.rs#L329) in the editor/links reminder, separate from the attachments reminder. [Image normalization](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L369) appends separate notices; surviving images are also multimodal parts.

| Tag | XPath | Meaning |
|---|---|---|
| `<attached_files>` | `/turn/system-reminder/attached_files` | [Container](../../grok-build/crates/codegen/xai-grok-shell/src/session/prompt_parser.rs#L231) for the following file and diff elements. |
| `<file_contents>` | `/turn/system-reminder/attached_files/file_contents[@path]` | [Numbered file or range](../../grok-build/crates/codegen/xai-grok-workspace/src/file_system/attach_file.rs#L58): `isFullFile` or one-based `startLine` and `endLine`. [Embedded text](../../grok-build/crates/codegen/xai-grok-workspace/src/file_system/attach_file.rs#L128) uses the same name. |
| `<file_contents>` | `/turn/system-reminder/attached_files/file_contents[@type='binary']` | [Saved blob](../../grok-build/crates/codegen/xai-grok-workspace/src/file_system/attach_file.rs#L192): path, `mime_type` and byte `size`, no inline payload. |
| `<diff_contents>` | `/turn/system-reminder/attached_files/diff_contents[@path]` | [Embedded `text/x-diff`](../../grok-build/crates/codegen/xai-grok-workspace/src/file_system/attach_file.rs#L151), without line-number rewriting. Optional range. |
| `<focused_files>` | `/turn/system-reminder/focused_files` | [Visible editor files](../../grok-build/crates/codegen/xai-grok-shell/src/session/prompt_parser.rs#L351). |
| `<file>` | `/turn/system-reminder/focused_files/file[@path and @cursor_line and @cursor_column]` | [Focused path and cursor coordinates](../../grok-build/crates/codegen/xai-grok-shell/src/session/prompt_parser.rs#L385). |
| `<open_files>` | `/turn/system-reminder/open_files` | [Open but not visible](../../grok-build/crates/codegen/xai-grok-shell/src/session/prompt_parser.rs#L398); sibling of the focus list. |
| `<file>` | `/turn/system-reminder/open_files/file/@path` | [Path only](../../grok-build/crates/codegen/xai-grok-shell/src/session/prompt_parser.rs#L403); this selector returns the attribute. |
| `<image_compression_notice>` | `/turn/system-reminder/image_compression_notice` | [Re-encoded images](../../grok-build/crates/codegen/xai-grok-shell/src/session/image_normalize.rs#L231) retained under the cap. |
| `<image_re_encode_fallback>` | `/turn/system-reminder/image_re_encode_fallback` | [Original retained](../../grok-build/crates/codegen/xai-grok-shell/src/session/image_normalize.rs#L205) after re-encoding failed. |
| `<image_dropped_notice>` | `/turn/system-reminder/image_dropped_notice` | [Image omitted](../../grok-build/crates/codegen/xai-grok-shell/src/session/image_normalize.rs#L175); also possible after tool-image extraction. |

Text or diffs over [5,000 estimated tokens](../../grok-build/crates/codegen/xai-grok-workspace/src/file_system/attach_file.rs#L16) can become self-closing stubs with `skipped="true"` and `reason`. Select both with `/turn/system-reminder/attached_files/*[@skipped='true']`. For oversized embedded content the displayed path may point to a [saved copy](../../grok-build/crates/codegen/xai-grok-workspace/src/file_system/attach_file.rs#L174).

```xml
<turn>
  <user_query>Compare @a.rs:L2-L3 with the patch.</user_query>
  <system-reminder>
    <attached_files>
      <diff_contents path="a.rs">+if a &lt; b {}</diff_contents>
      <file_contents type="binary" path="/session/data.bin" mime_type="application/octet-stream" size="8"/>
      <file_contents path="large.txt" isFullFile="true" skipped="true" reason="file too large"/>
      <file_contents path="/repo/a.rs" startLine="2" endLine="3">2→let a = 1;
3→let b = 2;</file_contents>
    </attached_files>
  </system-reminder>
  <system-reminder>
    <focused_files><file path="a.rs" cursor_line="2" cursor_column="5"/></focused_files>
    <open_files><file path="b.rs"/></open_files>
  </system-reminder>
  <system-reminder><image_re_encode_fallback>Original kept.</image_re_encode_fallback></system-reminder>
  <system-reminder><image_dropped_notice>Invalid image omitted.</image_dropped_notice></system-reminder>
</turn>
```

## Startup and runtime-injected user items

The shell [starts with the system prompt and optional catalog reminder](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/session_setup.rs#L34), then [inserts the deferred prefix at index 1](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/session_setup.rs#L161) and optionally a separate project-instructions item. These are not children of the submitted query. [Custom templates can replace the prefix](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/prompt_build.rs#L542).

| Tag | XPath | Meaning |
|---|---|---|
| `<user_info>` | `/turn/user_info` | [Default environment prefix](../../grok-build/crates/codegen/xai-grok-shell/src/session/user_message.rs#L23): OS, shell, workspace path and local date as text. No default Git snapshot. |
| `<rules>` | `/turn/rules` | [Rules section](../../grok-build/crates/codegen/xai-grok-agent/src/prompt/user_message.rs#L43) after the environment. |
| `<always_applied_workspace_rules>` | `/turn/rules/always_applied_workspace_rules` | [Workspace group](../../grok-build/crates/codegen/xai-grok-agent/src/prompt/user_message.rs#L53) with a `description` attribute. |
| `<always_applied_workspace_rule>` | `/turn/rules/always_applied_workspace_rules/always_applied_workspace_rule[@name]` | [One file's instructions](../../grok-build/crates/codegen/xai-grok-agent/src/prompt/user_message.rs#L61); `name` is the source path. |
| `<user_rules>` | `/turn/rules/user_rules` | [User-scope group](../../grok-build/crates/codegen/xai-grok-agent/src/prompt/user_message.rs#L74), also with `description`. |
| `<user_rule>` | `/turn/rules/user_rules/user_rule` | Individual rule. Can be [product-authored](../../grok-build/crates/codegen/xai-grok-agent/src/prompt/user_message.rs#L180), not necessarily supplied by the user. |
| `<system-reminder>` | `/turn//system-reminder` | [Default hyphenated wrapper](../../grok-build/crates/codegen/xai-grok-tools/src/reminders/mod.rs#L25). Often a [separate synthetic User item](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/reminders.rs#L548); also used inside prompts and tool outputs. |
| `<system_reminder>` | `/turn/system_reminder` | **Underscore**: a real [repetition warning](../../grok-build/crates/codegen/xai-grok-sampler/src/doom_loop_recovery.rs#L23) appended to the [sampler retry request](../../grok-build/crates/codegen/xai-grok-sampler/src/doom_loop_recovery.rs#L545) after failed items. Not the normal shell spelling. |

[Built-in plan profiles](../../grok-build/crates/codegen/xai-grok-agent/src/config.rs#L1358) put discovered rules and synthetic verification guidance in the [legacy prefix](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/prompt_build.rs#L558). Other legacy profiles still get the built-in prose rule; [project files can instead arrive](../../grok-build/crates/codegen/xai-grok-agent/src/prompt/context.rs#L208) in `<system-reminder>` with [Markdown `## From:` headings](../../grok-build/crates/codegen/xai-grok-agent/src/prompt/agents_md.rs#L389). The built-in profile choice is distinct from switching plan mode mid-session.

```xml
<turn>
  <user_info>OS Version: linux
Shell: /bin/sh
Workspace Path: /repo
Today's date: 2026-12-27</user_info>
  <rules>
    <always_applied_workspace_rules description="Workspace rules">
      <always_applied_workspace_rule name="/repo/AGENTS.md">Run tests.</always_applied_workspace_rule>
    </always_applied_workspace_rules>
    <user_rules description="User rules"><user_rule>Be direct.</user_rule></user_rules>
  </rules>
  <system-reminder>Available skills: review</system-reminder>
  <system_reminder>Avoid excessive repetition.</system_reminder>
</turn>
```

### What can trigger a reminder or an unwrapped user item?

| Source | Model-facing behavior |
|---|---|
| Turn boundary | [MCP availability, date rollover, plan state, fork/resume notices, completions and workflow status](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L1124) can precede the submitted item. [Plan entry, re-entry, refresh and exit](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/session_mode.rs#L203) use `<system-reminder>`, not a plan-specific XML schema. |
| Catalog and in-turn changes | [Skills and workflows](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/session_setup.rs#L73) normally use a text listing. [Deferred skill and plan notices](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/session_setup.rs#L344), [schema requirements](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L2738), [repeated actions](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L2816), [long reasoning](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L2880) and [length continuation](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L3578) can use `<system-reminder>`. |
| Steering and cancellation | [Mid-turn interjections](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/interjection.rs#L352) use `<user_query>` plus [plain lead-in and unfinished-task text](../../grok-build/crates/common/xai-interjection-core/src/format.rs#L20); skill expansion can follow. [Send-now](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L1021) and [post-interrupt](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/reminders.rs#L535) framing likewise adds prose. |
| Direct shell | [Bash mode bypasses ordinary parsing](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L612). It stores [command, fenced output and exit code](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/tool_dispatch.rs#L333) as one unwrapped User item. This is different from a model-issued shell tool call. |
| Hooks | [UserPromptSubmit can block](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L911). [PreToolUse, PostToolUse and PostToolUseFailure](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/tool_calls.rs#L1169) can add [attributed notes](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/reminders.rs#L554) in `<system-reminder>` as [deferred User items](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/tool_calls.rs#L390). A post-hook can also [replace model-visible tool text](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/tool_calls.rs#L3053). [Stop/SubagentStop feedback](../../grok-build/crates/codegen/xai-grok-hooks/src/dispatcher.rs#L400) is [injected as text](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L1389), with no required hook tag. |
| Human feedback | A [permission-panel follow-up](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/prompt_build.rs#L805) becomes plain User text. In contrast, [denial reasons](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/tool_calls.rs#L3332), [answers to questions](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/grok_build/ask_user_question/format.rs#L39) and [in-flight plan revisions](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/tool_calls.rs#L2054) are tool feedback. A [resumed plan decision](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/tool_calls.rs#L2277) can start a new user turn. |

## Goals, scheduled work and notifications

For `/goal` setup or resume the shell [replaces the input blocks with a rendered reminder](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L708) **before** [normal parsing](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L985). Thus a non-verbatim query can itself contain runtime instructions. [Automatic continuation](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/goal.rs#L1540) instead queues its directive verbatim. [Scheduled loop iterations](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/grok_build/scheduler/actor.rs#L709) send a child [a reminder followed by the task text](../../grok-build/crates/codegen/xai-grok-tools/src/reminders/mod.rs#L130).

| Tag | XPath | Meaning |
|---|---|---|
| `<system-reminder>` | `/turn/user_query/system-reminder` | [Goal setup rules and objective](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/goal.rs#L837) or [resume instructions](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/goal.rs#L1050). |
| `<task_completion_discipline>` | `/turn//system-reminder/task_completion_discipline` | [Goal-only working rules](../../grok-build/crates/codegen/xai-grok-shell/src/session/templates/goal_task_discipline.md#L1) inserted into [the rules body](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/goal_support.rs#L259). A prose reference to the name alone is not a block. |
| `<goal-state>` | `/turn/user_query/system-reminder/goal-state` | [Resume status, tokens and elapsed time](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/goal.rs#L1020) where the [legacy template](../../grok-build/crates/codegen/xai-grok-shell/src/session/templates/goal_rules_legacy.md#L17) uses the state slot. The [workflow rules](../../grok-build/crates/codegen/xai-grok-shell/src/session/templates/goal_rules.md#L5) omit that slot. |
| `<goal-state>` | `/turn/system-reminder/goal-state` | [Continuation directive](../../grok-build/crates/codegen/xai-grok-shell/src/session/templates/goal_continuation_directive.md#L1), including objective and progress. |
| `<monitor-event>` | `/turn//monitor-event[@task_id]` | [Single event](../../grok-build/crates/codegen/xai-grok-tools/src/reminders/task_completion.rs#L271). The [intermediate version](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/grok_build/monitor/event.rs#L86) carries `description`; the delivery formatter moves it to a bracketed text label. |
| `<monitor>` | `/turn//monitor[@description and @task_id]` | [Batch grouped by monitor](../../grok-build/crates/codegen/xai-grok-tools/src/reminders/task_completion.rs#L307). Numbered lines, **not** nested `<monitor-event>` elements. |

[Mid-turn monitor delivery](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L1894) and [deferred notices consumed before a user prompt](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/notification_drain.rs#L90) give `/turn/system-reminder/monitor-event` or `/turn/system-reminder/monitor`. An [idle notification drain](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/notification_drain.rs#L724) can give `/turn/monitor-event` or `/turn/monitor` directly. [Bash or monitor completion wakes](../../grok-build/crates/codegen/xai-grok-shell/src/tools/notification_bridge.rs#L406) use a reminder with status prose; [queued completion data](../../grok-build/crates/codegen/xai-grok-shell/src/tools/notification_bridge.rs#L546) can be plain text.

```xml
<turn>
  <user_query><system-reminder>
    A goal has been set: fix the test.
    <task_completion_discipline>Verify the result.</task_completion_discipline>
    <goal-state>Status: Active</goal-state>
  </system-reminder></user_query>
  <system-reminder><goal-state>Objective: fix the test. Status: Active</goal-state>Continue.</system-reminder>
  <system-reminder><monitor-event task_id="m1">[build] ready</monitor-event></system-reminder>
  <system-reminder><monitor description="build" task_id="m1">[1] start [2] ready</monitor></system-reminder>
  <monitor-event task_id="m2">[tests] done</monitor-event>
  <monitor description="tests" task_id="m2">[1] start [2] done</monitor>
</turn>
```

## Agents and retained history

A [normalized fork](../../grok-build/crates/codegen/xai-grok-shell/src/agent/subagent/mod.rs#L998) creates a User item for parent history. A [verbatim fork](../../grok-build/crates/codegen/xai-grok-shell/src/agent/subagent/mod.rs#L1048) can retain the original items instead. The [child task is submitted separately, verbatim](../../grok-build/crates/codegen/xai-grok-shell/src/agent/subagent/attempt_runner.rs#L119). Later [parent messages](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/parent_message.rs#L195) can be query-wrapped or verbatim. [Request preparation](../../grok-build/crates/codegen/xai-chat-state/src/compaction_utils.rs#L12) prepends a plain authorship warning to `AgentMessage`, not another XML element.

| Tag | XPath | Meaning |
|---|---|---|
| `<background_context>` | `/turn/background_context` | [Parent history](../../grok-build/crates/codegen/xai-grok-subagent-resolution/src/context.rs#L52), with older turns summarized when needed and recent items rendered with textual role labels. |
| `<user_query>` | `/turn/background_context/user_query` | Conditional **copied** query if the parent's wrapper survives [noise removal](../../grok-build/crates/codegen/xai-grok-subagent-resolution/src/context.rs#L18) and [text rendering](../../grok-build/crates/codegen/xai-grok-subagent-resolution/src/context.rs#L274). Not a new request from the child session. |
| `<subagent_meta>` | `/turn/system-reminder/subagent_meta` | [Successful child run statistics](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/grok_build/task_output/mod.rs#L720): ID, calls, turns and duration as text. |
| `<worktree_path>` | `/turn/system-reminder/worktree_path` | [Optional child worktree](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/grok_build/task_output/mod.rs#L734). |
| `<subagent_result>` | `/turn/system-reminder/subagent_result` | [Resume footer](../../grok-build/crates/common/xai-tool-types/src/task.rs#L680) with ID and optional persona guidance. The actual answer precedes the tags. |
| `<memory-context>` | `/turn/system-reminder/memory-context` | [Retrieved historical snippets](../../grok-build/crates/codegen/xai-grok-shell/src/session/helpers/compaction_context.rs#L259) in a post-compaction state reminder. Ordinary first-turn retrieval has a different placement below. |

[Background completion formatting](../../grok-build/crates/codegen/xai-grok-tools/src/reminders/task_completion.rs#L480) reuses task output. The three child fields are siblings inside a [wake reminder](../../grok-build/crates/codegen/xai-grok-shell/src/agent/subagent/spawn.rs#L517) or [between-turn reminder](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/reminders.rs#L708). A poll can instead return `/turn/subagent_meta`, `/turn/worktree_path` and `/turn/subagent_result` directly in tool text. [Foreground completion](../../grok-build/crates/codegen/xai-grok-tools/src/types/output.rs#L840) can omit the statistics.

```xml
<turn>
  <background_context>[User]: <user_query>Check the test.</user_query></background_context>
  <system-reminder>One failure.
    <subagent_meta>id=s1, tool_calls=1, turns=1, duration_ms=500</subagent_meta>
    <worktree_path>/tmp/w1</worktree_path>
    <subagent_result>subagent_id: s1</subagent_result>
  </system-reminder>
  <system-reminder><memory-context>Historical note: test names changed.</memory-context></system-reminder>
</turn>
```

**Compaction is not an XML summary tree.** The shell [rebuilds the prefix](../../grok-build/crates/codegen/xai-grok-shell/src/session/compaction.rs#L1354). The [history builder](../../grok-build/crates/codegen/xai-chat-state/src/compaction_utils.rs#L920) can restore instructions, an agent message, the [last query and its images](../../grok-build/crates/codegen/xai-chat-state/src/compaction_image_context.rs#L59), recent messages, a [cleaned prose summary](../../grok-build/crates/codegen/xai-chat-state/src/compaction_utils.rs#L810), an [earlier-image list](../../grok-build/crates/codegen/xai-chat-state/src/compaction_image_context.rs#L151) and a separate [state reminder](../../grok-build/crates/codegen/xai-chat-state/src/compaction_utils.rs#L972). Edited files, instructions, skills, workflows, tasks and todos use [Markdown sections](../../grok-build/crates/codegen/xai-grok-shell/src/session/helpers/compaction_context.rs#L114). A recovered [goal section](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/goal.rs#L1140) is prose too.

## Adjacent tool results and data

The registry [formats output and optionally appends reminders](../../grok-build/crates/codegen/xai-grok-tools/src/registry/types.rs#L1975), [one wrapper per reminder](../../grok-build/crates/codegen/xai-grok-tools/src/reminders/mod.rs#L155). The shell [records a ToolResult](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/tool_calls.rs#L3094). Tool data can contain arbitrary markup. These selectors apply to the result text, not a human request.

| Tag | XPath | Meaning |
|---|---|---|
| `<workspace_result>` | `/turn/workspace_result[@workspace_path]` | [Grok grep](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/grok_build/grep/card.rs#L194) or [OpenCode glob](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/opencode/glob/mod.rs#L312) search results. |
| `<task-id>` | `/turn/task-id` | [Background launch](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/grok_build/bash/mod.rs#L2080) identifier. The next four fields are [siblings, followed by retrieval advice](../../grok-build/crates/codegen/xai-grok-tools/src/types/output.rs#L747); preformatted output can replace all five. |
| `<task-type>` | `/turn/task-type` | Task kind, e.g. `bash`. |
| `<output-file>` | `/turn/output-file` | Saved output path. |
| `<status>` | `/turn/status` | Launch state, e.g. `running`. |
| `<summary>` | `/turn/summary` | Launch description, distinct from compaction output. [Subsequent polling](../../grok-build/crates/codegen/xai-grok-tools/src/types/output.rs#L767) uses text headings. |
| `<lsp-diagnostics>` | `/turn/system-reminder/lsp-diagnostics` | [Diagnostic summary](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/lsp/manager.rs#L451) returned by the [LSP reminder collector](../../grok-build/crates/codegen/xai-grok-tools/src/reminders/lsp_diagnostics.rs#L39). |
| `<mcp_image_base64>` | `/turn/mcp_image_base64[@mime]` | Extra [raw base64 copy](../../grok-build/crates/codegen/xai-grok-mcp/src/call_result.rs#L49) alongside an image data URL when [explicitly enabled](../../grok-build/crates/codegen/xai-grok-mcp/src/servers.rs#L3237). |

Malformed concatenated tool arguments and MCP coercions can add [feedback in `<system-reminder>`](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/tool_calls.rs#L3058). [Extracted images](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/tool_calls.rs#L3132) may instead produce a deferred User item with a drop notice or a plain image label plus media, despite `SystemReminder` metadata.

```xml
<turn>
  <workspace_result workspace_path="/repo">Found one match.</workspace_result>
  <task-id>b1</task-id><task-type>bash</task-type><output-file>/logs/b1</output-file>
  <status>running</status><summary>Background task b1 started</summary>
  <system-reminder><lsp-diagnostics>a.rs:2 unused name</lsp-diagnostics></system-reminder>
  <mcp_image_base64 mime="image/png">AA==</mcp_image_base64>
  <subagent_meta>id=s1, tool_calls=1, turns=1, duration_ms=500</subagent_meta>
  <worktree_path>/tmp/w1</worktree_path><subagent_result>subagent_id: s1</subagent_result>
</turn>
```

### Alternate toolset

The [OpenCode toolset](../../grok-build/crates/codegen/xai-grok-agent/src/config.rs#L522) has additional result formats. These are not the default attachment or slash-skill wrappers.

| Tag | XPath | Meaning |
|---|---|---|
| `<path>` | `/turn/path` | [Read target](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/opencode/read/mod.rs#L364); the following type and payload are siblings. |
| `<type>` | `/turn/type` | `file` or `directory`. |
| `<content>` | `/turn/content` | File lines and paging footer. |
| `<entries>` | `/turn/entries` | [Directory listing](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/opencode/read/mod.rs#L457) instead of file content. |
| `<skill_content>` | `/turn/skill_content[@name]` | [Loaded skill, base directory and resources](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/opencode/skill/mod.rs#L171) returned as [tool text](../../grok-build/crates/codegen/xai-grok-tools/src/types/output.rs#L820). |
| `<skill_files>` | `/turn/skill_content/skill_files` | Sampled file list, possibly empty. |
| `<file>` | `/turn/skill_content/skill_files/file` | Path as text rather than an editor `path` attribute. |

```xml
<turn>
  <path>/repo/a.rs</path><type>file</type><content>1: fn main() {}</content>
  <path>/repo</path><type>directory</type><entries>a.rs</entries>
  <skill_content name="review">Review the patch.<skill_files><file>checklist.txt</file></skill_files></skill_content>
</turn>
```

## Adjacent system context, not user items

| Tag | XPath | Meaning |
|---|---|---|
| `<human_rules>` | `/turn/human_rules` | [Client `rules` appended to a new session's system prompt](../../grok-build/crates/codegen/xai-grok-shell/src/agent/mvp_agent/mod.rs#L989); an explicit system override wins. Not the user-prefix rules tree. |
| `<memory-context>` | `/turn/memory-context` | [Retrieved results](../../grok-build/crates/codegen/xai-grok-shell/src/session/helpers/memory_context.rs#L26) or [memory manifests](../../grok-build/crates/codegen/xai-grok-shell/src/session/helpers/memory_context.rs#L76). The [request builder updates or inserts System](../../grok-build/crates/codegen/xai-chat-state/src/actor/request_builder.rs#L185), not a user reminder. |
| `<agent-memory>` | `/turn/agent-memory` | [Scoped child `MEMORY.md` excerpt](../../grok-build/crates/codegen/xai-grok-shell/src/agent/subagent/handle_request.rs#L1309), appended to the agent definition's prompt body. |
| `<skill>` | `/turn/skill[@name and @description and @path]` | [Preloaded skill](../../grok-build/crates/codegen/xai-grok-agent/src/builder.rs#L728) in the system prompt body. The [formatter call](../../grok-build/crates/codegen/xai-grok-agent/src/prompt/skills.rs#L614) produces [this envelope](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/skills/skill.rs#L43), despite a plain-Markdown comment. |

```xml
<turn>
  <skill name="review" description="Review patches" path="/skills/review/SKILL.md">Inspect changes.</skill>
  <agent-memory>Memory directory: /agent/notes</agent-memory>
  <human_rules>Use concise replies.</human_rules>
  <memory-context>Relevant past sessions</memory-context>
</turn>
```

[System template composition](../../grok-build/crates/codegen/xai-grok-agent/src/prompt/context.rs#L268) is separate. The [main template](../../grok-build/crates/codegen/xai-grok-agent/templates/prompt.md#L1) **mentions** `<user_query>` and has sections such as `<dangerous_actions>`, `<work_policy>`, `<memory>`, `<background_tasks>`, `<scratch_files>`, `<communication>`, `<formatting>`, `<user_guide>` and `<browser_verification>`. The [child template](../../grok-build/crates/codegen/xai-grok-agent/templates/subagent_prompt.md#L14) also has `<tool_calling>`, `<making_code_changes>`, `<inline_line_numbers>`, `<project_instructions_spec>`, its own `<user_info>` and conditional [role and persona sections](../../grok-build/crates/codegen/xai-grok-agent/templates/subagent_prompt.md#L80) (`<role-instructions>`, `<persona>`). These template sections are not additional ordinary user fields. The [personas-list helper returns `None`](../../grok-build/crates/codegen/xai-grok-agent/src/prompt/context.rs#L226); separately, [child persona text can be a reminder](../../grok-build/crates/codegen/xai-grok-shell/src/agent/subagent/handle_request.rs#L982).

## Separate model calls and workflow agents

These are user-side inputs **to other requests**, not mandatory context in the main coding conversation. [Title generation](../../grok-build/crates/codegen/xai-grok-shell/src/session/helpers/session_summary.rs#L195) can reuse `<user_query>`. [Recap](../../grok-build/crates/codegen/xai-grok-shell/src/session/helpers/session_recap.rs#L49) and [side questions](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/recap.rs#L36) can reuse `<system-reminder>`; for `/btw`, the question follows the closing tag.

| Tag | XPath | Meaning |
|---|---|---|
| `<user_message>` | `/turn/user_message` | [Dashboard summary input](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn_summary.rs#L110): clipped opener, possibly a synthetic wake. |
| `<agent_reply>` | `/turn/agent_reply` | [Sibling reply](../../grok-build/crates/codegen/xai-grok-shell/src/session/helpers/turn_summary.rs#L93), using visible assistant text. |
| `<project_instructions>` | `/turn/project_instructions` | [Auto-permission classifier](../../grok-build/crates/codegen/xai-grok-workspace/src/permission/auto_mode/mod.rs#L1212) User item. Project instructions are explicitly untrusted for establishing approval. |
| `<topic_catalog>` | `/turn/topic_catalog` | [Memory consolidation](../../grok-build/crates/codegen/xai-grok-shell/src/session/batch_dream.rs#L305) catalog in the request prefix. |
| `<notes>` | `/turn/notes` | [Later batch of notes](../../grok-build/crates/codegen/xai-grok-shell/src/session/batch_dream.rs#L438), not nested in the catalog. |
| `<note>` | `/turn/notes/note[@label and @date and @source]` | [One labeled, dated source note](../../grok-build/crates/codegen/xai-grok-memory/src/batch_dream_session.rs#L113). |
| `<output-contract>` | `/turn/output-contract` | [Workflow agent schema](../../grok-build/crates/codegen/xai-grok-shell/src/session/workflow/schema_contract.rs#L3) appended [when supplied](../../grok-build/crates/codegen/xai-grok-shell/src/session/workflow/host_service.rs#L509). |
| `<query-json>` | `/turn/query-json` | [Built-in deep-research](../../grok-build/crates/codegen/xai-grok-shell/src/session/workflow/registry.rs#L16) [query data](../../grok-build/crates/codegen/xai-grok-shell/src/session/workflows/deep_research.rhai#L53). |
| `<question-json>` | `/turn/question-json` | [Research worker's question](../../grok-build/crates/codegen/xai-grok-shell/src/session/workflows/deep_research.rhai#L130). |
| `<candidate-claims-json>` | `/turn/candidate-claims-json` | [Claims sent for verification](../../grok-build/crates/codegen/xai-grok-shell/src/session/workflows/deep_research.rhai#L268). |
| `<verified-findings-json>` | `/turn/verified-findings-json` | [Verified citation data](../../grok-build/crates/codegen/xai-grok-shell/src/session/workflows/deep_research.rhai#L446) beside the query. `<report-body>` is the [requested output delimiter](../../grok-build/crates/codegen/xai-grok-shell/src/session/workflows/deep_research.rhai#L458). |

```xml
<turn>
  <user_message><user_query>Check the test.</user_query></user_message><agent_reply>It passes.</agent_reply>
  <project_instructions>Run tests.</project_instructions>
  <topic_catalog>Testing</topic_catalog>
  <notes><note label="N1" date="2026-12-27 09:00 UTC" source="test.md">Tests passed.</note></notes>
  <query-json>"How are tests run?"</query-json><question-json>"Which command?"</question-json>
  <candidate-claims-json>[]</candidate-claims-json><verified-findings-json>[]</verified-findings-json>
  <output-contract>{"type":"object"}</output-contract>
</turn>
```

`/turn/user_message/user_query` is illustrative: the [summary helper copies opener text](../../grok-build/crates/codegen/xai-grok-shell/src/session/helpers/turn_summary.rs#L23), so a preserved query can appear there. Neither this hierarchy nor copied fork history is guaranteed. JSON payloads are text, not XML children.

## Alternate formatters and false positives

The following are **not established as emitted by the normal shell path** at this revision. The selectors describe the isolated formatter shapes only. Both the [compatibility harness check](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/session_mode.rs#L39) and the [matching user-template check](../../grok-build/crates/codegen/xai-grok-shell/src/session/mod.rs#L38) return false.

| Tag | XPath | Evidence and limit |
|---|---|---|
| `<agent_skill>` | `/turn//agent_skill[@fullPath]` | A [custom first-message template](../../grok-build/crates/codegen/xai-grok-agent/src/prompt/user_message.rs#L299) can interpolate [XML catalog rows](../../grok-build/crates/codegen/xai-grok-tools/src/types/skill_discovery_tracker/listing.rs#L141); their parent is template-defined. |
| `<agent_skills>` | `/turn/system-reminder/agent_skills` | [Alternate discovery envelope](../../grok-build/crates/codegen/xai-grok-tools/src/types/skill_discovery_tracker/mod.rs#L251) if XML listing is enabled. [Shell activation is compatibility-gated](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/session_setup.rs#L61). |
| `<available_skills>` | `/turn/system-reminder/agent_skills/available_skills/agent_skill` | Rows inside the alternate catalog. In contrast, the OpenCode [tool description](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/opencode/skill/mod.rs#L29) uses `<available_skills>` containing `<skill>` with `<name>`, `<description>` and `<location>`; that is tool metadata, not a user injection. |
| `<conversation_history_outline>` | `/turn/conversation_history_outline` | [Optional earlier context](../../grok-build/crates/codegen/xai-grok-shell/src/session/image_describe.rs#L143) before the query in a separate vision-description prompt. |
| `<image>` | `/turn/image` | [Compatibility-only transcription](../../grok-build/crates/codegen/xai-grok-shell/src/session/acp_session_impl/turn.rs#L1142), before image paths and the original request. |
| `<image_description>` | `/turn/image/image_description` | [Text description inside that substitution](../../grok-build/crates/codegen/xai-grok-shell/src/session/image_describe.rs#L170), not the normal multimodal transport. |
| `<summary_request>` | `/turn/summary_request` | [Short summarization prompt](../../grok-build/crates/codegen/xai-grok-shell/src/session/helpers/session_compact.rs#L23). The [shell chooses the detailed path](../../grok-build/crates/codegen/xai-grok-shell/src/session/compaction.rs#L1113). |
| `<user_provided_context>` | `/turn/user_provided_context` | [Optional goal context after the short request](../../grok-build/crates/codegen/xai-grok-shell/src/session/helpers/session_compact.rs#L244), not inside it. |
| `<transcript_location>` | `/turn/transcript_location` | [Standalone helper](../../grok-build/crates/codegen/xai-chat-state/src/compaction_utils.rs#L864); the shell [delegates instead](../../grok-build/crates/codegen/xai-grok-shell/src/session/compaction_segments.rs#L39) to [plain-text transcript or segment hints](../../grok-build/crates/codegen/xai-chat-state/src/compaction_mode.rs#L64). |

```xml
<turn>
  <system-reminder><agent_skills><available_skills description="New skills">
    <agent_skill fullPath="/skills/review/SKILL.md">Review</agent_skill>
  </available_skills></agent_skills></system-reminder>
  <conversation_history_outline>Earlier questions</conversation_history_outline>
  <image><image_description>A line chart.</image_description></image>
  <summary_request>Summarize.</summary_request><user_provided_context>Fix the test.</user_provided_context>
  <transcript_location>/session/updates.jsonl</transcript_location>
</turn>
```

- **History readers are not writers.** The [metadata stripper](../../grok-build/crates/codegen/xai-chat-state/src/compaction_utils.rs#L262), [replay cleaner](../../grok-build/crates/codegen/xai-grok-shell/src/session/storage/mod.rs#L1679) and [skill display reader](../../grok-build/crates/codegen/xai-grok-tools/src/implementations/skills/skill.rs#L145) recognize names such as `<git_status>`, `<project_layout>`, `<fork-context>`, `<resume-context>`, `<command-name>`, `<command-message>` and `<command-args>`. This is not evidence that fresh Grok prompts generate them. Likewise, [attachment comments mention `<code_selection>`](../../grok-build/crates/codegen/xai-grok-workspace/src/file_system/attach_file.rs#L46), but the [implementation uses `<file_contents>`](../../grok-build/crates/codegen/xai-grok-workspace/src/file_system/attach_file.rs#L132).
- **Summary examples are not wrappers on replay.** The [detailed prompt](../../grok-build/crates/codegen/xai-grok-shell/src/session/helpers/session_compact.rs#L269) mentions `<conversation_summary>` and requests `<summary>` output. [Cleanup](../../grok-build/crates/codegen/xai-chat-state/src/compaction_utils.rs#L718) handles `<analysis>` and `<summary>`; the [alternate carrier is absent](../../grok-build/crates/codegen/xai-chat-state/src/compaction_utils.rs#L913). The common library's [query/file preamble](../../grok-build/crates/common/xai-grok-compaction/src/history/filter.rs#L174) (`<grok_user_queries>` containing `<grok_query>` and optional inner `<grok_file>`) and [chunk outputs](../../grok-build/crates/common/xai-grok-compaction/src/inter_compaction/compact.rs#L201) (`<chunk_summary>`, separate `<chunk_analysis>`) are not the [shell's compacted-history assembly](../../grok-build/crates/codegen/xai-grok-shell/src/session/compaction.rs#L1864).
- **Strings alone are weak evidence.** `<classifier-evidence>`, `<changes>` and `<final_response>` occur in a [defensive delimiter list](../../grok-build/crates/codegen/xai-grok-shell/src/session/goal_classifier/evidence.rs#L946). `<timestamp>` and `<system_notification>` appear together in a [pager test](../../grok-build/crates/codegen/xai-grok-pager/src/acp/tracker_tests.rs#L4592). Neither establishes a runtime message format.
