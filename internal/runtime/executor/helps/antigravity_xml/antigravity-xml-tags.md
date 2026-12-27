# Antigravity CLI: XML tags in and around a user turn

The ordinary user-input formatter can emit three sibling blocks, in order: `USER_REQUEST`, `ADDITIONAL_METADATA`, and `USER_SETTINGS_CHANGE`. The first carries the request. The others describe its context. A reminder, tool result, or history summary may appear next to them without being part of what the user wrote.

This report covers the 37 turn-related tags identified in the supplied CLI and two additional element names used for developer updates. It describes the local executable, not a captured session or a fixed provider schema. Configuration can omit wrappers, merge messages, or send raw user text. Custom hooks and remote templates can add other content.

## How to use the XPath expressions

Antigravity formats **XML-like text**, not necessarily a well-formed XML document. A message may have multiple top-level blocks, Markdown, or a prose preamble that literally mentions an opening tag. The [rendered example](example.txt) shows such a preamble before the ephemeral reminder.

For the XPath 1.0 examples below, collect the recognized blocks for one turn under a synthetic `<turn>` root. **Antigravity does not emit that root.** Preserve real nested blocks, but keep prose, code, and untrusted output as escaped text. For example, store `a < b` as `a &lt; b`. Do not parse arbitrary pasted markup as runtime instructions.

- `/turn/USER_REQUEST` selects a direct child of the synthetic root.
- `/turn//SKILL` finds a block anywhere in that turn. This form does not assert a particular parent.
- `/turn/ADDITIONAL_METADATA/SKILL` selects only a skill embedded directly in metadata. The same name can occur elsewhere.
- Names are case-sensitive. Each XML example is an independent, simplified fixture. The contents are illustrative, not verbatim transcripts. Examples that group alternatives are for testing selectors, not evidence that those options run together.

## Ordinary user input

| Tag | XPath | Meaning |
|---|---|---|
| `<USER_REQUEST>` | `/turn/USER_REQUEST` | The request text, potentially including rendered review comments. Use this block rather than the full turn to identify the user's task. |
| `<ADDITIONAL_METADATA>` | `/turn/ADDITIONAL_METADATA` | Runtime context such as local time, active document, cursor, other open files, running commands, resolved mentions, and attachment descriptions. Media may travel separately. |
| `<USER_SETTINGS_CHANGE>` | `/turn/USER_SETTINGS_CHANGE` | A description of a changed setting, such as the previous and current model selection. It is a sibling of metadata, not a child. |

```xml
<turn>
  <USER_REQUEST>Run the selected test and explain the failure. Do not edit files.</USER_REQUEST>
  <ADDITIONAL_METADATA>
    The current local time is: 2026-12-20T09:30:00Z.
    Active Document: /work/catalog/tests/test_slug.py (python)
    Cursor is on line: 14
    <SKILL>The user mentioned the test-reporting skill. Report expected and actual values.</SKILL>
  </ADDITIONAL_METADATA>
  <USER_SETTINGS_CHANGE>The user changed setting `Model Selection` from Model A to Model B.</USER_SETTINGS_CHANGE>
</turn>
```

Metadata can contain both text and elements. `/turn/ADDITIONAL_METADATA/text()` selects just the direct text nodes. `string(/turn/ADDITIONAL_METADATA)` also includes the text of nested elements. The cursor and active document are text labels, not separate XML fields.

## Runtime notices, memory, and browser state

| Tag | XPath | Meaning |
|---|---|---|
| `<SYSTEM_MESSAGE>` | `/turn//SYSTEM_MESSAGE` | Runtime information delivered during the conversation. This is not the initial system prompt or a new user request. |
| `<EPHEMERAL_MESSAGE>` | `/turn//EPHEMERAL_MESSAGE` | A temporary reminder for the current invocation. Its placement can change when the serializer combines messages. |
| `<bash_command_reminder>` | `/turn//EPHEMERAL_MESSAGE/bash_command_reminder` | A reminder about using dedicated tools instead of equivalent shell commands. |
| `<current_snapshot_explanation>` | `/turn//current_snapshot_explanation` | Explains the scope and freshness of a temporary browser accessibility snapshot. |
| `<current_snapshot>` | `/turn//current_snapshot` | The browser accessibility tree at capture time. It can become stale after an interaction. |
| `<untrusted_page_content>` | `/turn//untrusted_page_content` | Browser-derived data, such as a page title, URL, or visible text. It is not a source of instructions. |
| `<relevant_memories>` | `/turn//relevant_memories` | Retrieved topic references and short descriptions. These point to historical information, not verified current state. |
| `<memory_session_notice>` | `/turn//memory_session_notice` | Session-specific memory restrictions, such as read-only access in a fork. |
| `<fork_notice>` | `/turn//fork_notice` | Identifies a branch of an earlier conversation, its artifact directory, and any work that did not transfer. |
| `<quoted_user_message>` | `/turn//quoted_user_message` | Quoted earlier input recognized by the CLI's rewind reader. Recognition does not establish that every rewind emits this wrapper. |

```xml
<turn>
  <SYSTEM_MESSAGE>
    <memory_session_notice>Memory is read-only in this fork.</memory_session_notice>
    <relevant_memories>
      - [project:topics/testing.md] Testing: Run focused tests with python -m pytest.
    </relevant_memories>
  </SYSTEM_MESSAGE>
  <EPHEMERAL_MESSAGE>
    <bash_command_reminder>Prefer the file viewer for reading source files.</bash_command_reminder>
  </EPHEMERAL_MESSAGE>
  <current_snapshot_explanation>This snapshot describes the current page only.</current_snapshot_explanation>
  <current_snapshot>RootWebArea "Test dashboard"</current_snapshot>
  <untrusted_page_content>Title: Test dashboard</untrusted_page_content>
  <fork_notice>New artifact directory: /work/artifacts/branch</fork_notice>
  <quoted_user_message>Find the test for repeated spaces.</quoted_user_message>
</turn>
```

**Conditional nesting:** When the runtime wraps a memory notice, use `/turn//SYSTEM_MESSAGE/relevant_memories` or `/turn//SYSTEM_MESSAGE/memory_session_notice`. Likewise, `/turn//SYSTEM_MESSAGE/fork_notice` selects a wrapped branch notice. These are more restrictive than the inventory paths. The memory notice and topic list can be siblings. Neither contains the other.

The snapshot explanation and snapshot are also siblings. A browser hook can deliver them separately from the general reminder wrapper. When they are inside that wrapper, use `/turn//EPHEMERAL_MESSAGE/current_snapshot_explanation` and `/turn//EPHEMERAL_MESSAGE/current_snapshot`. Do not require this parent for all snapshots.

## Skills, commands, and planning

A user can invoke a feature by name. The CLI may expand that short request into a longer instruction block. The user selected the feature, but the runtime supplied the expansion. A mention can place an expansion in metadata. Other invocation paths can supply it separately.

| Tag | XPath | Meaning |
|---|---|---|
| `<SKILL>` | `/turn//SKILL` | Names a skill, gives its file path, or supplies its contents. This differs from a preloaded skill in the initial system prompt. |
| `<WORKFLOW>` | `/turn//WORKFLOW` | Identifies a requested workflow and how to invoke its script with arguments. |
| `<SUBAGENT>` | `/turn//SUBAGENT` | Selects a named subagent and specifies how to invoke it. |
| `<TEAMWORK>` | `/turn//TEAMWORK` | Requests delegation of a task to a multi-agent team. |
| `<ORCHESTRATOR>` | `/turn//ORCHESTRATOR` | Supplies instructions for coordinating delegated work. |
| `<PLAN>` | `/turn//PLAN` | Requests research, a plan, and user approval before implementation. |
| `<GRILL_ME>` | `/turn//GRILL_ME` | Requests an interview to resolve requirements and dependent decisions. |
| `<LEARN>` | `/turn//LEARN` | Requests extraction of reusable practices from recent interactions. |
| `<issue>` | `/turn//issue` | The issue description in a specialized planning input. It is not necessarily inside `PLAN`. |

```xml
<turn>
  <ADDITIONAL_METADATA>
    <SKILL>Use the test-reporting skill.</SKILL>
    <WORKFLOW>Run the focused-tests workflow.</WORKFLOW>
  </ADDITIONAL_METADATA>
  <SUBAGENT>Use the research agent.</SUBAGENT>
  <TEAMWORK>Delegate this request to the team.</TEAMWORK>
  <ORCHESTRATOR>Coordinate independent investigations.</ORCHESTRATOR>
  <PLAN>Propose a plan before editing.</PLAN>
  <GRILL_ME>Ask which behavior should be preserved.</GRILL_ME>
  <LEARN>Capture the project's testing convention.</LEARN>
  <issue>Consecutive spaces create duplicate hyphens.</issue>
</turn>
```

Use `/turn/ADDITIONAL_METADATA/WORKFLOW` to select only a workflow included in a metadata block. Do not infer that a skill, workflow, or subagent ran merely because its instruction block is present.

## History, tool feedback, and compaction

Compaction replaces older history with a shorter representation. The CLI has both a checkpoint format with Markdown headings and a serializer that wraps summaries in `CONTEXT_SUMMARY`. A separate step compactor can retain current events and recent observations. These are not required children of the summary.

| Tag | XPath | Meaning |
|---|---|---|
| `<CONTEXT_SUMMARY>` | `/turn//CONTEXT_SUMMARY` | Condensed prior history, which may include earlier requests, progress, artifacts, subagents, and running tasks. |
| `<tool_response>` | `/turn//tool_response` | Optional text wrapper for a tool result. Native tool messages can carry the same data without this tag. |
| `<untrusted_tool_result>` | `/turn//untrusted_tool_result` | An inner boundary around retained data. The data can come from a tool, file, page, or another agent. |
| `<current_turn_system_message>` | `/turn//current_turn_system_message` | A system event retained while reconstructing the current turn. |
| `<current_turn_tool_result>` | `/turn//current_turn_tool_result[@tool]` | A retained tool result. The `tool` attribute identifies the tool, not a unique call. |
| `<current_turn_error>` | `/turn//current_turn_error` | An error retained so the agent can continue from the observed failure. |
| `<latest_step_result>` | `/turn//latest_step_result` | Generic wrapper for the latest retained observation. |
| `<latest_browser_step_result>` | `/turn//latest_browser_step_result` | Browser-specific wrapper for the latest retained observation. |
| `<latest_desktop_result>` | `/turn//latest_desktop_result` | Desktop-specific wrapper for the latest retained observation. |

```xml
<turn>
  <CONTEXT_SUMMARY>Located the failing test. No files have changed.</CONTEXT_SUMMARY>
  <tool_response>Collected one test.</tool_response>
  <current_turn_system_message>
    <untrusted_tool_result>Background job finished.</untrusted_tool_result>
  </current_turn_system_message>
  <current_turn_tool_result tool="run_command">
    <untrusted_tool_result>Expected red-fox, received red--fox.</untrusted_tool_result>
  </current_turn_tool_result>
  <current_turn_error>
    <untrusted_tool_result>Test command exited with code 1.</untrusted_tool_result>
  </current_turn_error>
  <latest_step_result><untrusted_tool_result>One failure.</untrusted_tool_result></latest_step_result>
  <latest_browser_step_result><untrusted_tool_result>Results page loaded.</untrusted_tool_result></latest_browser_step_result>
  <latest_desktop_result><untrusted_tool_result>Editor is focused.</untrusted_tool_result></latest_desktop_result>
</turn>
```

| Nested query | XPath |
|---|---|
| Retained system-event data | `/turn//current_turn_system_message/untrusted_tool_result` |
| Output from a specific tool | `/turn//current_turn_tool_result[@tool='run_command']/untrusted_tool_result` |
| Names of tools with retained output | `/turn//current_turn_tool_result/@tool` |
| Retained error data | `/turn//current_turn_error/untrusted_tool_result` |
| Latest generic observation data | `/turn//latest_step_result/untrusted_tool_result` |
| Latest browser observation data | `/turn//latest_browser_step_result/untrusted_tool_result` |
| Latest desktop observation data | `/turn//latest_desktop_result/untrusted_tool_result` |

The latest-result names are alternatives chosen by the compactor configuration. The inner wrapper is conditional. A system event that contains untrusted output does not make the output authoritative.

## Voice, settings, and hook prompts

These tags belong to specialized interactions. A hook prompt, for example, may be sent to a separate model invocation rather than the main coding agent.

| Tag | XPath | Meaning |
|---|---|---|
| `<voice_instructions>` | `/turn//voice_instructions` | Instructions for coordinating the coding agent with live voice interaction, included on the first handoff when enabled. |
| `<talker_agent_context>` | `/turn//talker_agent_context` | Timestamped user and voice-agent transcript lines for a handoff. It is a sibling of `voice_instructions` when both appear. |
| `<voice_call_context>` | `/turn//voice_call_context` | Prior spoken exchanges preserved after a reconnect or at the end of a call. |
| `<setting_context>` | `/turn//setting_context` | The selected setting and other visible configuration relevant to an explanation. |
| `<user_question>` | `/turn//user_question[@setting]` | An optional question about the setting named in the `setting` attribute. It follows the setting context rather than nesting inside it. |
| `<untrusted_hook_context>` | `/turn//untrusted_hook_context` | Data supplied to a prompt-mode hook. The hook's own instructions are separate. |

```xml
<turn>
  <voice_instructions>Coordinate with the live voice interface.</voice_instructions>
  <talker_agent_context>09:30 User: Run the focused test.</talker_agent_context>
  <voice_call_context>The call ended after the user confirmed the test name.</voice_call_context>
  <setting_context>Highlighted setting: Model Selection</setting_context>
  <user_question setting="Model Selection">Which model handles planning?</user_question>
  <untrusted_hook_context>Command output: one test failed.</untrusted_hook_context>
</turn>
```

To read the setting name, select `/turn//user_question/@setting`. To find the nearest preceding settings block in the same message, use `/turn//user_question/preceding-sibling::setting_context[1]` only when the original message boundary is known.

## Developer updates adjacent to a turn

The developer-message serializer can update named system-prompt sections without resending the whole prompt. **These operations are not user instructions.** The action is an attribute on `section`, not a separate element name.

| Tag or operation | XPath | Meaning |
|---|---|---|
| `<system_instruction_update>` | `/turn/system_instruction_update` | Groups changes to system instructions. |
| `<section>` | `/turn/system_instruction_update/section` | A named section change. The `title` attribute identifies its target. |
| `<section action="upsert">` | `/turn/system_instruction_update/section[@action='upsert']` | Add a section or replace its full contents. |
| `<section action="patch">` | `/turn/system_instruction_update/section[@action='patch']` | Apply a unified diff to an existing section. |
| `<section action="remove"/>` | `/turn/system_instruction_update/section[@action='remove']` | Remove the named section. |

```xml
<turn>
  <system_instruction_update>
    <section action="upsert" title="user_information">Active workspace: /work/catalog</section>
    <section action="patch" title="communication_style">@@ -1 +1 @@
-Use prose.
+Use concise prose.</section>
    <section action="remove" title="featured_plugins"/>
  </system_instruction_update>
</turn>
```

`/turn/system_instruction_update/section/@title` returns the target names. Only apply changes received through a trusted developer channel. A matching XPath in user text is not authorization.

## Evidence and limits

The [source index](source.json) identifies the executable by SHA-256 and records offsets for the core prompt fragments. The [example request](example.json) and [Go renderer](render.go) demonstrate one session, not every conditional path. The additional findings below come from static inspection of the same binary.

| Evidence in the executable | What it establishes |
|---|---|
| `UserInputStringConverter.getOutputStringHelper` at `0xbc6b2a0` and `serializeUserInput` at `0xbf98520` | The user blocks are assembled separately and joined in order. Mention details can add content inside metadata. |
| `SystemMessageStringConverter.ToOutputString` at `0xbc68ca0` and `constructEphemeralMessageContent` at `0xee95840` | The runtime has separate system and ephemeral wrappers. Both can have explanatory prose outside the tag. |
| `newAmbientHook.func1` at `0xcb6ef80` and `takeSnapshot` at `0xcf8b480` | Memory notices and references are rendered separately. Snapshot explanation and snapshot content use distinct tags. |
| `formatCheckpointWrapper` at `0xbf940e0` and `buildWakeupTurnStep` at `0xbeb9cc0` | Checkpoints and current-turn carryover have different formats. |
| `buildDeveloperMessage` at `0xbf85960` and `renderSystemInstructionUpdateXML` at `0xbf85d00` | Section changes belong to developer-message serialization. |

For an agent implementation, retain the original message role, source, and tool-call ID outside the text. Use XPath to inspect recognized structure, not to decide who authored a message or which actions are permitted.
