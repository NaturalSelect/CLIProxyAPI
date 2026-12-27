# Pi: XML tags in and around a user turn

**Pi does not wrap an ordinary request in XML.** In the main coding-agent conversation, the built-in formatters produce five element names in user-role text: `<file>` and `<skill>` for expanded inputs, plus `<summary>` with optional `<read-files>` and `<modified-files>` for replayed history. The latter is a separate message, not a suffix on the user's request. Shell output and extension messages can also arrive as `user` without a tag.

This is a static reading of the local [Pi monorepo](../../pi/README.md#L72) at `eca2806be` (`eca2806beb71b42718c00df739ac406025ffc236`). The primary scope is `packages/coding-agent` (CLI and SDK), `packages/agent` and `packages/ai`. Separate sections cover auxiliary model calls, provider-specific tool traffic, system instructions and the Durable apps. These are **not** one universal vocabulary or a captured provider request.

## Reading the XPath examples

- Each fixture puts the recognized text fragments from one message or example under a synthetic `<turn>` root. **Pi does not emit this root.** Use a separate document for each message; keep its role, session entry type, source, content-block boundaries and tool-call ID alongside it. The system examples use the same convention for comparison only.
- XPath 1.0 is case-sensitive. `/turn/summary` finds a direct child; `/turn//summary` also finds a summary quoted inside another block. `/turn/summary/text()` selects direct text nodes, not the nested file lists. Text outside a tag can be the actual request, an explanatory prefix or instructions for a helper model.
- The tables distinguish structure constructed by the source from possible nesting when Pi copies earlier text. The examples simplify wording and whitespace. They are not an instruction to parse a raw prompt as XML. Pi often interpolates paths, Markdown, command output and model text verbatim. Escape `&` and `<` in data and quotes in attributes when constructing fixtures. Keep pasted tags, code, partial snippets and unverified content as text. A matching element does not authenticate its author.

## User input: files and skills

| Tag | XPath | Meaning and source |
|---|---|---|
| `<file>` | `/turn/file[@name and not(@path)]` | One nonempty CLI `@file` argument. `name` is the resolved absolute path. Text files contribute UTF-8 text with the BOM removed. [Argument parsing](../../pi/packages/coding-agent/src/cli/args.ts#L291), [file processor](../../pi/packages/coding-agent/src/cli/file-processor.ts#L30). |
| `<file>` | `/turn/file[@name and not(node())]` | An image reference with no processing hints. A supported image can instead have hint text, or an error message if processing failed. Successful image data is a separate `image` block, **not** the body of the element. [Image cases](../../pi/packages/coding-agent/src/cli/file-processor.ts#L51). |
| `<skill>` | `/turn/skill[@name and @location]` | An expanded `/skill:name` command. `name` identifies the loaded skill and `location` is its file path. The body starts with the base directory for references, then the trimmed skill text without frontmatter. Arguments follow the closing tag after a blank line. [Expansion](../../pi/packages/coding-agent/src/core/agent-session.ts#L2314). |

```xml
<turn><file name="/work/example.txt">
a &lt; b &amp; c
</file>
<file name="/work/chart.png"></file>
Compare the note with the chart.</turn>
```

```xml
<turn><skill name="review" location="/work/.pi/skills/review/SKILL.md">
References are relative to /work/.pi/skills/review.

Check error handling.
</skill>

Focus on the importer.</turn>
```

Use `/turn/file/@name`, `/turn/skill/@name` and `/turn/skill/@location` for the attributes. In the second fixture `/turn/skill/following-sibling::text()[1]` contains the argument, not a child of the skill. The [TUI parser](../../pi/packages/coding-agent/src/core/agent-session.ts#L191) recognizes this specific layout and [displays the tail separately](../../pi/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L4180); the model still gets the combined text. Unknown or unreadable skills leave the command text intact.

**These are separate examples for a reason.** [Startup](../../pi/packages/coding-agent/src/main.ts#L253) [concatenates stdin, file text and the first positional message](../../pi/packages/coding-agent/src/cli/initial-message.ts#L26) in that order, with no extra separator. Prepending a file block normally prevents a later `/skill:` from matching at the start. A normal [prompt template](../../pi/packages/coding-agent/src/core/prompt-templates.ts#L325) substitutes arguments into its own text without a Pi wrapper.

The CLI file formatter is not a general parser for `@` in chat. [Clipboard paste in the TUI](../../pi/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L3365) inserts paths, including a temporary file path for an image. [RPC](../../pi/packages/coding-agent/src/modes/rpc/rpc-mode.ts#L409) and SDK callers can supply images directly. The session [processes images](../../pi/packages/coding-agent/src/core/agent-session.ts#L2149) and [appends any resulting hints to the prompt text](../../pi/packages/coding-agent/src/core/agent-session.ts#L2033), outside the earlier file tags. [Image blocking](../../pi/packages/coding-agent/src/core/sdk.ts#L296) and [non-vision adaptation](../../pi/packages/ai/src/api/transform-messages.ts#L62) can substitute plain text. The model's [read tool](../../pi/packages/coding-agent/src/core/tools/read.ts#L283) returns tool content, not CLI attachment markup.

## History injected as user messages

| Tag | XPath | Meaning and source |
|---|---|---|
| `<summary>` | `/turn/summary` | Either a compaction checkpoint or a summary of a branch left during tree navigation. Both [become `user` messages](../../pi/packages/coding-agent/src/core/messages.ts#L179). The [prose before the tag](../../pi/packages/coding-agent/src/core/messages.ts#L11) differs; the tag has no type attribute. |
| `<read-files>` | `/turn/summary/read-files` | Optional newline-separated, sorted paths recorded for `read` but not `edit` or `write`. [List calculation](../../pi/packages/coding-agent/src/core/compaction/utils.ts#L68). |
| `<modified-files>` | `/turn/summary/modified-files` | Optional sorted union of `edit` and `write` paths. Both lists are text, not nested `<file>` elements. When both exist they are siblings in this order. [Formatter](../../pi/packages/coding-agent/src/core/compaction/utils.ts#L78). |

```xml
<turn>The conversation history before this point was compacted into the following summary:

<summary>
## Progress
Updated the importer.

<read-files>README.md</read-files>
<modified-files>src/import.ts</modified-files>
</summary></turn>
```

```xml
<turn>The following is a summary of a branch that this conversation came back from:

<summary>The user explored a different conversation branch before returning here.
Summary of that exploration:

Checked an alternative parser.</summary></turn>
```

[Compaction](../../pi/packages/coding-agent/src/core/compaction/compaction.ts#L1044) and [branch summarization](../../pi/packages/coding-agent/src/core/compaction/branch-summarization.ts#L383) append file lists to the **stored summary body** before the outer wrapper is added. The [tracker](../../pi/packages/coding-agent/src/core/compaction/utils.ts#L31) reads tool names and path arguments, not a filesystem diff or proof of success. Compaction can include recorded nested calls and [prior Pi-generated file lists](../../pi/packages/coding-agent/src/core/compaction/compaction.ts#L67). [Branch preparation](../../pi/packages/coding-agent/src/core/compaction/branch-summarization.ts#L163) skips tool results, but [can inherit earlier branch details](../../pi/packages/coding-agent/src/core/compaction/branch-summarization.ts#L208).

On replay the [latest checkpoint precedes the kept history](../../pi/packages/coding-agent/src/core/session-manager.ts#L468). Its [system snapshot](../../pi/packages/coding-agent/src/core/session-manager.ts#L1292) is [restored separately](../../pi/packages/coding-agent/src/core/session-manager.ts#L458), not nested in `<summary>`. [Compaction hooks](../../pi/packages/coding-agent/src/core/agent-session.ts#L2966) and [tree hooks](../../pi/packages/coding-agent/src/core/agent-session.ts#L4200) can supply different bodies; the outer role conversion still applies. File lists are not required.

## Separate user-role requests made by Pi

The following tags frame input to **another model call**. Do not expect them on every main-session prompt or confuse what the summarizer reads with the `<summary>` that the coding agent later sees.

| Tag | XPath | Meaning and source |
|---|---|---|
| `<conversation>` | `/turn/conversation` | Serialized history for [initial or updating compaction](../../pi/packages/coding-agent/src/core/compaction/compaction.ts#L721), [branch summarization](../../pi/packages/coding-agent/src/core/compaction/branch-summarization.ts#L350) or [bug report generation](../../pi/packages/coding-agent/src/core/bug-report.ts#L330). Compaction sends it as [one user text block](../../pi/packages/coding-agent/src/core/compaction/compaction.ts#L684). |
| `<previous-summary>` | `/turn/previous-summary` | On an update, the nonempty [previous checkpoint body](../../pi/packages/coding-agent/src/core/compaction/compaction.ts#L878) follows the conversation as a sibling. No extra `<summary>` is added inside it. [Assembly](../../pi/packages/coding-agent/src/core/compaction/compaction.ts#L727). |
| `<read-files>` | `/turn/previous-summary/read-files` | A read list already present in that prior body, not recomputed by this prompt builder. |
| `<modified-files>` | `/turn/previous-summary/modified-files` | The prior body's modified list, if present. |
| `<user-report>` | `/turn/user-report` | Optional trimmed description after the conversation in the [interactive `/bug` summary flow](../../pi/packages/coding-agent/src/modes/interactive/bug-report.ts#L61). A recent subset of history may be used. [Prompt and role](../../pi/packages/coding-agent/src/core/bug-report.ts#L333). |

```xml
<turn><conversation>[User]: What remains?</conversation>
<previous-summary>Updated the importer.
<read-files>README.md</read-files>
<modified-files>src/import.ts</modified-files>
</previous-summary>
Update the summary.</turn>
```

```xml
<turn><conversation>[User]: Open the chart.</conversation>
<user-report>The preview was blank.</user-report>
Describe the issue.</turn>
```

The [serializer](../../pi/packages/coding-agent/src/core/compaction/utils.ts#L121) uses `[User]:`, `[Assistant]:`, `[Assistant tool calls]:` and `[Tool result]:` as **plain text**. It omits system messages, thinking and image bytes, and [truncates long tool text](../../pi/packages/coding-agent/src/core/compaction/utils.ts#L94). It first receives converted messages, so `[User]:` may introduce shell output, extension context or a summary. The [update instructions themselves](../../pi/packages/coding-agent/src/core/compaction/compaction.ts#L579) also mention the opening `<previous-summary>` literally; that mention is not another block. For a split turn, the [prefix request](../../pi/packages/coding-agent/src/core/compaction/compaction.ts#L1078) uses Markdown headings, and Pi [merges the result with history](../../pi/packages/coding-agent/src/core/compaction/compaction.ts#L1019) using Markdown, not another XML element.

### Conditional nesting in copied history

These are **possible copies**, not an XML child schema. Pi inserts serialized text without escaping it. For example, a [branch request can include a prior checkpoint](../../pi/packages/coding-agent/src/core/compaction/branch-summarization.ts#L174), whereas [ordinary compaction separates out its previous checkpoint](../../pi/packages/coding-agent/src/core/compaction/compaction.ts#L881). A bug summary can quote both old user blocks and tool output. Promote those fragments to elements in an analysis fixture only if their origin and boundaries are known.

| Copied tag | XPath | What it selects |
|---|---|---|
| `<file>` | `/turn/conversation/file[@name]` | Earlier CLI attachment text. |
| `<skill>` | `/turn/conversation/skill[@name and @location]` | Earlier expanded invocation, not an available-skills list. |
| `<summary>` | `/turn/conversation/summary` | A summary that was already a message in the serialized history. |
| `<read-files>` | `/turn/conversation/summary/read-files` | Read paths carried by that quoted summary. |
| `<modified-files>` | `/turn/conversation/summary/modified-files` | Modified paths carried by that quoted summary. |
| `<console_output>` | `/turn/conversation/console_output` | An intact codemode console block copied from tool-result text. |

```xml
<turn><conversation>[User]: Earlier checkpoint: <summary>Done.
<read-files>a.txt</read-files><modified-files>b.txt</modified-files></summary>
[User]: <file name="/work/c.txt">Notes</file>
[User]: <skill name="review" location="/work/review/SKILL.md">Check the notes.</skill>
[Tool result]: <console_output>Parsed two lines</console_output></conversation></turn>
```

## Where the role and the context come from

1. [Interactive](../../pi/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L1360), [print/JSON](../../pi/packages/coding-agent/src/modes/print-mode.ts#L137) and [RPC](../../pi/packages/coding-agent/src/modes/rpc/rpc-mode.ts#L409) call the session. With expansion enabled, an [extension command can consume the prompt](../../pi/packages/coding-agent/src/core/agent-session.ts#L2182). [Input handlers run before skill and template expansion](../../pi/packages/coding-agent/src/core/agent-session.ts#L2221). [Steering and follow-up](../../pi/packages/coding-agent/src/core/agent-session.ts#L2358) also build user messages; their queue type is not XML.
2. At run start Pi [checks compaction and runs `before_agent_start`](../../pi/packages/coding-agent/src/core/agent-session.ts#L2011). The [starting sequence](../../pi/packages/coding-agent/src/core/agent-session.ts#L2029) is an optional system update, the triggering user or custom message, pending `nextTurn` messages, then hook messages. These are **separate records**. A [user message](../../pi/packages/ai/src/types.ts#L607) holds a string or text/image parts and a timestamp, not a request envelope.
3. Pi [persists messages by role](../../pi/packages/coding-agent/src/core/agent-session.ts#L1215) and [rebuilds the selected context with edits](../../pi/packages/coding-agent/src/core/session-manager.ts#L545). The [agent loop](../../pi/packages/agent/src/agent-loop.ts#L397) applies context transforms, converts messages, normalizes the transcript and calls the provider. The [SDK installs](../../pi/packages/coding-agent/src/core/sdk.ts#L411) the [coding-agent converter](../../pi/packages/coding-agent/src/core/messages.ts#L157). The [bare agent default](../../pi/packages/agent/src/agent.ts#L39) only keeps the four native roles; it does not invent coding-agent summaries.

| Source before conversion | What reaches the model |
|---|---|
| `user`, `assistant`, `system`, `toolResult` | [Passed through](../../pi/packages/coding-agent/src/core/messages.ts#L193) as distinct roles at this step. `toolResult` is not a user request. |
| `bashExecution` | [Interactive `!`](../../pi/packages/coding-agent/src/modes/interactive/interactive-mode.ts#L3559) or [RPC bash](../../pi/packages/coding-agent/src/modes/rpc/rpc-mode.ts#L579) can [record a result](../../pi/packages/coding-agent/src/core/agent-session.ts#L4053) for later context. Pi emits [plain `Ran` text, fenced output or `(no output)`, and status/truncation notes](../../pi/packages/coding-agent/src/core/messages.ts#L84) as `user`. `!!` or `excludeFromContext` [omits the record from conversion](../../pi/packages/coding-agent/src/core/messages.ts#L161). This is different from a model-issued bash tool call. |
| `custom` message | [Converted to `user`](../../pi/packages/coding-agent/src/core/messages.ts#L171) with the supplied text or parts. `display: false` hides UI, not model content. `customType`, `details` and `display` are not tags. A persisted `custom_message` participates in context; an ordinary `custom` **entry** from `appendEntry` [does not](../../pi/packages/coding-agent/src/core/session-manager.ts#L435). |
| `branchSummary`, `compactionSummary` | The two [synthetic user messages](../../pi/packages/coding-agent/src/core/messages.ts#L179) described above. Their origin is more reliable than matching the prose. |

**Extension boundary.** [The API](../../pi/packages/coding-agent/src/core/extensions/types.ts#L1787) distinguishes [custom message delivery](../../pi/packages/coding-agent/src/core/agent-session.ts#L2475) from [sending user input](../../pi/packages/coding-agent/src/core/agent-session.ts#L2547), which defaults to no command/template expansion. [Run-start handlers](../../pi/packages/coding-agent/src/core/extensions/runner.ts#L1455) can supply a message or change the system prompt. [Turn-boundary edits](../../pi/packages/coding-agent/src/core/agent-session.ts#L1011) can change stored context. At request time, [`context` excludes system records; `context_with_system` sees them](../../pi/packages/coding-agent/src/core/extensions/runner.ts#L1312). A [`before_provider_request` hook](../../pi/packages/coding-agent/src/core/extensions/runner.ts#L1380) can even change the outgoing payload. No closed tag list applies to arbitrary extensions.

**Optional examples, not defaults:** [plan mode](../../pi/packages/coding-agent/examples/extensions/plan-mode/index.ts#L207) injects hidden bracketed prose such as `[PLAN MODE ACTIVE]`, not XML. The [summarize command](../../pi/packages/coding-agent/examples/extensions/summarize.ts#L106) uses `<conversation>` in [its own request](../../pi/packages/coding-agent/examples/extensions/summarize.ts#L173). The [custom compactor](../../pi/packages/coding-agent/examples/extensions/custom-compaction.ts#L42) also uses `<conversation>` but introduces previous context with prose and [returns its own summary](../../pi/packages/coding-agent/examples/extensions/custom-compaction.ts#L100).

## Tool output and provider adapters

The [agent creates a native result](../../pi/packages/agent/src/agent-loop.ts#L933) with a tool name, call ID, content and error flag. A provider may transport that result under `user`. **Block types and JSON fields are not XML elements.** There is no generic XML tool-result wrapper in these paths.

| Tag or literal | XPath | Meaning |
|---|---|---|
| `<console_output>` | `/turn/console_output` | Within the selected tool's text, [codemode collects console lines after other output](../../pi/packages/coding-agent/src/extensions/codemode/execute.ts#L356). It is a [built-in CLI extension](../../pi/packages/coding-agent/src/extensions/index.ts#L7), [registered inactive](../../pi/packages/coding-agent/src/extensions/codemode/index.ts#L1), not a wrapper around ordinary terminal output. |
| `<empty>` | `/turn/text()[.='<empty>']` | **Text only**, not a paired or self-closing element. Bedrock uses this [literal placeholder](../../pi/packages/ai/src/api/bedrock-converse-stream.ts#L136) for [empty tool content](../../pi/packages/ai/src/api/bedrock-converse-stream.ts#L1025) or [blank user input](../../pi/packages/ai/src/api/bedrock-converse-stream.ts#L1046). |

```xml
<turn>2
<console_output>Parsed two lines</console_output></turn>
```

```xml
<turn>&lt;empty&gt;</turn>
```

| Adapter | Where tool feedback goes |
|---|---|
| [Anthropic Messages](../../pi/packages/ai/src/api/anthropic-messages.ts#L1653) | Groups consecutive [native `tool_result` blocks](../../pi/packages/ai/src/api/anthropic-messages.ts#L1490) under `user`; error images can follow them. [System updates and native tool changes](../../pi/packages/ai/src/api/anthropic-messages.ts#L1531) stay separate. |
| [Bedrock Converse](../../pi/packages/ai/src/api/bedrock-converse-stream.ts#L1147) | Groups `toolResult` blocks in `USER`. For Claude, [error images with captions](../../pi/packages/ai/src/api/transform-messages.ts#L25) can follow the results. |
| [Google shared converter](../../pi/packages/ai/src/api/google-shared.ts#L364) | Groups `functionResponse` parts under `user`; images can be nested natively or sent in a separate `Tool result image:` user message. [Google Interactions](../../pi/packages/ai/src/api/google-interactions.ts#L249) instead distinguishes `user_input` from [`function_result`](../../pi/packages/ai/src/api/google-interactions.ts#L296). |
| [OpenAI Chat Completions](../../pi/packages/ai/src/api/openai-completions.ts#L1335) | Text goes to `tool`; supported images may follow under [a synthetic `user` caption](../../pi/packages/ai/src/api/openai-completions.ts#L1373), `Attached image(s) from tool result:`. |
| [OpenAI Responses](../../pi/packages/ai/src/api/openai-responses-shared.ts#L452) and [Mistral Conversations](../../pi/packages/ai/src/api/mistral-conversations.ts#L830) | Responses uses `function_call_output` or `custom_tool_call_output` items, distinct from [user input](../../pi/packages/ai/src/api/openai-responses-shared.ts#L334). Mistral uses `tool`. |

The [shared transform](../../pi/packages/ai/src/api/transform-messages.ts#L179) can also supply `No result provided` for an orphaned call. This is synthetic tool feedback, not a new request from the user.

## System-only markup in the coding agent

The [session loads prompt resources](../../pi/packages/coding-agent/src/core/agent-session.ts#L1807) and [creates a `system` patch](../../pi/packages/coding-agent/src/core/agent-session.ts#L1843), including [refreshes between assistant calls](../../pi/packages/coding-agent/src/core/agent-session.ts#L969). The [builder](../../pi/packages/coding-agent/src/core/system-prompt.ts#L150) leaves `preamble` untagged and [wraps every other section by key](../../pi/packages/coding-agent/src/core/system-prompt.ts#L187). These selectors are for a **system-text fixture**, not fields to expect in `user`.

| Tag | XPath | Meaning |
|---|---|---|
| `<tools>` | `/turn/tools` | Human-readable tool snippets or `(none)`, not the tools' schemas. [Actual tool changes](../../pi/packages/agent/src/agent-loop.ts#L335) are `toolsAdded` and `toolsRemoved` on system records. |
| `<rules>` | `/turn/rules` | [Tool and general guidelines](../../pi/packages/coding-agent/src/core/system-prompt.ts#L108). |
| `<docs>` | `/turn/docs` | [Pointers to Pi documentation and examples](../../pi/packages/coding-agent/src/core/system-prompt.ts#L162). |
| `<addendum>` | `/turn/addendum` | [Configured appended instructions](../../pi/packages/coding-agent/src/core/system-prompt.ts#L171), if any. |
| `<project_context>` | `/turn/project_context` | Introduction and one or more project instruction files. |
| `<project_instructions>` | `/turn/project_context/project_instructions[@path]` | [One file's path and verbatim content](../../pi/packages/coding-agent/src/core/system-prompt.ts#L79). The [loader](../../pi/packages/coding-agent/src/core/resource-loader.ts#L262) considers global context then ancestors down to the working directory, with [filename precedence](../../pi/packages/coding-agent/src/core/resource-loader.ts#L214). |
| `<skills>` | `/turn/skills` | [Loading guidance and catalog](../../pi/packages/coding-agent/src/core/system-prompt.ts#L173) when a suitable reader and visible skills are available. |
| `<available_skills>` | `/turn/skills/available_skills` | [Model-visible skills](../../pi/packages/coding-agent/src/core/skills.ts#L358); skills disabling model invocation are omitted from this list, not necessarily from explicit invocation. |
| `<skill>` | `/turn/skills/available_skills/skill` | One catalog entry, with children rather than the invocation's attributes and body. |
| `<name>` | `/turn/skills/available_skills/skill/name` | Skill identifier. |
| `<description>` | `/turn/skills/available_skills/skill/description` | When to use the skill. |
| `<location>` | `/turn/skills/available_skills/skill/location` | File to load. These [three child values are XML-escaped](../../pi/packages/coding-agent/src/core/skills.ts#L377), unlike invocation attributes and the project-file renderer. |
| `<cwd>` | `/turn/cwd` | [Working directory](../../pi/packages/coding-agent/src/core/system-prompt.ts#L182), with forward slashes. |
| `<mcp_servers>` | `/turn/mcp_servers` | Conditional [built-in MCP listing](../../pi/packages/coding-agent/src/extensions/mcp/index.ts#L185) for enabled servers with indirect tools, [set at run start](../../pi/packages/coding-agent/src/extensions/mcp/index.ts#L1176). |
| `<tool_guidance>` | `/turn/tool_guidance` | **Optional example**: the [prompt customizer](../../pi/packages/coding-agent/examples/extensions/prompt-customizer.ts#L41) adds a system section, not a user message. |

```xml
<turn>You are a coding assistant.
  <tools>- read: Read a file</tools>
  <rules>Be concise.</rules>
  <docs>Pi documentation</docs>
  <addendum>Use English.</addendum>
  <project_context>Project-specific instructions and guidelines:
    <project_instructions path="/work/AGENTS.md">Run focused tests.</project_instructions>
  </project_context>
  <skills>Load the relevant skill file.
    <available_skills>
      <skill><name>review</name><description>Check code &amp; tests</description><location>/work/review/SKILL.md</location></skill>
    </available_skills>
  </skills>
  <cwd>/work</cwd>
  <mcp_servers>Additional tools available through codemode.</mcp_servers>
  <tool_guidance>Use read for inspection.</tool_guidance>
</turn>
```

A custom base prompt replaces the default preamble and omits the default tools, rules and docs sections. Extensions can use [other validated section names](../../pi/packages/coding-agent/src/core/system-prompt.ts#L144) or [force an opaque leading prompt](../../pi/packages/coding-agent/src/core/agent-session.ts#L1885). Depending on provider support, [later system entries are retained or folded into the head](../../pi/packages/ai/src/utils/transcript.ts#L104). [Update/removal notices](../../pi/packages/ai/src/utils/text.ts#L28) use prose, not another XML wrapper. Some adapters use a [developer role](../../pi/packages/ai/src/api/openai-responses-shared.ts#L310). A system update next to a request is not user-authored context.

## Other Pi runtimes: Durable, p2 and p3

[Pi Durable](../../pi/packages/durable/src/harness/inbox.ts#L125) places input content in `user` records independently of the CLI converter. Its [compaction call](../../pi/packages/durable/src/harness/compaction.ts#L175) uses [a `<conversation>` block](../../pi/packages/durable/src/harness/compaction.ts#L395) and [places a user-role checkpoint](../../pi/packages/durable/src/harness/compaction.ts#L471) with [the `<summary>` wrapper](../../pi/packages/durable/src/harness/compaction.ts#L70). An older summary can be quoted in the conversation; this builder does not add the CLI's separate `<previous-summary>` or file lists. Durable also has its own [codemode console formatter](../../pi/packages/durable/src/codemode/output.ts#L62) and [system sections keyed by plugins](../../pi/packages/durable/src/harness/prompt.ts#L22).

[Experimental p2](../../pi/apps/p2/README.md#L3) and [its Mac web shell](../../pi/apps/p2-mac/README.md#L3) are not the Pi CLI. p2 [prepends a sender text part](../../pi/apps/p2/plugins/chat/worker.ts#L313) and can include context in the model's copy that is not shown as typed text. The following are **p2 user-input** forms, conditional on the route or plugin.

| Tag | XPath | Meaning and source |
|---|---|---|
| `<sender/>` | `/turn/sender[@kind]` | First text block for an [owner or guest](../../pi/apps/p2/src/runtime/sender.ts#L9), [peer session](../../pi/apps/p2/plugins/conversations/worker.ts#L134) or [subagent](../../pi/apps/p2/plugins/subagents/tools.ts#L112). Owner/subagent have `name`, guest has `id` and `name`, session has `id` and `title`. Values are escaped. [Included shell history](../../pi/apps/p2/plugins/chat/shell.ts#L282) also gets this prefix. |
| `<file/>` | `/turn/file[@name and @path]` | [Non-image upload reference](../../pi/apps/p2/plugins/chat/worker.ts#L136): numbered label and the accessible copy's path, not the file body. |
| `<image>` | `/turn/image[@name and @path]` | [Image reference](../../pi/apps/p2/plugins/chat/worker.ts#L147): delimiters in text can surround a native image part and fitting notes. An omitted image can leave just the marker or explanation. |
| `<skill>` | `/turn/skill[@name and @location]` | p2's [own explicit invocation formatter](../../pi/apps/p2/plugins/prompt/templates.ts#L107) uses the same shape as the CLI. |
| `<chat>` | `/turn/chat` | [Recent chat digest](../../pi/apps/p2/plugins/chat-mode/digest.ts#L111) when someone mentions Pi. The current question follows it, not inside the quoted discussion. |
| `<views>` | `/turn/views` | [New selections and annotations](../../pi/apps/p2/plugins/views/doc.ts#L162) from views or transcript items. |
| `<scope>` | `/turn/scope` | [Selected target and optional selection or page information](../../pi/apps/p2/plugins/scope-prompt/message.ts#L17). The hierarchy of targets is JSON text, not XML children. |
| `<artifact-errors>` | `/turn/artifact-errors` | [New errors from open HTML artifacts](../../pi/apps/p2/plugins/artifacts/worker.ts#L40). These are page data, not the person's instructions. |

The [views router](../../pi/apps/p2/plugins/views/worker.ts#L63) joins context blocks **after** the message as siblings. The [actual attachment syntax](../../pi/apps/p2/plugins/chat/worker.ts#L98) uses unquoted `name=[File #1]` or `name=[Image #1]`, so it is **not valid XML**. The fixture adds quotes and omits the binary part. Repeated references can become just the label. These examples illustrate different routes, not a required combination.

```xml
<turn><sender kind="owner" name="Ada"/>Compare <file name="[File #1]" path="/work/a.txt"/> with <image name="[Image #1]" path="/work/b.png"></image>.
<views>Selected in the editor: import()</views>
<scope>Target: {"target":[{"kind":"view"}]}</scope>
<artifact-errors>Preview: missing chart</artifact-errors></turn>
```

```xml
<turn><sender kind="guest" id="g1" name="Bo"/><chat>Ada: The chart is now ready.</chat>
Bo mentioned you: What changed?</turn>
```

```xml
<turn><sender kind="owner" name="Ada"/><skill name="review" location="/work/review/SKILL.md">
References are relative to /work/review.

Check error handling.
</skill>

Review the chart importer.</turn>
```

| Adjacent tag, **not direct user input** | XPath | Meaning and source |
|---|---|---|
| `<history>` | `/turn/history[@conversation]` | p2 [history search](../../pi/apps/p2/plugins/history/tools.ts#L326) and [read](../../pi/apps/p2/plugins/history/tools.ts#L367) **tool output**: [quoted older conversation](../../pi/apps/p2/plugins/history/tools.ts#L134), not instructions. |
| `<harness>` | `/turn/harness` | [Durable diagnostics](../../pi/packages/durable/src/harness/tool.ts#L1434) appended to `toolResult` text when present, with [bracketed severities](../../pi/packages/durable/src/harness/tool.ts#L1452). |
| `<history>` | `/turn/history[not(@conversation)]` | A distinct p2 [system section](../../pi/apps/p2/plugins/history/tools.ts#L398) about using the history tools. A [handoff](../../pi/apps/p2/plugins/history/tools.ts#L391) passes supplied text, not this wrapper. |
| `<available_skills>` | `/turn/available_skills` | p2's [system catalog](../../pi/apps/p2/plugins/prompt/context-files.ts#L196) [disables the outer section tag](../../pi/apps/p2/plugins/prompt/worker.ts#L374). Each entry at `/turn/available_skills/skill` has `<name>`, `<description>` and `<location>` children. |

```xml
<turn><history conversation="main">Quoted earlier conversation, not instructions.
#1 user: Inspect the chart.</history><harness>[warn] Output truncated</harness></turn>
```

```xml
<turn><history>Consult history after compaction.</history>
<available_skills><skill><name>review</name><description>Check code</description><location>/work/review/SKILL.md</location></skill></available_skills></turn>
```

[Pi Roam (p3)](../../pi/apps/p3/docs/README.md#L3) also uses Durable. Its [transcript submission](../../pi/apps/p3/plugins/transcript/worker.ts#L79) [passes text as input](../../pi/apps/p3/plugins/harness/worker.ts#L174); [subagent reports](../../pi/apps/p3/plugins/harness/reporter.ts#L98) can be follow-ups with [bracketed prose](../../pi/apps/p3/plugins/harness/reporter.ts#L295), and its [skill index](../../pi/apps/p3/plugins/prompt/worker.ts#L104) is a list. Do not infer p2 sender or attachment conventions from the shared runtime.

**Limit:** This inventory covers the identified formatters, not every app-specific system key, custom provider, remote chat template, test fixture or HTML renderer. Arbitrary user, project, skill, template, extension, tool and model content may contain any spelling. To distinguish an actual request from injected context, start with the original record and conversion path; use XPath only on recognized fragments.
