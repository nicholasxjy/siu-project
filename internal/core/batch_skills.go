package core

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

func (s *Service) hBatchSkills(ctx context.Context, params map[string]json.RawMessage) (any, error) {
	names, err := batchSkillStrings(params, "names")
	if err != nil {
		return nil, err
	}
	action, err := paramStr(params, "action")
	if err != nil {
		return nil, err
	}
	var agents []string
	switch action {
	case "assign", "unassign":
		agents, err = batchSkillStrings(params, "agents")
		if err != nil {
			return nil, err
		}
	case "pause", "resume", "update", "delete":
	default:
		return nil, fmt.Errorf("unknown batch skill action %q", action)
	}

	resolved, store, err := openResolvedStore()
	if err != nil {
		return nil, err
	}
	var updates map[string]UpdateLine
	if action == "update" {
		updates = refreshSkills(ctx, store, NetRemote{}, names)
	}

	items := make([]BatchSkillItemDTO, 0, len(names))
	var issues []string
	selected := StringSet{}
	for _, name := range names {
		item := BatchSkillItemDTO{Name: name, Status: "done"}
		if action == "update" {
			line := updates[name]
			switch {
			case line.Failed:
				item.Status, item.Message = "failed", fmt.Sprintf("更新失败（%s）", line.Line)
			case line.skipped:
				item.Status, item.Message = "skipped", "已是最新版本"
				if store.Skill(name).Source == nil {
					item.Message = "未记录来源，已跳过更新"
				}
			default:
				item.Message = "已更新"
			}
		} else {
			message, changed, err := applyBatchSkillChange(store, name, action, agents)
			item.Message = message
			if err != nil {
				item.Status, item.Message = "failed", err.Error()
			} else if !changed {
				item.Status = "skipped"
			}
		}
		if item.Status == "failed" {
			issues = append(issues, fmt.Sprintf("Skill %s: %s", name, item.Message))
		} else if action != "update" || item.Status == "done" {
			// Reconcile Agent writes even when the desired state already matches.
			selected.Add(name)
		}
		items = append(items, item)
	}

	var report Report
	message := "批量操作已完成"
	if len(selected) > 0 {
		if err := store.Save(); err != nil {
			return nil, err
		}
		if action != "update" {
			var persistenceIssue string
			report, err = store.syncAndSave(selected)
			if err != nil {
				persistenceIssue = fmt.Sprintf("应用记录写入失败（%v）", err)
				report.Issues = append(report.Issues, "已保存目标状态。"+persistenceIssue)
			} else if action == "delete" {
				store.pruneSkills(selected, &report)
			}
			if action == "delete" && len(report.Issues) > 0 {
				message = "部分删除清理待完成，请点击“重试写入”。"
			}
			for i := range items {
				item := &items[i]
				if !selected.Has(item.Name) {
					continue
				}
				problems := report.skillIssues[item.Name]
				if persistenceIssue != "" {
					problems = append(problems, persistenceIssue)
				}
				if len(problems) == 0 {
					continue
				}
				item.Status = "failed"
				prefix := "已保存目标状态。"
				if action == "delete" {
					prefix = "已从库中移除，清理待完成。请点击“重试写入”。\n"
				}
				item.Message = prefix + strings.Join(problems, "\n")
			}
		}
	}
	report.Issues = append(issues, report.Issues...)
	return BatchSkillsResultDTO{
		MutationResultDTO: s.buildMutationResult(store, resolved.Env.Home, report, message, nil),
		Items:             items,
	}, nil
}

func batchSkillStrings(params map[string]json.RawMessage, key string) ([]string, error) {
	values, err := paramStringSlice(params, key)
	if err != nil {
		return nil, err
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("%s must be a nonempty array of strings", key)
	}
	seen := StringSet{}
	unique := values[:0]
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return nil, fmt.Errorf("%s must contain nonempty strings", key)
		}
		if !seen.Has(value) {
			seen.Add(value)
			unique = append(unique, value)
		}
	}
	return unique, nil
}

func applyBatchSkillChange(store *Store, name, action string, agents []string) (message string, changed bool, err error) {
	entry := store.Skill(name)
	if entry == nil {
		if action == "delete" {
			return "已从库中删除", false, nil
		}
		return "", false, fmt.Errorf("库中找不到 Skill %q", name)
	}
	switch action {
	case "assign":
		var additions []string
		for _, id := range agents {
			if !entry.Agents.Has(id) {
				additions = append(additions, id)
			}
		}
		if len(additions) == 0 {
			return "已分配给所选 Agent", false, nil
		}
		targets, err := ValidateTargets("skills", additions, store, nil)
		if err != nil {
			return "", false, err
		}
		if entry.Agents == nil {
			entry.Agents = StringSet{}
		}
		for id := range targets {
			entry.Agents.Add(id)
		}
		return "已添加分配", true, nil
	case "unassign":
		before := len(entry.Agents)
		for _, id := range agents {
			entry.Agents.Delete(id)
		}
		if len(entry.Agents) == before {
			return "当前未分配给所选 Agent", false, nil
		}
		return "已移除分配", true, nil
	case "pause":
		if !entry.Enabled {
			return "当前已暂停", false, nil
		}
		entry.Enabled = false
		return "已暂停", true, nil
	case "resume":
		if entry.Enabled {
			return "当前已启用", false, nil
		}
		entry.Enabled = true
		return "已恢复", true, nil
	case "delete":
		return "已删除", true, store.RemoveSkill(name)
	default:
		return "", false, fmt.Errorf("unknown batch skill action %q", action)
	}
}
