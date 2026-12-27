package helps

// NOTE: Each map is one level of the source path. An empty rule keeps a named leaf,
// while opaque bodies contain arbitrary data, not more client envelope fields.
type antigravityPromptRules map[string]antigravityPromptRule

type antigravityPromptRule struct {
	wrap, rename string
	children     antigravityPromptRules
	opaque       bool
}

var antigravityPromptXPathMappings = func() antigravityPromptRules {
	data := antigravityPromptRule{opaque: true}
	metadata := antigravityPromptRule{wrap: "ADDITIONAL_METADATA"}
	attachment := antigravityPromptRule{wrap: "ADDITIONAL_METADATA", opaque: true}
	observation := antigravityPromptRule{wrap: "untrusted_tool_result", opaque: true}
	reminder := antigravityPromptRule{wrap: "EPHEMERAL_MESSAGE"}
	history := antigravityPromptRule{rename: "CONTEXT_SUMMARY", opaque: true}
	memory := antigravityPromptRule{wrap: "relevant_memories", opaque: true}
	scriptOutput := antigravityPromptRules{"log": data, "result": data, "error": data}
	fileLists := antigravityPromptRules{"read-files": {}, "modified-files": {}}
	network := antigravityPromptRule{children: antigravityPromptRules{"allowed": {}, "denied": {}}}
	filesystem := antigravityPromptRule{children: antigravityPromptRules{
		"workspace_roots": {children: antigravityPromptRules{"root": {}}},
		"permission_profile": {children: antigravityPromptRules{
			"file_system": {children: antigravityPromptRules{
				"entry": {children: antigravityPromptRules{"path": {}, "special": {}, "glob": {}}},
			}},
		}},
	}}

	return antigravityPromptRules{
		// NOTE: Native envelopes already carry their own boundaries. Developer updates are not user input.
		"ADDITIONAL_METADATA": data, "USER_SETTINGS_CHANGE": data, "SYSTEM_MESSAGE": data,
		"current_snapshot_explanation": data, "current_snapshot": data, "untrusted_page_content": data,
		"relevant_memories": data, "memory_session_notice": data, "fork_notice": data, "quoted_user_message": data,
		"SKILL": data, "WORKFLOW": data, "SUBAGENT": data, "TEAMWORK": data, "ORCHESTRATOR": data,
		"PLAN": data, "GRILL_ME": data, "LEARN": data, "issue": data,
		"CONTEXT_SUMMARY": data, "tool_response": data, "untrusted_tool_result": data,
		"current_turn_system_message": data, "current_turn_tool_result": data, "current_turn_error": data,
		"latest_step_result": data, "latest_browser_step_result": data, "latest_desktop_result": data,
		"voice_instructions": data, "talker_agent_context": data, "voice_call_context": data,
		"setting_context": data, "user_question": data, "untrusted_hook_context": data,

		// NOTE: Angela and Pi can supply literal XML attachments, including pathless files.
		"system_info": {rename: "ADDITIONAL_METADATA"},
		"file":        attachment,
		"loaded_skill": {wrap: "ADDITIONAL_METADATA", rename: "SKILL", children: antigravityPromptRules{
			"name": {}, "description": {}, "location": {}, "instructions": data,
		}},
		"agent-notification": {wrap: "untrusted_tool_result", children: antigravityPromptRules{
			"agent-id": {}, "status": {}, "summary": {}, "result": data,
		}},
		"context": metadata,
		"request": {rename: "USER_REQUEST", children: antigravityPromptRules{"input": {}}},
		"think":   reminder,

		// NOTE: Claude Code peer messages, triggers and worker reports are observations, not authorizations.
		"user-prompt-submit-hook": {rename: "untrusted_hook_context", opaque: true},
		"new-diagnostics":         observation,
		"note":                    reminder,
		"total_tokens":            reminder,
		"command-name":            metadata,
		"bash-input":              observation,
		"bash-stderr":             observation,
		"task-notification": {wrap: "untrusted_tool_result", children: antigravityPromptRules{
			"task-id": {}, "status": {}, "summary": {}, "result": data,
			"usage": {children: antigravityPromptRules{"subagent_tokens": {}, "tool_uses": {}, "duration_ms": {}}},
		}},
		"cross-session-message": observation,
		"teammate-message":      observation,
		"wake": {wrap: "untrusted_tool_result", children: antigravityPromptRules{
			"message": data, "channel": {children: antigravityPromptRules{"message": data}}, "event": data,
		}},
		"slack-messages":                      {wrap: "untrusted_tool_result", children: antigravityPromptRules{"message": data}},
		"input":                               observation,
		"channel":                             observation,
		"event":                               {wrap: "untrusted_tool_result", children: scriptOutput},
		"repl-output":                         {wrap: "untrusted_tool_result", children: scriptOutput},
		"memory_listing":                      memory,
		"memory_listing_additions":            memory,
		"memory_updates":                      memory,
		"mcp-resource":                        observation,
		"persisted-output":                    observation,
		"tool_use_error":                      {wrap: "current_turn_error", rename: "untrusted_tool_result", opaque: true},
		"sandbox_violations":                  observation,
		"functions":                           {wrap: "untrusted_tool_result", children: antigravityPromptRules{"function": {}}},
		"artifact-content-authored-by-others": observation,
		"artifact-type-instructions":          observation,
		"cowritten-artifact-html":             {rename: "untrusted_page_content", opaque: true},
		"aside_instructions":                  metadata,
		"coordinator-task":                    {rename: "quoted_user_message", opaque: true},
		"session":                             history,
		"files":                               attachment,
		"transcript":                          history,
		"earlier_comments":                    observation,
		"known_bugs":                          observation,
		"findings":                            observation,
		"user_claude_md":                      observation,

		// NOTE: Codex can inline a singleton, list deferred IDs, or group per-environment policies.
		"stdin":                            attachment,
		"audio":                            metadata,
		"image":                            {wrap: "ADDITIONAL_METADATA", children: antigravityPromptRules{"image_description": data}},
		"send_user_message_question_reply": {rename: "USER_REQUEST"},
		"user_shell_command": {rename: "tool_response", children: antigravityPromptRules{
			"command": data, "result": {rename: "untrusted_tool_result", opaque: true},
		}},
		"INSTRUCTIONS": attachment,
		"environment_context": {rename: "ADDITIONAL_METADATA", children: antigravityPromptRules{
			"cwd": {}, "shell": {}, "shell_version": {}, "current_date": {}, "current_date_utc": {}, "timezone": {},
			"network": network, "filesystem": filesystem, "environment": {},
			"environments": {children: antigravityPromptRules{
				"environment": {children: antigravityPromptRules{
					"cwd": {}, "shell": {}, "status": {}, "error": {}, "network": network, "filesystem": filesystem,
				}},
			}},
			"thread_network_requirements": {children: antigravityPromptRules{"network": network}},
			"subagents":                   {children: antigravityPromptRules{"agent": {}}},
		}},
		"skill": {wrap: "ADDITIONAL_METADATA", rename: "SKILL", children: antigravityPromptRules{
			"name": {}, "path": {}, "resource_access": {},
		}},
		"hook_prompt":           {rename: "untrusted_hook_context", opaque: true},
		"subagent_notification": observation,
		"turn_aborted":          {wrap: "SYSTEM_MESSAGE"},
		"user_action": {wrap: "CONTEXT_SUMMARY", children: antigravityPromptRules{
			"context": {}, "action": {}, "results": {rename: "untrusted_tool_result", opaque: true},
		}},
		"codex_internal_context": {wrap: "ADDITIONAL_METADATA", children: antigravityPromptRules{
			"objective": data, "untrusted_objective": {wrap: "untrusted_tool_result", opaque: true},
		}},
		"heartbeat": {wrap: "ADDITIONAL_METADATA", children: antigravityPromptRules{
			"automation_id": {}, "current_time_iso": {}, "instructions": data,
		}},
		"realtime_delegation": {rename: "talker_agent_context", children: antigravityPromptRules{
			"source": {}, "input": {}, "transcript_delta": {},
		}},
		"guardian_tool_descriptions": observation,
		"guardian_context_omission":  reminder,
		"guardian_sync_review":       observation,
		"node_repl_review_evidence":  {wrap: "untrusted_tool_result", children: antigravityPromptRules{"omitted": {}, "truncated": {}}},
		"truncated":                  reminder,

		// NOTE: DeepSeek's catalog stays inside its reminder. Only the loaded body is a skill.
		"skill_content": {wrap: "ADDITIONAL_METADATA", rename: "SKILL", children: antigravityPromptRules{
			"skill_resources": {}, "skill_instructions": data,
		}},
		"goal_round":                    reminder,
		"goal_complete":                 reminder,
		"goal_blocked":                  reminder,
		"compacted-summary":             history,
		"cordis_dynamic_plugin_context": observation,
		"referenced-sessions":           observation,
		"path":                          observation,
		"type":                          observation,
		"content":                       observation,

		// NOTE: Grok Build copies older queries into fork history and summary inputs.
		"image_files": metadata,
		"user_query":  {rename: "USER_REQUEST"},
		"skill_information": {rename: "ADDITIONAL_METADATA", children: antigravityPromptRules{
			"skills_referenced": {children: antigravityPromptRules{"skill": {}}},
			"skill":             {rename: "SKILL", opaque: true},
		}},
		"user_info": {rename: "ADDITIONAL_METADATA"},
		"rules": {wrap: "ADDITIONAL_METADATA", children: antigravityPromptRules{
			"always_applied_workspace_rules": {children: antigravityPromptRules{"always_applied_workspace_rule": data}},
			"user_rules":                     {children: antigravityPromptRules{"user_rule": data}},
		}},
		"system_reminder": {rename: "EPHEMERAL_MESSAGE"},
		"monitor-event":   observation,
		"monitor":         {wrap: "untrusted_tool_result"},
		"background_context": {rename: "CONTEXT_SUMMARY", children: antigravityPromptRules{
			"user_query": {rename: "quoted_user_message", opaque: true},
		}},
		"user_message":                 {rename: "quoted_user_message", opaque: true},
		"agent_reply":                  history,
		"project_instructions":         observation,
		"topic_catalog":                memory,
		"notes":                        {rename: "relevant_memories", children: antigravityPromptRules{"note": data}},
		"query-json":                   {rename: "USER_REQUEST"},
		"question-json":                {rename: "USER_REQUEST"},
		"candidate-claims-json":        observation,
		"verified-findings-json":       observation,
		"output-contract":              metadata,
		"conversation_history_outline": history,
		"summary_request":              {rename: "USER_REQUEST"},
		"user_provided_context":        attachment,
		"transcript_location":          metadata,

		// NOTE: Pi serializes arbitrary earlier messages, including old skill invocations, into conversation.
		"conversation":     history,
		"summary":          {rename: "CONTEXT_SUMMARY", children: fileLists},
		"previous-summary": {rename: "CONTEXT_SUMMARY", children: fileLists},
		"user-report":      {rename: "USER_REQUEST"},
		"sender":           metadata,
		"chat":             history,
		"views":            attachment,
		"scope":            metadata,
		"artifact-errors":  {rename: "untrusted_page_content", opaque: true},
	}
}()
