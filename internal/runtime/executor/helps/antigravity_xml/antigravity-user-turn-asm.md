# Antigravity CLI: how a user turn is divided and ordered

**Antigravity assembles fields, not paragraphs.** For an ordinary completed input, it builds one user-message text in this order: optional review prose, `USER_REQUEST`, optional `ADDITIONAL_METADATA`, optional `USER_SETTINGS_CHANGE`. Raw mode uses just the sanitized response. Media and side channels travel separately. There is no corresponding fixed order for every reminder, tool result, or history update around the message.

This report describes the Cortex and OneHarness paths in the supplied executable. It is based on static inspection, not a captured provider request. The [XML inventory](xml-tags.md) covers tag meanings and XPath expressions. This report covers when the formatter emits each part and what comes before or after it.

## 1. What counts as a part?

| Unit | What Antigravity does with it |
|---|---|
| Logical turn | Can include a human submission, runtime notices, assistant actions, and tool results. These need not share a message or role. |
| User-input step | Stores the plain response, review comments, structured references, editor state, configuration, media, and other fields. Step metadata supplies the creation time. |
| Formatted text | Combines selected fields into one string. XML-like blocks and unwrapped prose coexist in that string. |
| Internal chat message | OneHarness stores the text, user role, media, side channels, and step index together. The blocks are not separate chat messages. |
| Provider request | Later processing can trim text, filter media, merge notices, or change message placement. Internal field order does not establish the order of provider-native content blocks. |

The formatter does not split `UserResponse` at blank lines, Markdown headings, lists, code fences, questions, or `@` characters. A structured reference can add information without removing the matching words from the response. Conversely, typing something that looks like a reference does not itself create metadata at this stage.

## 2. Choose the formatting path

1. **Check the step.** A missing user-input payload is an error, not an empty response. Cortex checks the step type and status first. A running, canceled, interrupted, waiting, or failed step can yield status or error text instead of a delivered request.
2. **Check `UseRawUserMessage`.** If enabled, return the Unicode-sanitized `UserResponse` as the text. Skip review prose, all wrappers, metadata, and model-change text. Native media extraction, side channels, and later message processing still have their own paths.
3. **Otherwise, build the normal text** in the order below, join the sections, and sanitize Unicode. Cortex's separate `ToInputString` is empty for this step. It does not emit the request a second time as an action.

### Normal text order

| Position | Section | Inclusion rule | Contents |
|---:|---|---|---|
| 1 | Review prose | The review renderer returns nonempty text. | Artifact comments, then file-diff comments, then file comments. No enclosing review tag. |
| 2 | `<USER_REQUEST>` | Always for a valid input on this path, even if the response is empty. | Only `UserResponse`. No generated review comments or metadata. |
| 3 | `<ADDITIONAL_METADATA>` | At least one metadata entry survives. | The ordered context entries in section 3. |
| 4 | `<USER_SETTINGS_CHANGE>` | The model-selection comparison produces a row. | The change and guidance about reporting the model name. |

**Review comments precede the request.** An instruction such as “Add a rollback plan” can appear only in the review prose. Extracting just `USER_REQUEST` can therefore lose part of the user's intent.

The review renderer checks the three comment collections independently. It separates rendered groups with a blank line. Artifact rendering sorts its grouping keys and can include a URI, page title, approval, requested changes, quoted selections, and image references. Diff comments can show original and modified line excerpts. File comments can include selected code or an image region. Review media are returned separately from this text.

### Exact delimiters and empty values

The following notation uses `LF` for a single newline character. The formatter operates on a list of strings, not on an XML tree.

```text
wrap(name, entries):
    if length(entries) == 0: return ""
    return "<" + name + ">" + LF + join(entries, LF) + LF + "</" + name + ">"

review_text = join(rendered_review_groups, LF + LF)
normal_text = sanitize_unicode(join(outer_sections, LF))
```

`USER_REQUEST` receives `[UserResponse]`, even when that list is `[""]`. Metadata receives a variable-length list. Some entries, including the state introduction and media notices, already start with a newline. The joins preserve those newlines.

| Input to the formatter | Result before later message processing |
|---|---|
| Empty response in normal mode | The request block is exactly `<USER_REQUEST>\n\n</USER_REQUEST>`. |
| No metadata entries | Neither implementation emits a metadata tag. Cortex still joins an empty string in that position. OneHarness skips the position. |
| No metadata and no settings | Cortex leaves one trailing `\n` after the request. OneHarness ends at `</USER_REQUEST>`. |
| Settings but no metadata | Cortex puts `\n\n` between request and settings. OneHarness puts `\n`. |
| Empty response in raw mode | The formatter returns empty text, not an empty tag pair. |

The CLI does not generate a `<turn>` root. Unicode sanitization is not XML escaping. Pasted markup, code, or a closing-tag string can make the result invalid XML. Treat the original fields and roles as evidence of provenance, not the spelling of tags in untrusted text.

## 3. Inside `ADDITIONAL_METADATA`

Read the table from top to bottom. An omitted entry leaves the relative order of every surviving entry unchanged. Most entries are prose, not child elements.

| Order | Source | Condition and output |
|---:|---|---|
| 1 | `UserIdentity.Username` | If nonempty, emit `The user is: NAME.` |
| 2 | Step `CreatedAt` | Unless `IgnoreUserInputTimestamp` is enabled, emit the local RFC 3339 time when the timestamp's seconds are strictly positive. This is the step creation time, not the serialization time. |
| 3 | `ActiveUserState` | If at least one row renders, emit `The user's current state is as follows:` and the rows below. |
| 4 | `Items` | Emit one introduction followed by the successfully rendered scope references in input order. No surviving references means no introduction. |
| 5 | `image/` media | List qualifying local image URIs in image order. Count only those URIs. Add the singular or plural hint about embedding images in an artifact. Omit the entire entry if none qualify. |
| 6 | `audio/` media | If present, give the count and ask the model to consider the audio part of the message. Do not list URIs. |
| 7 | `video/` media | If present, give the total video count. If any have descriptions, end the header with a colon and add only the nonempty descriptions. Otherwise end it with a period. |

### State rows

| Order | Row | Rule |
|---:|---|---|
| 1 | Active document | Display the active document's path and language when present. |
| 2 | Cursor | Require a cursor position on that document. Display the stored line plus one. |
| 3 | Other open documents | When present, print a heading and at most the first five supplied entries in list order, each with path and language. The helper does not deduplicate the list. |
| 4 | Active code item | Require a code context item other than `CODE_CONTEXT_TYPE_NAIVE_LINECHUNK`. Join its node lineage and node name with dots. |
| 5 | Running terminal commands | Print a heading and commands in stored order. Optional details are the working directory, then elapsed time, separated by a comma inside parentheses. |

Command text longer than 80 bytes is shortened to a prefix of at most 77 bytes plus `...`. Cortex backs off an incomplete UTF-8 boundary. OneHarness slices the byte prefix directly. Elapsed time uses the step creation time minus the command start time, rounded to a second, when the required times are available. Hiding the local-time row does not disable this calculation.

### Structured mentions

The formatter extracts scope items from `Items`, skips other variants, and drops failures and empty renderings. It does not sort surviving items by type. The display label can use `@[name]` or `/name`, depending on the reference. The entry shape is:

```text
DISPLAY is a [KIND]:
DETAILS
```

Details can describe a file, directory, code item, link, terminal, browser selection, conversation, rule, or other resolved resource. They can also contain markup such as `<SKILL>` or `<WORKFLOW>`. There is no universal `<MENTIONS>` parent. Other invocation paths can generate specialized blocks separately from this list.

### Attachment descriptions versus native media

The text formatter scans the ordinary media list separately for each MIME prefix. It preserves order within each category but always writes images before audio before videos. Cortex checks the image URI directly for locality. OneHarness obtains a readable media URI before checking locality. Neither path introduces a generic attachment wrapper for other MIME types here.

Video numbering starts at zero **within the filtered video list**. A video with no description still occupies an index. Review-related media do not participate in these ordinary upload counts merely because the review renderer returned them.

The native media collector instead appends the original ordinary list to the review-media list. It does not group uploads by MIME type. Side channels remain a separate field. Later support checks can remove or transform media.

## 4. When settings appear

The inspected comparison registers only **Model Selection**. The formatter emits a settings block only if all of these conditions hold:

1. `ShowModelSelectionChange` is enabled.
2. The current configuration resolves to a nonzero model selection. The resolver checks the direct selection and then the alternate model-selection field.
3. The rendered model names for `LastUserConfig` and `UserConfig` differ. The comparison is between display strings, not just model identifiers.

An absent previous selection renders as `None`, so selecting a model for the first time can produce a row. Clearing the current selection does not. Different identifiers with the same rendered name do not produce a row. The block is a sibling of metadata and can appear when metadata is absent.

## 5. Worked example: reviews, references, and mixed uploads

Suppose the user comments on a plan and submits a request with a structured file mention. The active document has stored cursor line `41`. The prior model is unset and change reporting is enabled. The review has its own image. The ordinary uploads arrive in this order:

| Upload | Media | Details |
|---:|---|---|
| 1 | Video A | No description |
| 2 | Image A | Local URI `file:///work/login.png` |
| 3 | Audio A | Voice note |
| 4 | Video B | Description: `The form clears after submission.` |
| 5 | Image B | No qualifying local URI |

The following illustrates normal text before any step prefix or token truncation. Values are fictional. Review wording and whitespace are simplified. The native files are not embedded in the text.

```text
Comments on artifact URI: file:///work/plan.md

Artifact level comment: "Add a rollback plan."
<USER_REQUEST>
Check @[login.ts] against the recordings.
Keep the public API unchanged.
</USER_REQUEST>
<ADDITIONAL_METADATA>
The user is: Ada.
The current local time is: 2026-12-20T09:30:00Z.

The user's current state is as follows:
Active Document: /work/login.ts (typescript)
Cursor is on line: 42
Other open documents:
- /work/login.test.ts (typescript)
Active Code Item: LoginForm.submit
Running terminal commands:
- npm run dev (in /work, running for 3m12s)

The user has mentioned some items in the form @[ITEM]. Here is extra information about the items that were mentioned by the user, in the order that they appear:

@[login.ts] is a [File]:
/work/login.ts

The user has uploaded 1 image(s):
- file:///work/login.png
You can embed this image in an artifact if you need the USER to review it.

The user has uploaded 1 audio file(s). Consider them as a part of their message.

The user has uploaded 2 video(s):

Video number 1 description:
The form clears after submission.
</ADDITIONAL_METADATA>
<USER_SETTINGS_CHANGE>
The user changed setting `Model Selection` from None to Model B. No need to comment on this change if the user doesn't ask about it. If reporting what model you are, please use a human readable name instead of the exact string.
</USER_SETTINGS_CHANGE>
```

**Native media before filtering:** review image, Video A, Image A, Audio A, Video B, Image B. The text lists only Image A. The description belongs to Video B, so its index is `1`, not `0` or its position among all uploads.

**The same input in raw mode** has the following text. The review image and uploads still go through the independent media collector.

```text
Check @[login.ts] against the recordings.
Keep the public API unchanged.
```

**A review-only input** with no metadata or settings can look like this in normal mode. The empty pair is intentional.

```text
Comments on artifact URI: file:///work/plan.md

Artifact level comment: "Add a rollback plan."
<USER_REQUEST>

</USER_REQUEST>
```

## 6. What can change after formatting?

The fixed order above applies to a complete, untruncated user-input string. The conversation serializer has separate responsibilities.

| Stage | Effect on the visible message |
|---|---|
| Token budget | Cortex uses `MaxTokensPerUserInputStep` for user and plan inputs. A nonpositive limit bypasses this truncation. An over-budget string can be shortened with a notice, not split into well-formed messages. Closing tags may disappear. |
| Media processing | Unsupported, empty, or dropped media can produce prose after the text, separated by a blank line. These notices are not part of the original metadata scan. |
| Step prefix | Cortex can prepend `Step Id: N` and a newline to nonempty text unless `DisableStepId` is enabled. This can precede review prose or raw text. |
| Tool times | `EnableToolTimestamp` also requires associated tool-call metadata. The outer `Created At:` and `Completed At:` lines are not the user-input timestamp. |
| Roles | Cortex can assign a context role to eligible surrounding steps. Ordinary user and plan inputs retain the user role in this path. OneHarness has a separate formatter for plan input. |
| History and updates | Checkpoints, memory, browser snapshots, runtime reminders, tool results, and developer updates have separate producers. They are not extra positions after `USER_SETTINGS_CHANGE`. |

### When a notice joins a tool result

Cortex can append an ephemeral step or an eligible system-message step to the preceding tool result when `AppendEphemeralToPreviousToolResult` is enabled. `DisableSystemMessageMerging` excludes the system-message case. The preceding message must be a tool result without a structured prompt payload. OneHarness has a separate merge pass for system-message steps. It checks the underlying step type, message eligibility, and preceding tool result, including the absence of a structured prompt.

When both texts are present, a merge puts the tool result first, then a blank line, then the notice. Media can be appended too. A notice that stays separate can have its own role. Neither case turns the notice into a child of `USER_REQUEST`.

The [reconstructed conversation](example.txt#L288-L306) shows a user message followed by a separate ephemeral record. The [example renderer](render.go#L128-L156) constructs that one arrangement. It is not evidence that all sessions use it.

## 7. Evidence and limits

The [source index](source.json) identifies the inspected Linux x86-64 executable. Its SHA-256 is `043f28fec0cb2dcf11e48e3789bef1c3588ed820a852bb0f02ddcd666132c9b9`. The addresses below are executable virtual addresses, not the index's file offsets for string data.

| Behavior | Cortex or shared code | OneHarness |
|---|---|---|
| Status, raw mode, and normal assembly | `defaultStatusOutputString` at `0xbc689c0`, `ToOutputString` at `0xbc6cf00`, `getOutputStringHelper` at `0xbc6b2a0` | `serializeUserInput` at `0xbf98520`, raw branch at `0xbf98b59` |
| Review before request | `RenderReviewComments` at `0xbaae760`, called at `0xbc6b300` before the request wrapper at `0xbc6b3a0` | Same renderer called at `0xbf985ba` before the request wrapper at `0xbf98658` |
| Wrapping and empty metadata | `FormatWithXMLTag` at `0xba92260`, metadata call at `0xbc6c4c5` | `formatWithXMLTag` at `0xbf9e7c0`, metadata length check at `0xbf996e0` |
| State and command truncation | `stateSnapshotToCascadeContext` at `0xbc6a020`, `CutOffEnd` at `0xaeb2ec0` | `stateSnapshotToContext` at `0xbf9a2a0` |
| Mention rendering | `ScopeItemToMentionMetadataString` at `0xba705c0` | `scopeItemToMentionMetadataString` at `0xbf9e140` |
| Upload descriptions | Image handling at `0xbc6ca6b` returns to the audio pass at `0xbc6c0b4`, then video at `0xbc6c32e` | MIME checks at `0xbf991a0`, `0xbf9932b`, `0xbf995a0`. Video index initialization at `0xbf99a16` |
| Model-selection comparison | `buildOutputStringForConfigChange` at `0xbc6ad80` | `buildOutputStringForConfigChange` at `0xbf9e260` |
| Native message fields | `Media` at `0xbc6d000`, `SideChannels` at `0xbc6d180` | `userInputToMessage` at `0xbf936a0`, `extractUserInputMedia` at `0xbf9a180` |
| Budget and message assembly | `getMaxTokensForStep` at `0xbc6ffa0`, `truncateStringToTokenLimit` at `0xbc70040`, `constructMessagesForStep` at `0xbc71d40` | `stepToMessage` at `0xbf8d1a0` |
| Tool-result merging | `maybeMergeEphemeralMessages` at `0xbc7a320`, `ChatMessagePrompt.GetPromptStruct` at `0xa9b2320` | `mergeSystemMessagesIntoPrecedingToolResult` at `0xbf8eee0` |

These paths establish the conditions and relative ordering implemented in this build. They do not establish which flags a deployed session enables, what a remote template adds, or the final wire representation for every provider.
