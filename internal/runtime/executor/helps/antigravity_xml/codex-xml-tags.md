# Codex: XML tags in and around a user turn

**A typed request is normally plain text.** Codex puts it in a `user` message as an `input_text` part. It does not wrap the request in `<user_query>` or `<user_instructions>`. Other user-role items can contain project instructions, environment changes, selected skills, command results, hook feedback, or messages from a scheduler. The set of names is open-ended because a client can supply additional context by key.

**Scope.** Static inspection of the local `codex` Rust checkout at `3cf6869a2481f1e9cad04a09dfeea3861f29df11`. This report distinguishes code that writes model input from code that only recognizes existing messages. It covers the main Responses path and identifies separate command-line, realtime, review and helper paths. It is not a wire capture or a schema for every remote client, extension or arbitrary payload.

## Reading the paths and the message stream

Each `xml` block is an independent, shortened fixture. **`<turn>` is a synthetic root for XPath 1.0. Codex does not emit it.** `/turn/skill` selects a top-level block in that fixture. `/turn//skill` does not prescribe its depth. A fixture can collect several messages or alternatives. Its top-level order is not a promise about the order of all turns. Escape literal data, quote attributes and join only known marker pairs across typed parts. Raw fragments can contain Markdown, unescaped shell output, JSON and even invalid XML delimiters.

1. [Turn admission](../../codex/codex-rs/core/src/session/turn_input.rs#L1-L14) distinguishes starting, steering and rejecting input. [Input conversion](../../codex/codex-rs/core/src/session/mod.rs#L4420-L4438) keeps each part's kind and source. [Text and review prompts](../../codex/codex-rs/user-input/src/resolved_user_input.rs#L255-L275) both become text, but have [different attribution](../../codex/codex-rs/user-input/src/resolved_user_input.rs#L333-L375). Structured skill and mention selectors do not themselves become text parts.
2. [Context producers](../../codex/codex-rs/context-fragments/src/fragment.rs#L45-L62) choose their own roles. Despite the trait name, a `ContextualUserFragment` need not be a user message. [The renderer](../../codex/codex-rs/context-fragments/src/fragment.rs#L94-L118) concatenates markers and a text body, or passes unmarked content through. [Adjacent mergeable updates](../../codex/codex-rs/core/src/context_manager/updates.rs#L9-L47) can share one message as separate parts. An explicit item, standalone fragment or role change breaks the group.
3. The [turn loop](../../codex/codex-rs/core/src/session/turn.rs#L452-L489) runs hooks and records accepted input before building skill and plugin injections. It [records those items separately](../../codex/codex-rs/core/src/session/turn.rs#L513-L520) and [builds the prompt from projected history](../../codex/codex-rs/core/src/session/turn.rs#L2376-L2403). A later step can [refresh changed state](../../codex/codex-rs/core/src/session/turn.rs#L683).
4. The [request builder](../../codex/codex-rs/core/src/client.rs#L1416-L1434) can prepend nonempty [unwrapped developer instructions](../../codex/codex-rs/core/src/context/base_instructions.rs#L46-L59) and strip internal annotations for some routes. The [request](../../codex/codex-rs/core/src/client.rs#L1501-L1506) has separate `input` and `tools` fields. Preserve roles, part boundaries, item IDs, origin and tool call IDs **before** projection. A copied tag is not proof of authorization.

## Submitted input, media and direct commands

| Tag | XPath | Meaning and delivery |
|---|---|---|
| `<stdin>` | `/turn/stdin` | The [exec front end](../../codex/codex-rs/exec/src/lib.rs#L3015-L3025) can [append piped text](../../codex/codex-rs/exec/src/lib.rs#L2989-L2996) after an explicit prompt. When stdin itself supplies the prompt, it is not wrapped this way. |
| `<image>` | `/turn/image[@name and @path]` | [Local image label, native image part, closing text](../../codex/codex-rs/protocol/src/models.rs#L2108-L2128). The filename is in `/turn/image/@path`, not a child. |
| `<audio>` | `/turn/audio[@name and @path]` | [Local audio](../../codex/codex-rs/user-input/src/resolved_user_input.rs#L306-L331) has a separate audio counter and a native `input_audio` part. |
| `<send_user_message_question_reply>` | `/turn/send_user_message_question_reply` | A [terminal UI answer](../../codex/codex-rs/tui/src/bottom_pane/async_questions/state.rs#L141) can be a [JSON array](../../codex/codex-rs/context-fragments/src/answered_question.rs#L17-L56) with `questionItemId`, `question` and `answer`. An oversized ID falls back to quoted prose. |
| `<user_shell_command>` | `/turn/user_shell_command` | A [user-initiated shell operation](../../codex/codex-rs/core/src/tasks/user_shell.rs#L440-L459) recorded or injected into history. Not the default output of a model tool call. |
| `<command>` | `/turn/user_shell_command/command` | [Command text](../../codex/codex-rs/core/src/context/user_shell_command.rs#L37-L52). |
| `<result>` | `/turn/user_shell_command/result` | Exit code, duration in seconds and output as labeled text, not separate elements. The output can itself resemble markup. |

**Media normalization matters.** The [image formatter](../../codex/codex-rs/protocol/src/models.rs#L1949-L1975) literally produces an opening marker like `<image name=[Image #1] path="/work/plot.png">`. The [audio formatter](../../codex/codex-rs/protocol/src/models.rs#L2002-L2010) also leaves `name` unquoted. The fixture quotes it and uses a text stand-in for a separate media part. The bytes are not XML text. [Already resolved nonlocal references](../../codex/codex-rs/user-input/src/resolved_user_input.rs#L270-L311) can go straight into native parts with no labels. Read failures or [unsupported media](../../codex/codex-rs/core/src/context/unsupported_media.rs#L32-L45) can become plain text. Recognition of bare `<image>` and `<audio>` is not evidence that the ordinary conversion always emits them.

```xml
<turn>
  Compare the chart with the captured output.
  <stdin>expected &lt; actual</stdin>
  <image name="[Image #1]" path="/work/plot.png">[native image part]</image>
  <audio name="[Audio #1]" path="/work/note.wav">[native audio part]</audio>
  <send_user_message_question_reply>[{"questionItemId":"q1","question":"Which chart?","answer":"Daily"}]</send_user_message_question_reply>
  <user_shell_command>
    <command>python -m pytest</command>
    <result>Exit code: 1
Duration: 0.2400 seconds
Output:
One failure.</result>
  </user_shell_command>
</turn>
```

## Project and environment context in the user role

The [project-file renderer](../../codex/codex-rs/core/src/context/user_instructions.rs#L13-L40) starts with a Markdown heading, optionally naming the directory. Its element is uppercase `INSTRUCTIONS`. The [protocol constant](../../codex/codex-rs/protocol/src/protocol.rs#L130-L133) for lowercase `user_instructions` does not establish a second wrapper here. [Replacements and removals](../../codex/codex-rs/core/src/context/world_state/agents_md.rs#L55-L79) use prose within the same frame. Project instructions and environment updates can [share a message](../../codex/codex-rs/core/src/context/world_state/mod.rs#L832-L845), not a parent element.

[Settings and model capabilities](../../codex/codex-rs/core/src/session/world_state.rs#L462-L500) determine whether environment context is included and whether it is inline or deferred. [The diff renderer](../../codex/codex-rs/core/src/context/world_state/environment.rs#L294-L363) can emit only changes. A missing field is not necessarily empty or revoked.

| Tag | XPath | Meaning and conditions |
|---|---|---|
| `<INSTRUCTIONS>` | `/turn/INSTRUCTIONS` | Current project guidance or notice withdrawing earlier guidance. The heading is text outside the tag. |
| `<environment_context>` | `/turn/environment_context` | [User-role snapshot or update](../../codex/codex-rs/core/src/context/world_state/environment.rs#L475-L509), not the human request. |
| `<environment>` | `/turn/environment_context/environment[@id]` | [Deferred roster](../../codex/codex-rs/core/src/context/world_state/environment.rs#L513-L522): empty ID entries directly under the context. The separate [details representation](../../codex/codex-rs/core/src/context/world_state/environment/info.rs#L18-L44) is a serializable object, not this XML tree. |
| `<environments>` | `/turn/environment_context/environments` | [Inline grouped layout](../../codex/codex-rs/core/src/context/world_state/environment.rs#L525-L559). A ready legacy singleton can omit this container and the individual wrapper. |
| `<environment>` | `/turn/environment_context/environments/environment[@id]` | One inline environment. Legacy multi-environment labels can include `primary`. A removed or renamed one can be an empty element with `status="unavailable"`. |
| `<cwd>` | `/turn/environment_context/cwd`, `/turn/environment_context/environments/environment/cwd` | [Working directory](../../codex/codex-rs/core/src/context/world_state/environment.rs#L591-L623) for the singleton or a particular environment. |
| `<status>` | `/turn/environment_context/environments/environment/status` | Non-ready state such as [starting, failed, reconnecting or offline](../../codex/codex-rs/core/src/environment_selection.rs#L1308-L1312). Different from the removal attribute. |
| `<error>` | `/turn/environment_context/environments/environment/error` | Optional [failure detail](../../codex/codex-rs/core/src/context/world_state/environment.rs#L838-L846). |
| `<shell>` | `/turn/environment_context/shell`, `/turn/environment_context/environments/environment/shell` | Shell name when available. |
| `<shell_version>` | `/turn/environment_context/shell_version` | [Shared version or unavailable marker](../../codex/codex-rs/core/src/context/world_state/environment.rs#L560-L576). Not nested under `shell`. |
| `<current_date>`, `<current_date_utc>` | `/turn/environment_context/current_date`, `/turn/environment_context/current_date_utc` | Alternative date labels depending on the clock mode. A removed date can carry `status="unavailable"`. |
| `<timezone>` | `/turn/environment_context/timezone` | Optional timezone string. Not a child of the date. |
| `<subagents>` | `/turn/environment_context/subagents` | [Child roster](../../codex/codex-rs/core/src/session/world_state.rs#L229-L249) after the environment body. The [legacy list](../../codex/codex-rs/core/src/session_prefix.rs#L61-L69) uses bullet lines with optional nicknames. |
| `<agent/>` | `/turn/environment_context/subagents/agent/@name` | [Bounded path roster](../../codex/codex-rs/core/src/context/world_state/environment.rs#L899-L914) in newer multi-agent modes. The selector returns the name attribute. |

```xml
<turn>
  # AGENTS.md instructions for /work
  <INSTRUCTIONS>Run the focused tests first.</INSTRUCTIONS>
  <environment_context>
    <cwd>/work</cwd><shell>bash</shell><shell_version>5.2</shell_version>
    <current_date>2026-12-27</current_date><timezone>Europe/Paris</timezone>
    <network enabled="true"><allowed>docs.example.org</allowed><denied>private.example.org</denied></network>
    <filesystem>
      <workspace_roots><root>/work</root></workspace_roots>
      <permission_profile type="managed">
        <file_system type="restricted" glob_scan_max_depth="3">
          <entry access="read"><special>:root</special></entry>
          <entry access="write"><path>/work</path></entry>
          <entry access="deny" escalatable="false"><glob>/work/private/**</glob></entry>
        </file_system>
      </permission_profile>
    </filesystem>
    <subagents>- worker: Atlas</subagents>
  </environment_context>
</turn>
```

```xml
<turn>
  <environment_context>
    <environments>
      <environment id="local">
        <cwd>/work</cwd><shell>bash</shell><network access="restricted"/>
        <filesystem><permission_profile type="disabled"><file_system type="unrestricted"/></permission_profile></filesystem>
      </environment>
      <environment id="builder"><cwd>/build</cwd><status>failed</status><error>Connection failed</error></environment>
      <environment id="old" status="unavailable"/>
    </environments>
    <current_date_utc>2026-12-27</current_date_utc>
    <thread_network_requirements><network enabled="true"><allowed>docs.example.org</allowed></network></thread_network_requirements>
    <subagents><agent name="/root/worker"/></subagents>
  </environment_context>
</turn>
```

```xml
<turn>
  <environment_context><environment id="local"/><environment id="builder"/></environment_context>
</turn>
```

### Network and filesystem branches

The first two examples above also exercise these selectors. The [single layout](../../codex/codex-rs/core/src/context/world_state/environment.rs#L576-L586) and [per-environment layout](../../codex/codex-rs/core/src/context/world_state/environment.rs#L613-L622) put policy at different depths. In the grouped example, `/turn/environment_context/environments/environment[@id='old' and @status='unavailable']` selects a withdrawal, not a failed environment.

| Tag | XPath | Meaning |
|---|---|---|
| `<network>` | `/turn/environment_context/network[@enabled]` | Shared [domain policy](../../codex/codex-rs/core/src/context/environment_context.rs#L472-L488). `enabled` is not the local environment's access flag. |
| `<network/>` | `/turn/environment_context/environments/environment/network/@access` | Per-environment [enabled or restricted access](../../codex/codex-rs/core/src/context/world_state/environment.rs#L813-L826). |
| `<thread_network_requirements>` | `/turn/environment_context/thread_network_requirements/network` | [Shared domain rules](../../codex/codex-rs/core/src/context/world_state/environment.rs#L175-L184) in the per-environment layout. This selects the enclosed network. |
| `<allowed>`, `<denied>` | `/turn/environment_context//network/allowed`, `/turn/environment_context//network/denied` | Nonempty comma-separated domain lists, not individual domain elements. |
| `<filesystem>` | `/turn/environment_context/filesystem`, `/turn/environment_context/environments/environment/filesystem` | [Filesystem description](../../codex/codex-rs/core/src/context/environment_context.rs#L175-L195). A [compact alternative](../../codex/codex-rs/core/src/context/environment_context.rs#L339-L365) uses prose instead of the descendants below. |
| `<workspace_roots>`, `<root>` | `/turn/environment_context//filesystem/workspace_roots/root` | Optional group, one entry per workspace root. |
| `<permission_profile>` | `/turn/environment_context//filesystem/permission_profile/@type` | [Managed, disabled or external profile](../../codex/codex-rs/core/src/context/environment_context.rs#L223-L234). |
| `<file_system>` | `/turn/environment_context//filesystem/permission_profile/file_system` | [Policy type](../../codex/codex-rs/core/src/context/environment_context.rs#L241-L266), possibly empty or with `glob_scan_max_depth`. The underscore distinguishes this from the outer `filesystem`. |
| `<entry>` | `/turn/environment_context//file_system/entry[@access]` | One [access rule](../../codex/codex-rs/core/src/context/environment_context.rs#L369-L389). Denials also carry `escalatable="false"`. |
| `<path>`, `<glob>`, `<special>` | `/turn/environment_context//entry/path`, `/turn/environment_context//entry/glob`, `/turn/environment_context//entry/special` | Mutually exclusive targets: a concrete path, a pattern or a [symbolic location](../../codex/codex-rs/core/src/context/environment_context.rs#L407-L422). Not the skill path. |

## Skills, hooks, worker updates and history

| Tag | XPath | Meaning and source |
|---|---|---|
| `<skill>` | `/turn/skill` | [Selected skill](../../codex/codex-rs/ext/skills/src/fragments.rs#L87-L126) in a user-role fragment. Instructions follow the metadata as mixed text. Use `/turn/skill/text()` for the direct text nodes, including formatting whitespace. |
| `<name>`, `<path>` | `/turn/skill/name`, `/turn/skill/path` | Skill identifier and display or main prompt path. The [host-file path](../../codex/codex-rs/ext/skills/src/host_prompt.rs#L82-L101) omits resource-access metadata. |
| `<resource_access>` | `/turn/skill/resource_access` | [Conditional](../../codex/codex-rs/ext/skills/src/extension.rs#L469-L489) for a non-prompt-visible source with a recognized tool authority. Its `authority`, `package` and `main_resource` are JSON, not child elements. |
| `<hook_prompt>` | `/turn/hook_prompt[@hook_run_id]` | A [blocking Stop hook](../../codex/codex-rs/core/src/session/turn.rs#L951-L967) can supply a continuation. [Each serialized fragment](../../codex/codex-rs/protocol/src/items.rs#L770-L798) is a separate user-role text part with [an ID attribute and text](../../codex/codex-rs/protocol/src/items.rs#L132-L139). Empty IDs are [skipped](../../codex/codex-rs/protocol/src/items.rs#L832-L841). |
| `<subagent_notification>` | `/turn/subagent_notification` | [Child status injected without starting a turn](../../codex/codex-rs/core/src/agent/control.rs#L615-L620). Its [JSON object](../../codex/codex-rs/core/src/context/subagent_notification.rs#L28-L47) contains `agent_path` and [serialized status](../../codex/codex-rs/protocol/src/protocol.rs#L2057-L2075), not XML fields. |
| `<turn_aborted>` | `/turn/turn_aborted` | [Interruption marker](../../codex/codex-rs/core/src/context/turn_aborted.rs#L27-L36). The [recording policy](../../codex/codex-rs/core/src/tasks/mod.rs#L124-L147) can omit it, use `user`, or use neutral wording in `developer`, including for an automatic session-budget stop. |
| `<user_action>` | `/turn/user_action[action='review']` | The [review task](../../codex/codex-rs/core/src/tasks/review.rs#L216-L249) writes a user-role history item after the review, distinct from the assistant's visible response. |
| `<context>`, `<action>`, `<results>` | `/turn/user_action/context`, `/turn/user_action/action`, `/turn/user_action/results` | [Completed review](../../codex/codex-rs/prompts/templates/review/exit_success.xml#L1-L7): explanation, literal `review`, then reviewer output. The [interrupted version](../../codex/codex-rs/prompts/templates/review/exit_interrupted.xml#L1-L7) says `None.` in `results`. |

```xml
<turn>
  <skill>
    <name>review</name><path>SKILL.md</path>
    <resource_access>{"authority":"example","package":"review","main_resource":"SKILL.md"}</resource_access>
    Check the diff for regressions.
  </skill>
  <hook_prompt hook_run_id="hook-1">Check the test &amp; report back.</hook_prompt>
  <subagent_notification>{"agent_path":"/root/worker","status":{"completed":"One failure."}}</subagent_notification>
  <turn_aborted>The previous turn was interrupted on purpose.</turn_aborted>
  <user_action>
    <context>User initiated a review task.</context><action>review</action>
    <results>Handle the empty input.</results>
  </user_action>
</turn>
```

These other paths do **not** imply the tags above:

- Hook [additional context](../../codex/codex-rs/core/src/hook_runtime.rs#L993) is [plain developer text](../../codex/codex-rs/core/src/context/hook_additional_context.rs#L24-L38). It is not automatically a `hook_prompt`.
- [Inter-agent messages](../../codex/codex-rs/core/src/context/inter_agent_message.rs#L52-L71) and [completion mail](../../codex/codex-rs/core/src/context/inter_agent_completion_message.rs#L30-L46) use assistant-role text with labels for message type, task, sender and payload. Do not require a `subagent_notification` for every child result.
- A [local compaction replacement](../../codex/codex-rs/core/src/compact.rs#L882) uses [plain user-role summary text](../../codex/codex-rs/core/src/context/compaction_summary.rs#L26-L40), not a fixed `<summary>` tree. [Memory read instructions and extraction evidence](../../codex/codex-rs/core/src/context/memory.rs#L21-L45) use developer and user roles respectively, both unwrapped by this fragment type.

## Keyed context, goals and unattended work

[Additional context](../../codex/codex-rs/core/src/context/world_state/additional_context.rs#L48-L81) is bounded and emitted as standalone items. [Unchanged entries](../../codex/codex-rs/core/src/context/world_state/additional_context.rs#L148-L170) may be reused. The key determines the spelling, **not** the trust level. `external_browser_info` below is a [test example](../../codex/codex-rs/core/tests/suite/additional_context.rs#L297), not a reserved name.

| Tag or family | XPath | Meaning |
|---|---|---|
| `external_` plus a key | `/turn/*[starts-with(name(),'external_')]` | Untrusted entry as `user` text. The [tool-output option](../../codex/codex-rs/core/src/session/turn.rs#L1442-L1444) instead sends a native function output with namespace `agent`, no call ID and **no XML wrapper**. |
| Application key itself | `/turn/thread_snapshot` | `developer` text. For example, [sampling an in-progress thread](../../codex/codex-rs/app-server/src/thread_sample.rs#L322-L329) adds `thread_snapshot`. No common parent named `additional_context` is emitted. |
| `<external_goal_objective>` | `/turn/external_goal_objective` | In text mode the [continuation request](../../codex/codex-rs/ext/goal/src/steering.rs#L57-L76) supplies `goal_objective` as separate untrusted context. [Goal creation](../../codex/codex-rs/ext/goal/src/tool.rs#L251-L258) can also inject it [after tool results](../../codex/codex-rs/core/src/session/turn_input.rs#L909-L921). |
| `<codex_internal_context>` | `/turn/codex_internal_context[@source]` | [User-role hidden context](../../codex/codex-rs/core/src/context/internal_model_context.rs#L81-L120) with an extension-owned [source label](../../codex/codex-rs/core/src/context/internal_model_context.rs#L129-L135). [Daemon recovery](../../codex/codex-rs/app-server/src/request_processors/daemon_continuation.rs#L91) is another producer. |
| `source="user_goal"` | `/turn/codex_internal_context[@source='user_goal']` | [Explicit user goal edit, status change or clear](../../codex/codex-rs/core/src/context/user_goal.rs#L85-L118). The [history recorder](../../codex/codex-rs/core/src/session/retained_context.rs#L151-L166) records this without waking the thread. The [authorization classifier](../../codex/codex-rs/core/src/context/contextual_user_message.rs#L47-L60) distinguishes it from background steering. |
| `source="goal"` | `/turn/codex_internal_context[@source='goal']` | [Goal steering](../../codex/codex-rs/ext/goal/src/steering.rs#L49-L76), including continuation, budget exhaustion and objective updates. |
| `<objective>` | `/turn/codex_internal_context[@source='goal']/objective` | Objective inside the [budget-limit template](../../codex/codex-rs/ext/goal/templates/goals/budget_limit.md#L1-L7). |
| `<untrusted_objective>` | `/turn/codex_internal_context[@source='goal']/untrusted_objective` | Replacement objective in the [objective-edited template](../../codex/codex-rs/ext/goal/templates/goals/objective_updated.md#L1-L7). Not a universal goal field. |

```xml
<turn>
  <external_browser_info>tab one</external_browser_info>
  <thread_snapshot>The source thread is still running.</thread_snapshot>
  <codex_internal_context source="user_goal">User set the goal: "Fix the parser"</codex_internal_context>
  <codex_internal_context source="goal">Continue the active goal.</codex_internal_context>
  <external_goal_objective>Fix the parser</external_goal_objective>
  <codex_internal_context source="goal">The objective changed.
    <untrusted_objective>Fix the parser and test it.</untrusted_objective>
  </codex_internal_context>
  <codex_internal_context source="goal">The budget was reached.
    <objective>Fix the parser and test it.</objective>
  </codex_internal_context>
</turn>
```

### Scheduler, realtime and cross-thread delivery

| Tag | XPath | Evidence and meaning |
|---|---|---|
| `<heartbeat>` | `/turn/heartbeat` | **Reader contract.** [Scheduled origin](../../codex/codex-rs/history/src/heartbeat.rs#L23-L45) is separate from the string. The [history reader](../../codex/codex-rs/history/src/heartbeat.rs#L61-L103) expects a single host-marked user text part with specific whitespace, size and field restrictions. This does not establish local scheduler emission. |
| `<automation_id>`, `<current_time_iso>`, `<instructions>` | `/turn/heartbeat/automation_id`, `/turn/heartbeat/current_time_iso`, `/turn/heartbeat/instructions` | Scheduler identity, invocation timestamp and task body, in order. Lowercase `instructions` is distinct from project `INSTRUCTIONS`. |
| `<realtime_delegation>` | `/turn/realtime_delegation` | [Realtime handoff](../../codex/codex-rs/core/src/realtime_conversation.rs#L2540-L2549), [rendered for the user role](../../codex/codex-rs/core/src/context/realtime_delegation.rs#L106-L137). |
| `<source>`, `<input>`, `<transcript_delta>` | `/turn/realtime_delegation/source`, `/turn/realtime_delegation/input`, `/turn/realtime_delegation/transcript_delta` | Source appears for a transcript-tail flush, not a normal handoff. Input is escaped text. A nonempty transcript delta is optional. |
| `<startup_context>` | `/turn/startup_context` | **Realtime session prompt**, not a routine user message. The [generated context](../../codex/codex-rs/core/src/realtime_context.rs#L492-L494) can be [appended, disabled or replaced](../../codex/codex-rs/core/src/realtime_conversation.rs#L2006-L2023). |
| `<codex_delegation>` | `/turn/codex_delegation` | **Function output, not ordinary user text.** The [sender evidence reader](../../codex/codex-rs/core/src/agent/control/sender_context.rs#L26-L68) checks a named, call-ID-less delivery in selected namespaces. This is evidence of an accepted format, not proof that every child task uses it. |
| `<source_thread_id>`, `<source_orbit_id>`, `<input>` | `/turn/codex_delegation/source_thread_id`, `/turn/codex_delegation/source_orbit_id`, `/turn/codex_delegation/input` | Sender thread, optional cloud attribution, then delegated request. Sender validation is separate from the content. |

```xml
<turn>
  <heartbeat>
  <automation_id>daily_tests</automation_id>
  <current_time_iso>2026-12-27T09:00:00Z</current_time_iso>
  <instructions>
Run the tests.
  </instructions>
</heartbeat>
  <realtime_delegation>
    <source>transcript_tail_flush</source><input>Check the test.</input>
    <transcript_delta>User: Check the test.</transcript_delta>
  </realtime_delegation>
  <startup_context>Recent activity and workspace summary.</startup_context>
  <codex_delegation>
    <source_thread_id>00000000-0000-4000-8000-000000000001</source_thread_id>
    <source_orbit_id>example</source_orbit_id><input>Check the test.</input>
  </codex_delegation>
</turn>
```

## Developer context adjacent to a turn

These are **not children of the human request**. The [protocol constants](../../codex/codex-rs/protocol/src/protocol.rs#L132-L155) give the spellings. The producers below give the role and purpose. Most bodies are text, not fixed XML subtrees. Ordinary [developer instructions](../../codex/codex-rs/core/src/context/developer_instructions.rs#L29-L43) can also be unmarked.

| Tag | XPath | Purpose |
|---|---|---|
| `<managed_developer_instructions>` | `/turn/managed_developer_instructions` | [Managed policy](../../codex/codex-rs/core/src/context/world_state/managed_developer_instructions.rs#L38-L54). |
| `<model_switch>`, `<model_instructions>` | `/turn/model_switch`, `/turn/model_instructions` | [Ordinary model change](../../codex/codex-rs/core/src/context/model_switch_instructions.rs#L24-L39) versus [incremental instruction refresh or removal](../../codex/codex-rs/core/src/context/model_instructions.rs#L25-L52). |
| `<collaboration_mode>`, `<persistent_mode>` | `/turn/collaboration_mode`, `/turn/persistent_mode` | [Collaboration mode](../../codex/codex-rs/core/src/context/world_state/collaboration_mode.rs#L164-L177) and [persistent-mode guidance](../../codex/codex-rs/core/src/context/world_state/persistent_mode.rs#L34-L47). |
| `<developer_instructions>` | `/turn/developer_instructions` | A specific [persistent-turn budget or deadline update](../../codex/codex-rs/core/src/context/world_state/persistent_mode.rs#L192-L213), not the developer-role envelope. |
| `<multi_agent_mode>`, `<multi_agent_role>` | `/turn/multi_agent_mode`, `/turn/multi_agent_role` | [Agent mode](../../codex/codex-rs/core/src/context/multi_agent_mode_instructions.rs#L33-L42) and [assigned role guidance](../../codex/codex-rs/prompts/src/multi_agent_instructions.rs#L52-L64). |
| `<model_catalog>`, `<model_catalog_change>` | `/turn/model_catalog`, `/turn/model_catalog_change` | [Spawn choices or withdrawal](../../codex/codex-rs/core/src/context/world_state/model_catalog.rs#L110-L127) versus [stale choices notice](../../codex/codex-rs/core/src/context/world_state/model_catalog.rs#L200-L215). |
| `<apps_instructions>`, `<catalog_apps_instructions>` | `/turn/apps_instructions`, `/turn/catalog_apps_instructions` | [App guidance and catalog guidance](../../codex/codex-rs/core/src/context/apps_instructions.rs#L28-L74). |
| `<skills_instructions>` | `/turn/skills_instructions` | [Available skills catalog](../../codex/codex-rs/ext/skills/src/fragments.rs#L42-L66), not a parent for loaded `skill` fragments. |
| `<plugins_instructions>`, `<recommended_plugins>` | `/turn/plugins_instructions`, `/turn/recommended_plugins` | [Available plugins](../../codex/codex-rs/core/src/context/available_plugins_instructions.rs#L28-L44) and [recommendations](../../codex/codex-rs/core/src/context/recommended_plugins_instructions.rs#L43-L63). The latter can occur in older user-role history. |
| `<tools>`, `<mcp_tools>` | `/turn/tools`, `/turn/mcp_tools` | [Tool listing update](../../codex/codex-rs/core/src/context/world_state/tools.rs#L257-L264) and [Model Context Protocol unavailability notice on certain forks](../../codex/codex-rs/core/src/session/mod.rs#L2142-L2152). Neither replaces native call records. |
| `<environments_instructions>`, `<command_sessions>` | `/turn/environments_instructions`, `/turn/command_sessions` | [How to use environments](../../codex/codex-rs/core/src/context/environments_instructions.rs#L16-L33) versus [live shell session IDs and lifecycle labels](../../codex/codex-rs/core/src/context/world_state/command_sessions.rs#L87-L110). |
| `<environment>`, `<thread_defaults>` | `/turn/environment[@id]`, `/turn/thread_defaults` | [Scopes for permission changes](../../codex/codex-rs/core/src/context/world_state/permissions.rs#L294-L325). The surrounding literal `<permissions instructions>` and `</permissions instructions>` [are not valid XML](../../codex/codex-rs/prompts/src/permissions_instructions.rs#L338-L351). The fixture escapes those delimiters. |
| `<git_attribution>` | `/turn/git_attribution` | [Commit and pull request attribution policy](../../codex/codex-rs/ext/git-attribution/src/world_state.rs#L31-L47). |
| `<context_window>`, `<context_window_guidance>` | `/turn/context_window`, `/turn/context_window_guidance` | [Window description and optional hints](../../codex/codex-rs/core/src/context/token_budget_context.rs#L58-L108) versus [window management instructions](../../codex/codex-rs/core/src/context/token_budget_context.rs#L150-L170). The former can span text parts or become an unwrapped `agent.thread_hint` function output. |
| `<rollout_budget>` | `/turn/rollout_budget` | [Shared budget remaining](../../codex/codex-rs/core/src/context/rollout_budget.rs#L16-L33), not necessarily literal tokenizer units. |
| `<current_time_reminder>`, `<current_time_unavailable>` | `/turn/current_time_reminder`, `/turn/current_time_unavailable` | [Clock reading or failure](../../codex/codex-rs/core/src/context/current_time_reminder.rs#L36-L81), not fields of an environment date. |
| `<image_resize_notice>` | `/turn/image_resize_notice` | [Dimensions changed](../../codex/codex-rs/core/src/context/image_resize_notice.rs#L42-L75) for an earlier user or tool image. |
| `<content_filter_guidance>`, `<user_verification_notice>` | `/turn/content_filter_guidance`, `/turn/user_verification_notice` | [Filtering feedback](../../codex/codex-rs/core/src/context/content_filter_guidance.rs#L17-L30) and [verification required](../../codex/codex-rs/core/src/context/user_verification_notice.rs#L11-L28), not the verification challenge itself. |
| `<realtime_conversation>`, `<side_conversation>` | `/turn/realtime_conversation`, `/turn/side_conversation` | [Realtime start](../../codex/codex-rs/core/src/context/realtime_start_instructions.rs#L17-L28) or [end](../../codex/codex-rs/core/src/context/realtime_end_instructions.rs#L31-L51) and [side-conversation policy](../../codex/codex-rs/context-fragments/src/side_conversation.rs#L74-L87). |

```xml
<turn>
  <managed_developer_instructions>Workspace policy</managed_developer_instructions>
  <model_switch>New model instructions</model_switch><model_instructions>Instructions changed</model_instructions>
  <collaboration_mode>Plan</collaboration_mode><persistent_mode>Working rules</persistent_mode>
  <developer_instructions>Deadline changed</developer_instructions>
  <multi_agent_mode>Delegation rules</multi_agent_mode><multi_agent_role>Reviewer</multi_agent_role>
  <model_catalog>Available models</model_catalog><model_catalog_change>Choices changed</model_catalog_change>
  <apps_instructions>Connected apps</apps_instructions><catalog_apps_instructions>App catalog</catalog_apps_instructions>
  <skills_instructions>Available skills</skills_instructions><plugins_instructions>Enabled plugins</plugins_instructions>
  <recommended_plugins>Suggested plugins</recommended_plugins>
  <tools>Tool updates</tools><mcp_tools>MCP tools are unavailable for this request.</mcp_tools>
  <environments_instructions>How to select a workspace</environments_instructions>
  <command_sessions>Running: 42</command_sessions>
  &lt;permissions instructions&gt;<environment id="local">Local restrictions</environment>&lt;/permissions instructions&gt;
  &lt;permissions instructions&gt;<thread_defaults>Thread restrictions</thread_defaults>&lt;/permissions instructions&gt;
  <git_attribution>Attribution policy</git_attribution>
  <context_window>Window description</context_window><context_window_guidance>Manage history</context_window_guidance>
  <rollout_budget>Shared budget remaining</rollout_budget>
  <current_time_reminder>It is 09:00.</current_time_reminder><current_time_unavailable>failed to read current time</current_time_unavailable>
  <image_resize_notice>Image 1 was resized.</image_resize_notice>
  <content_filter_guidance>Filtering notice</content_filter_guidance>
  <user_verification_notice>User verification is required.</user_verification_notice>
  <realtime_conversation>Realtime ended</realtime_conversation><side_conversation>Side chat policy</side_conversation>
</turn>
```

## Specialist requests, stored formats and exclusions

The following are **separate input contexts**. Guardian is the action reviewer. Its evidence is not an extra instruction from the human in the main session.

| Tag | XPath | Meaning and evidence |
|---|---|---|
| `<guardian_tool_descriptions>` | `/turn/guardian_tool_descriptions` | [User-role tool descriptions](../../codex/codex-rs/guardian-context/src/guardian_tool_descriptions.rs#L37-L53) for the reviewer. |
| `<guardian_context_omission>` | `/turn/guardian_context_omission` | [User-role warning](../../codex/codex-rs/core/src/context/guardian_budget_omission.rs#L16-L32) that review evidence was cut. |
| `<guardian_sync_review>` | `/turn/guardian_sync_review` | [Prior review](../../codex/codex-rs/guardian-context/src/reviews.rs#L61-L67) with [developer attribution](../../codex/codex-rs/core/src/context/guardian_review_evidence.rs#L30-L43). It applies to the original action. |
| `<node_repl_review_evidence>`, `<omitted/>` | `/turn/node_repl_review_evidence`, `/turn/node_repl_review_evidence/omitted/@node_repl_responses` | [User-role tool evidence](../../codex/codex-rs/guardian-context/src/preparation/repl.rs#L181-L234) can span text and native images. The optional marker counts omitted responses. |
| `<truncated/>` | `/turn//truncated` | [Inline truncation marker](../../codex/codex-rs/guardian-context/src/truncation.rs#L49-L64) with an estimate. A [preview](../../codex/codex-rs/guardian-context/src/action.rs#L182) can also contain an attribute-free marker as string data. |
| `<conversation>`, `<message>` | `/turn/conversation`, `/turn/conversation/message[@role='user']` | The terminal UI's [title suggestion helper](../../codex/codex-rs/tui/src/app/thread_title.rs#L575-L591) packages [escaped excerpts](../../codex/codex-rs/tui/src/app/thread_title.rs#L529-L539). The attribute labels a historical speaker, not an API message. |

```xml
<turn>
  <guardian_tool_descriptions>Tool descriptions</guardian_tool_descriptions>
  <guardian_context_omission>Evidence shortened</guardian_context_omission>
  <guardian_sync_review>Earlier decision</guardian_sync_review>
  <node_repl_review_evidence>Output text<omitted node_repl_responses="2" reason="resource_bounds"/></node_repl_review_evidence>
  Start of excerpt<truncated omitted_approx_tokens="120"/>end of excerpt
</turn>
```

```xml
<turn>
  <conversation>
    <message role="user">Check &lt;example&gt;.</message>
    <message role="assistant">I found one failure.</message>
  </conversation>
</turn>
```

- **Recognized, not current emitters:** [legacy board messages](../../codex/codex-rs/core/src/context/agent_message_board_notification.rs#L17-L27) used `agent_message_board_notification`. The [internal context reader](../../codex/codex-rs/core/src/context/internal_model_context.rs#L98-L126) still accepts `goal_context`. [Saved user context](../../codex/codex-rs/core/src/context/contextual_user_message.rs#L21-L44) includes older plugin recommendations. The [rollback classifier](../../codex/codex-rs/core/src/event_mapping.rs#L36-L59) also knows `personality_spec` and the old `token_budget` prefix. Prefix recognition is not a current schema.
- **Preview and import:** [Page-comment preview extraction](../../codex/codex-rs/app-server-protocol/src/turn_metadata_extractors/agents.rs#L76-L89) knows a closing `page-comment-context` marker and Markdown request headings. [External session migration](../../codex/codex-rs/external-agent-migration/src/sessions/title.rs#L6-L15) recognizes other products' command and reminder tags. Neither is the ordinary Codex input formatter.
- **Native structures and plain delimiters:** [Function, custom, Model Context Protocol and search outputs](../../codex/codex-rs/protocol/src/models.rs#L925-L977) use native fields, not a generic XML result. Guardian [sender context](../../codex/codex-rs/core/src/context/guardian_sender_messages.rs#L32-L48) and [permission context](../../codex/codex-rs/guardian-context/src/permissions.rs#L29-L41) use textual boundary lines. [Plan](../../codex/codex-rs/utils/stream-parser/src/proposed_plan.rs#L7) and [memory-citation](../../codex/codex-rs/utils/stream-parser/src/citation.rs#L11) markers parsed from assistant streams are not evidence of injected user tags.
