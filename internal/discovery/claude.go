package discovery

import (
	fmatter "github.com/R037/ayca/internal/frontmatter"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/R037/ayca/internal/pathutil"
)

func discoverClaude(c *collector) {
	e := c.env
	settings := readClaudeSettings(c)
	syncedDir := filepath.Join(e.ClaudeDir, "skills", "synced")

	// Managed policy: deployed by administrators, applies to every user and
	// project on the machine, and cannot be excluded.
	const policy = "managed policy — applies machine-wide and cannot be overridden"
	c.via(MechManagedInstructions, func() {
		c.file(filepath.Join(e.ManagedDir, "CLAUDE.md"), CategoryInstruction, ScopeSystem, policy, AgentClaude)
	})
	c.via(MechManagedHooks, func() {
		c.hooksFile(filepath.Join(e.ManagedDir, "managed-settings.json"), ScopeSystem, policy, "", AgentClaude)
	})
	c.via(MechManagedMCP, func() {
		c.mcpJSONFile(filepath.Join(e.ManagedDir, "managed-mcp.json"), ScopeSystem, policy, AgentClaude)
	})

	// Global first so that, if the project *is* the home directory, the
	// user-level files keep their global scope.
	c.via(MechUserInstructions, func() {
		c.file(filepath.Join(e.ClaudeDir, "CLAUDE.md"), CategoryInstruction, ScopeGlobal, "user memory", AgentClaude)
	})
	c.via(MechUserRules, func() { c.ruleDir(filepath.Join(e.ClaudeDir, "rules"), mdExts, ScopeGlobal, "user rules", AgentClaude) })

	// Claude Code reads CLAUDE.md files from the working directory up to the
	// filesystem root; ancestors are listed nearest-first.
	dirs := append(slices.Clone(e.ProjectDirs()), e.AncestorDirs()...)
	for _, d := range dirs {
		scope := e.scopeOf(d)
		c.via(MechDirInstructions, func() { c.file(filepath.Join(d, "CLAUDE.md"), CategoryInstruction, scope, "", AgentClaude) })
		c.via(MechDirInstructions, func() { c.file(filepath.Join(d, ".claude", "CLAUDE.md"), CategoryInstruction, scope, "", AgentClaude) })
		c.via(MechLocalInstructions, func() {
			c.file(filepath.Join(d, "CLAUDE.local.md"), CategoryInstruction, scope, "local (usually git-ignored)", AgentClaude)
		})
	}

	c.via(MechAutoMemory, func() { c.autoMemory() })

	styleNote := ""
	c.outputStyle = settings.outputStyle
	if settings.outputStyle != "" {
		styleNote = "active output style: " + settings.outputStyle
	}
	for _, d := range e.ProjectDirs() {
		cd := filepath.Join(d, ".claude")
		c.via(MechProjectRules, func() { c.ruleDir(filepath.Join(cd, "rules"), mdExts, ScopeProject, "", AgentClaude) })
		c.via(MechProjectSkills, func() { c.skillsExcept(filepath.Join(cd, "skills"), syncedDir, ScopeProject, "", AgentClaude) })
		c.via(MechProjectAgents, func() {
			c.fileDir(filepath.Join(cd, "agents"), "", CategoryAgent, mdExts, ScopeProject, "", AgentClaude)
		})
		c.via(MechProjectCommands, func() {
			c.fileDir(filepath.Join(cd, "commands"), "", CategoryCommand, mdExts, ScopeProject, "", AgentClaude)
		})
		c.via(MechProjectOutputStyles, func() {
			c.fileDir(filepath.Join(cd, "output-styles"), "", CategoryOutputStyle, mdExts, ScopeProject, styleNote, AgentClaude)
		})
	}
	c.via(MechUserSkills, func() {
		c.skillsExcept(filepath.Join(e.ClaudeDir, "skills"), syncedDir, ScopeGlobal, "", AgentClaude)
	})
	c.via(MechSyncedSkills, func() { c.syncedSkills(syncedDir) })
	c.via(MechUserAgents, func() {
		c.fileDir(filepath.Join(e.ClaudeDir, "agents"), "", CategoryAgent, mdExts, ScopeGlobal, "", AgentClaude)
	})
	c.via(MechUserCommands, func() {
		c.fileDir(filepath.Join(e.ClaudeDir, "commands"), "", CategoryCommand, mdExts, ScopeGlobal, "", AgentClaude)
	})
	c.via(MechUserOutputStyles, func() {
		c.fileDir(filepath.Join(e.ClaudeDir, "output-styles"), "", CategoryOutputStyle, mdExts, ScopeGlobal, styleNote, AgentClaude)
	})

	// Hooks from settings files (user, project, local).
	c.via(MechUserHooks, func() { c.hooksFile(filepath.Join(e.ClaudeDir, "settings.json"), ScopeGlobal, "", "", AgentClaude) })
	c.via(MechProjectHooks, func() {
		c.hooksFile(filepath.Join(e.ProjectRoot, ".claude", "settings.json"), ScopeProject, "", "", AgentClaude)
	})
	c.via(MechLocalHooks, func() {
		c.hooksFile(filepath.Join(e.ProjectRoot, ".claude", "settings.local.json"), ScopeProject, "local settings", "", AgentClaude)
	})

	claudePlugins(c, settings)

	// MCP: project (.mcp.json, shared), user and local scopes (~/.claude.json).
	c.via(MechProjectMCP, func() {
		c.mcpJSONFile(filepath.Join(e.ProjectRoot, ".mcp.json"), ScopeProject, "project scope (.mcp.json)", AgentClaude)
	})
	doc, _ := c.readJSON(e.ClaudeJSON)
	if servers, ok := doc["mcpServers"].(map[string]any); ok {
		c.via(MechUserMCP, func() { c.mcpServers(e.ClaudeJSON, servers, ScopeGlobal, "user scope", AgentClaude) })
	}
	if projects, ok := doc["projects"].(map[string]any); ok {
		for _, dir := range uniqueDirs(e.ProjectRoot, e.Cwd) {
			p := projectEntry(projects, dir)
			if servers, ok := p["mcpServers"].(map[string]any); ok {
				c.via(MechLocalMCP, func() {
					c.mcpServers(e.ClaudeJSON, servers, ScopeProject,
						"local scope — private to you, stored in "+e.Tilde(e.ClaudeJSON), AgentClaude)
				})
			}
		}
	}

	applySkillOverrides(c, settings)
	claudeRuntime(c, settings, doc)
}

// projectEntry finds dir in the "projects" map of ~/.claude.json. Claude Code
// keys it by path; on Windows those keys use forward slashes (C:/Users/me/p)
// and may differ in case, so keys are compared as cleaned, native paths.
func projectEntry(projects map[string]any, dir string) map[string]any {
	if p, ok := projects[dir].(map[string]any); ok {
		return p
	}
	for k, v := range projects {
		if pathutil.Equal(k, dir) {
			p, _ := v.(map[string]any)
			return p
		}
	}
	return nil
}

// ---------------------------------------------------------------- settings

type claudeSettings struct {
	enabledPlugins map[string]bool
	outputStyle    string
	// skillOverrides maps a skill name (qualified or bare) to its value and
	// the settings file that set it.
	skillOverrides map[string]skillOverride
}

type skillOverride struct {
	value string
	file  string
}

// readClaudeSettings merges user, project and local settings (later wins).
func readClaudeSettings(c *collector) claudeSettings {
	s := claudeSettings{enabledPlugins: map[string]bool{}, skillOverrides: map[string]skillOverride{}}
	e := c.env
	files := []string{
		filepath.Join(e.ClaudeDir, "settings.json"),
		filepath.Join(e.ProjectRoot, ".claude", "settings.json"),
		filepath.Join(e.ProjectRoot, ".claude", "settings.local.json"),
		filepath.Join(e.ManagedDir, "managed-settings.json"),
	}
	for _, f := range files {
		doc, ok := c.readJSON(f)
		if !ok {
			continue
		}
		if m, ok := doc["enabledPlugins"].(map[string]any); ok {
			for k, v := range m {
				if b, ok := v.(bool); ok {
					s.enabledPlugins[k] = b
				}
			}
		}
		if m, ok := doc["skillOverrides"].(map[string]any); ok {
			for k, v := range m {
				if str, ok := v.(string); ok {
					s.skillOverrides[k] = skillOverride{value: str, file: f}
				}
			}
		}
		if v, ok := doc["outputStyle"].(string); ok && v != "" {
			s.outputStyle = v
		}
	}
	return s
}

// ---------------------------------------------------------------- synced skills

// syncedQualifiedName is the name Claude Code lists and invokes a skill
// synced from claude.ai by, as of Claude Code 2.1.337. It depends on the
// manifest's source: "anthropic" and "anthropic-example" skills are
// "anthropic-skills:<name>", "plugin" skills are "<name>:<name>", and any
// other (or missing) source uses the bare name. That last rule is a guess and
// may change between versions.
func syncedQualifiedName(source, name string) string {
	switch source {
	case "anthropic", "anthropic-example":
		return "anthropic-skills:" + name
	case "plugin":
		return name + ":" + name
	}
	return name
}

// syncedSkills adds the skills that Claude Code syncs from the user's
// claude.ai account into <dir>/<bucket>/<name>/SKILL.md. Each bucket has a
// manifest.json that says where each skill came from. A missing manifest is
// fine; a malformed one is reported as a warning. Either way the skills are
// still listed, under their bare names.
func (c *collector) syncedSkills(dir string) {
	// No warning when dir itself can't be read: the user-skills walk of its
	// parent already reports that.
	buckets, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, b := range buckets {
		if strings.HasPrefix(b.Name(), ".") {
			continue
		}
		bdir := filepath.Join(dir, b.Name())
		if fi, ok := c.stat(bdir); !ok || !fi.IsDir() {
			continue
		}
		sources := map[string]string{}
		if doc, ok := c.readJSON(filepath.Join(bdir, "manifest.json")); ok {
			list, _ := doc["skills"].([]any)
			for _, raw := range list {
				e, _ := raw.(map[string]any)
				name, _ := e["name"].(string)
				source, _ := e["source"].(string)
				if name != "" {
					sources[name] = source
				}
			}
		}
		skills, err := os.ReadDir(bdir)
		if err != nil {
			c.warn(bdir, err)
			continue
		}
		for _, sk := range skills {
			if strings.HasPrefix(sk.Name(), ".") {
				continue
			}
			p := filepath.Join(bdir, sk.Name())
			it, ok := c.skillItem(p, ScopeGlobal, "synced from your claude.ai account", []string{AgentClaude})
			if !ok {
				continue
			}
			if q := syncedQualifiedName(sources[sk.Name()], sk.Name()); q != it.Name {
				it.InvokeName = q
			}
			c.add(it)
		}
	}
}

// applySkillOverrides applies the skillOverrides setting to the skills found.
// Each key is matched against a skill's InvokeName, then its Name, then its
// frontmatter name. "off" turns the skill off for Claude (recorded like a
// disabled plugin); other values are not modelled and are only noted.
func applySkillOverrides(c *collector, s claudeSettings) {
	if len(s.skillOverrides) == 0 {
		return
	}
	for i := range c.items {
		it := &c.items[i]
		if it.Category != CategorySkill || !slices.Contains(it.Agents, AgentClaude) {
			continue
		}
		names := []string{it.InvokeName, it.Name}
		if fields, _ := fmatter.ReadFile(filepath.Join(it.Path, "SKILL.md")); fields != nil {
			names = append(names, fmatter.Get(fields, "name"))
		}
		for _, n := range names {
			ov, ok := s.skillOverrides[n]
			if n == "" || !ok {
				continue
			}
			for j := range it.Found {
				f := &it.Found[j]
				if f.Agent != AgentClaude {
					continue
				}
				if ov.value == "off" {
					f.Disabled, f.DisabledBy = true, ov.file
				} else {
					f.Override = ov.value
				}
			}
			break
		}
	}
}

// ---------------------------------------------------------------- memory

// autoMemory adds Claude Code's auto memory for this project.
func (c *collector) autoMemory() {
	e := c.env
	for _, d := range uniqueDirs(e.ProjectRoot, e.Cwd) {
		dir := filepath.Join(e.ClaudeDir, "projects", pathutil.ClaudeProjectKey(d), "memory")
		fi, ok := c.stat(dir)
		if !ok || !fi.IsDir() {
			continue
		}
		id := realPath(dir)
		children := pruneEmptyDirs(c.listDir(dir, id, CategoryMemory, ScopeProject, []string{AgentClaude}, func(n string) bool {
			return strings.HasSuffix(strings.ToLower(n), ".md")
		}, 0))
		if len(children) == 0 {
			continue
		}
		c.add(Item{
			Name:     "auto memory",
			Path:     dir,
			Category: CategoryMemory,
			Scope:    ScopeProject,
			Agents:   []string{AgentClaude},
			IsDir:    true,
			Note:     "MEMORY.md is loaded into every session for this project; other files are read on demand",
			Children: children,
		})
	}
}

// ---------------------------------------------------------------- plugins

// claudePlugins adds what installed plugins contribute: skills, subagents,
// commands, output styles, hooks and MCP servers.
func claudePlugins(c *collector, settings claudeSettings) {
	e := c.env
	doc, ok := c.readJSON(filepath.Join(e.ClaudeDir, "plugins", "installed_plugins.json"))
	if !ok {
		return
	}
	plugins, _ := doc["plugins"].(map[string]any)
	for _, id := range sortedKeys(plugins) {
		installs, _ := plugins[id].([]any)
		for _, raw := range installs {
			inst, _ := raw.(map[string]any)
			root, _ := inst["installPath"].(string)
			if root == "" {
				continue
			}
			scope := ScopeGlobal
			if s, _ := inst["scope"].(string); s == "project" || s == "local" {
				pp, _ := inst["projectPath"].(string)
				if pp == "" || (!pathutil.Equal(pp, e.ProjectRoot) && !pathutil.Equal(pp, e.Cwd)) {
					continue // installed for a different project
				}
				scope = ScopeProject
			}
			name := strings.SplitN(id, "@", 2)[0]
			note := "plugin " + name
			disabled := false
			if on, known := settings.enabledPlugins[id]; known && !on {
				note += " (disabled in settings)"
				disabled = true
			}
			add := func() {
				c.via(MechPluginSkills, func() { c.skills(filepath.Join(root, "skills"), scope, note, AgentClaude) })
				c.via(MechPluginAgents, func() {
					c.fileDir(filepath.Join(root, "agents"), name+": agents/", CategoryAgent, mdExts, scope, note, AgentClaude)
				})
				c.via(MechPluginCommands, func() {
					c.fileDir(filepath.Join(root, "commands"), name+": commands/", CategoryCommand, mdExts, scope, note, AgentClaude)
				})
				c.via(MechPluginOutputStyles, func() {
					c.fileDir(filepath.Join(root, "output-styles"), name+": output-styles/", CategoryOutputStyle, mdExts, scope, note, AgentClaude)
				})
				c.via(MechPluginHooks, func() {
					c.hooksFile(filepath.Join(root, "hooks", "hooks.json"), scope, note, root, AgentClaude)
					if manifest, ok := c.readJSON(filepath.Join(root, ".claude-plugin", "plugin.json")); ok {
						if hooks, ok := manifest["hooks"].(map[string]any); ok {
							c.hooks(filepath.Join(root, ".claude-plugin", "plugin.json"), hooks, scope, note, root, AgentClaude)
						}
					}
				})
				c.via(MechPluginMCP, func() { c.mcpJSONFile(filepath.Join(root, ".mcp.json"), scope, note, AgentClaude) })
			}
			c.fromPlugin(name, disabled, func() {
				if disabled {
					c.deferring(add)
				} else {
					add()
				}
			})
		}
	}
}

// fileExists reports whether p is a regular file (following symlinks).
func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}
