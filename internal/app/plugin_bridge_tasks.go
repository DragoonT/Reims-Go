package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/Nwflower/reims-go/internal/host"
	"github.com/Nwflower/reims-go/internal/plugin"
)

const pluginTaskKindPrefix = "plugin:"

func pluginTaskKind(pluginID string) string { return pluginTaskKindPrefix + pluginID }

// hostTaskRunning reports whether a task owned by the host itself is running.
func hostTaskRunning() bool {
	for _, task := range tasks.list() {
		if task.Status == TaskRunning && !strings.HasPrefix(task.Kind, pluginTaskKindPrefix) {
			return true
		}
	}
	return false
}

func panelNumberParam(params map[string]any, key string, required bool, min, max float64) (float64, bool, error) {
	raw, ok := params[key]
	if !ok || raw == nil {
		if required {
			return 0, false, fmt.Errorf("%s is required", key)
		}
		return 0, false, nil
	}
	value, ok := raw.(float64)
	if !ok || math.IsNaN(value) || math.IsInf(value, 0) || value < min || value > max {
		return 0, false, fmt.Errorf("invalid %s", key)
	}
	return value, true, nil
}

func pluginTaskFor(pluginID, taskID string) (Task, error) {
	task, ok := tasks.get(taskID)
	if !ok || task.Kind != pluginTaskKind(pluginID) {
		return Task{}, fmt.Errorf("task %q is not owned by plugin %q", taskID, pluginID)
	}
	return task, nil
}

func (a *App) panelTaskCall(mgr *plugin.Manager, pluginID, method string, params map[string]any) (any, error) {
	if err := mgr.Broker().Authorize(pluginID, "task:progress"); err != nil {
		return nil, err
	}
	a.ensureTaskEmitter()
	switch method {
	case "task.start":
		subject, err := panelTextParam(params, "subject", false, 200, false)
		if err != nil {
			return nil, err
		}
		if subject == "" {
			subject, err = panelTextParam(params, "title", true, 200, false)
			if err != nil {
				return nil, err
			}
		}
		vm, err := panelTextParam(params, "vm", false, 200, false)
		if err != nil {
			return nil, err
		}
		vm, err = a.panelSettingsVM(vm)
		if err != nil {
			return nil, err
		}
		cancelable := false
		if raw, ok := params["cancelable"]; ok && raw != nil {
			value, ok := raw.(bool)
			if !ok {
				return nil, errors.New("invalid cancelable")
			}
			cancelable = value
		}
		id := tasks.startWithCancelFactory(pluginTaskKind(pluginID), subject, vm, "", "", "", func(id string) context.CancelFunc {
			if !cancelable {
				return nil
			}
			return func() { tasks.finish(id, "", context.Canceled) }
		})
		task, _ := tasks.get(id)
		return task, nil
	case "task.update":
		taskID, err := panelTextParam(params, "id", true, 200, false)
		if err != nil {
			return nil, err
		}
		current, err := pluginTaskFor(pluginID, taskID)
		if err != nil {
			return nil, err
		}
		if current.Status != TaskRunning {
			return nil, errors.New("task is already finished")
		}
		step, err := panelTextParam(params, "step", false, 500, false)
		if err != nil {
			return nil, err
		}
		done, hasDone, err := panelNumberParam(params, "done", false, 0, math.MaxInt64)
		if err != nil {
			return nil, err
		}
		total, hasTotal, err := panelNumberParam(params, "total", false, 0, math.MaxInt64)
		if err != nil {
			return nil, err
		}
		percent, hasPercent, err := panelNumberParam(params, "percent", false, 0, 100)
		if err != nil {
			return nil, err
		}
		if !hasDone && !hasTotal && !hasPercent {
			tasks.update(taskID, host.Update{Kind: host.KindStep, Message: step, Percent: -1})
		} else {
			if !hasDone {
				done = float64(current.Done)
			}
			if !hasTotal {
				total = float64(current.Total)
			}
			if !hasPercent {
				percent = -1
				if total > 0 {
					percent = done * 100 / total
				}
			}
			tasks.update(taskID, host.Update{Kind: host.KindProgress, Step: step, Done: int64(done), Total: int64(total), Percent: percent})
		}
		updated, _ := tasks.get(taskID)
		return updated, nil
	case "task.finish":
		taskID, err := panelTextParam(params, "id", true, 200, false)
		if err != nil {
			return nil, err
		}
		current, err := pluginTaskFor(pluginID, taskID)
		if err != nil {
			return nil, err
		}
		if current.Status != TaskRunning {
			return current, nil
		}
		status, err := panelTextParam(params, "status", false, 20, false)
		if err != nil {
			return nil, err
		}
		result, err := panelTextParam(params, "result", false, 4000, true)
		if err != nil {
			return nil, err
		}
		message, err := panelTextParam(params, "error", false, 2000, true)
		if err != nil {
			return nil, err
		}
		switch status {
		case "", TaskDone:
			tasks.finish(taskID, result, nil)
		case TaskFailed:
			if message == "" {
				message = "plugin task failed"
			}
			tasks.finish(taskID, result, errors.New(message))
		case TaskCanceled:
			tasks.finish(taskID, result, context.Canceled)
		default:
			return nil, fmt.Errorf("invalid task status %q", status)
		}
		finished, _ := tasks.get(taskID)
		return finished, nil
	default:
		return nil, fmt.Errorf("unsupported plugin task method %q", method)
	}
}

func cancelPluginTasks(pluginID string) {
	for _, task := range tasks.list() {
		if task.Status != TaskRunning || !strings.HasPrefix(task.Kind, pluginTaskKindPrefix) {
			continue
		}
		if pluginID != "" && task.Kind != pluginTaskKind(pluginID) {
			continue
		}
		if err := tasks.cancel(task.ID); err != nil {
			tasks.finish(task.ID, "", context.Canceled)
		}
	}
}
