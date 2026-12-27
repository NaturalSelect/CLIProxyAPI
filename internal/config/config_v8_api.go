package config

import (
	"strings"

	"gopkg.in/yaml.v3"
)

// ProjectV8ConfigAliases moves canonical fields into a requested historical
// subtree. Moving, rather than copying, preserves PUT and DELETE semantics when
// the subtree contains both shared settings and OAuth-only fields.
func ProjectV8ConfigAliases(root *yaml.Node, path string, replaceSubtree bool) {
	if path == "" {
		return
	}
	paths := append(append([]configPath(nil), v8Aliases...), v8SharedStructPaths...)
	for _, alias := range paths {
		// NOTE: Reads and partial updates keep the canonical node when both names are in scope.
		if !replaceSubtree && strings.HasPrefix(alias.current, path+".") {
			continue
		}
		if path != alias.old && !strings.HasPrefix(alias.old, path+".") && !strings.HasPrefix(path, alias.old+".") {
			continue
		}
		value := yamlPath(root, alias.current)
		if value == nil {
			continue
		}
		// Struct aliases only represent empty containers; their populated fields
		// have individual mappings, sometimes with different nesting.
		if value.Kind == yaml.MappingNode && len(value.Content) != 0 {
			continue
		}
		if value.Kind == yaml.MappingNode && len(value.Content) == 0 && yamlPath(root, alias.old) != nil {
			continue
		}
		copy := copyYAMLPathValue(root, alias.current)
		setYAMLPathWithComments(root, alias.old, copy)
		deleteYAMLPath(root, alias.current)
	}
}

// NOTE: Resolve aliases within the patch before merging. A canonical null or false is still present.
func NormalizeV8ConfigPatchAliases(root *yaml.Node, path string) {
	if path != "" {
		path += "."
	}
	for _, alias := range v8Aliases {
		old, hasOld := strings.CutPrefix(alias.old, path)
		current, hasCurrent := strings.CutPrefix(alias.current, path)
		if !hasOld || !hasCurrent || yamlPath(root, old) == nil {
			continue
		}
		if yamlPath(root, current) == nil {
			setYAMLPathWithComments(root, current, copyYAMLPathValue(root, old))
		}
		deleteYAMLPath(root, old)
	}
}

// NormalizeV8ConfigAliases accepts historical v8 paths without discarding
// unknown fields. Callers still validate the canonical document before saving.
// Normalize request bodies before merging so an alias update can replace a
// canonical value already present in the stored configuration.
func NormalizeV8ConfigAliases(root *yaml.Node) error {
	if err := validateConfigYAMLShape(root); err != nil {
		return err
	}
	*root = *expandConfigLayout(root)
	// A null historical container resets its fields. Represent the reset as
	// null leaves so merging a root PATCH cannot turn it into an empty-map no-op.
	for _, container := range v8SharedStructPaths {
		value := yamlPath(root, container.old)
		if value == nil || value.Tag != "!!null" {
			continue
		}
		copy := copyYAMLPathValue(root, container.old)
		for _, alias := range v8Aliases {
			if strings.HasPrefix(alias.old, container.old+".") && yamlPath(root, alias.current) == nil {
				setYAMLPathWithComments(root, alias.current, copy)
				copy.HeadComment = ""
			}
		}
		deleteYAMLPath(root, container.old)
		for _, path := range v8Paths {
			if strings.HasPrefix(path.current, container.old+".") && yamlPath(root, path.current) == nil {
				setYAMLPathWithComments(root, path.current, copy)
				copy.HeadComment = ""
			}
		}
	}
	NormalizeV8ConfigPatchAliases(root, "")
	for _, alias := range v8SharedStructPaths {
		value := yamlPath(root, alias.old)
		if value == nil || (value.Tag != "!!null" && (value.Kind != yaml.MappingNode || len(value.Content) != 0)) {
			continue
		}
		if yamlPath(root, alias.current) == nil {
			setYAMLPathWithComments(root, alias.current, copyYAMLPathValue(root, alias.old))
			value = yamlPath(root, alias.current)
			value.Kind, value.Tag, value.Value = yaml.MappingNode, "!!map", ""
		}
		deleteYAMLPath(root, alias.old)
	}
	return nil
}
