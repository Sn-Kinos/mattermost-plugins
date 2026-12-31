package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mattermost/mattermost/server/public/model"
)

const (
	fieldTasks    = "tasks"
	fieldBlocked  = "blocked"
	fieldDelays   = "delays"
	fieldSent     = "sent"
	fieldTomorrow = "tomorrow"
)

func statusField(i int) string  { return "status_" + strconv.Itoa(i) }
func waitingField(i int) string { return "waiting_" + strconv.Itoa(i) }

type dialogState struct {
	PostID    string `json:"post_id"`
	MorningAt int64  `json:"morning_at"`
	ItemsAt   int64  `json:"items_at"`
}

func textarea(name, label, value, placeholder string, optional bool) model.DialogElement {
	return model.DialogElement{
		DisplayName: label,
		Name:        name,
		Type:        "textarea",
		Default:     value,
		Placeholder: placeholder,
		Optional:    optional,
		MaxLength:   model.DialogElementTextareaMaxLength,
	}
}

func clip(s string, limit int) string {
	for len(s) > limit {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}

func newDialog(q question, title string, state dialogState, elements []model.DialogElement) model.OpenDialogRequest {
	encoded, _ := json.Marshal(state)
	return model.OpenDialogRequest{
		URL: submitURL,
		Dialog: model.Dialog{
			Title:       fmt.Sprintf("%s %s", q.Date, title),
			Elements:    elements,
			SubmitLabel: "제출",
			State:       string(encoded),
		},
	}
}

func morningDialog(q question, saved *morningEntry) model.OpenDialogRequest {
	var r morningReport
	if saved != nil {
		r = saved.morningReport
	}
	return newDialog(q, "아침 보고", dialogState{PostID: q.PostID}, []model.DialogElement{
		textarea(fieldTasks, "오늘 할 일", joinLines(r.Tasks), "한 줄에 하나씩: "+taskFormat, false),
		textarea(fieldBlocked, "막힌 것", r.Blocked, "없으면 비워 두세요", true),
	})
}

func answerElements(i int, label, help string, prev answer) []model.DialogElement {
	options := make([]*model.PostActionOptions, len(statuses))
	for j, s := range statuses {
		options[j] = &model.PostActionOptions{Text: s.label, Value: string(s.value)}
	}
	return []model.DialogElement{
		{
			DisplayName: label,
			Name:        statusField(i),
			Type:        "radio",
			Default:     string(prev.Status),
			HelpText:    help,
			Options:     options,
		},
		{
			DisplayName: fmt.Sprintf("기다리는 것 %d", i+1),
			Name:        waitingField(i),
			Type:        "text",
			Default:     prev.WaitingFor,
			Placeholder: "대기 중이면 누구에게서 무엇을",
			Optional:    true,
			MaxLength:   model.DialogElementTextMaxLength,
		},
	}
}

func (it item) label(i int) string {
	if slices.Contains(it.Sources, fromMorning) {
		return fmt.Sprintf("할 일 %d", i+1)
	}
	return fmt.Sprintf("체크리스트 %d", i+1)
}

func (it item) help() string {
	if it.Evidence == "" {
		return clip(it.Text, model.DialogElementHelpTextMaxLength)
	}
	note := "\n\n완료로 보임: " + it.Evidence
	return clip(it.Text, model.DialogElementHelpTextMaxLength-len(note)) + note
}

func eveningDialog(q question, basis eveningBasis, saved *eveningEntry) model.OpenDialogRequest {
	var r eveningReport
	if saved != nil {
		r = saved.eveningReport
	}
	var elements []model.DialogElement
	switch {
	case basis.items != nil:
		for i, it := range basis.items.Items {
			elements = append(elements, answerElements(i, it.label(i), it.help(), r.answerFor(it))...)
		}
	case basis.morning != nil:
		seen := map[task]int{}
		for i, t := range basis.morning.Tasks {
			prev := r.progressOf(t, seen[t])
			seen[t]++
			label := fmt.Sprintf("할 일 %d", i+1)
			elements = append(elements, answerElements(i, label, clip(t.String(), model.DialogElementHelpTextMaxLength), prev.answer)...)
		}
	}
	elements = append(elements,
		textarea(fieldDelays, "늦어지는 일", joinLines(r.Delays), "한 줄에 하나씩: "+delayFormat, true),
		textarea(fieldSent, "고객에게 나간 것", strings.Join(r.Sent, "\n"), "한 줄에 하나씩", true),
		textarea(fieldTomorrow, "내일 할 일", joinLines(r.Tomorrow), "한 줄에 하나씩: "+taskFormat, true),
	)
	return newDialog(q, "저녁 보고", basis.stamp(q.PostID), elements)
}

func (r eveningReport) answerFor(it item) answer {
	for _, c := range r.Checks {
		if c.ID == it.ID {
			return c.answer
		}
	}
	if it.Suggested == looksDone {
		return answer{Status: done}
	}
	return answer{}
}

func (r eveningReport) progressOf(t task, nth int) progress {
	for _, p := range r.Tasks {
		if p.task != t {
			continue
		}
		if nth == 0 {
			return p
		}
		nth--
	}
	return progress{}
}

func parseAnswer(sub map[string]any, i int, errs map[string]string) answer {
	a := answer{Status: status(submitted(sub, statusField(i)))}
	if _, ok := a.Status.label(); !ok {
		errs[statusField(i)] = "완료·진행 중·대기 중 중 하나를 골라 주세요."
		return a
	}
	if a.Status == waiting {
		a.WaitingFor = submitted(sub, waitingField(i))
		if a.WaitingFor == "" {
			errs[waitingField(i)] = "누구에게서 무엇을 기다리는지 적어 주세요."
		}
	}
	return a
}

func submitted(sub map[string]any, name string) string {
	s, _ := sub[name].(string)
	return strings.TrimSpace(s)
}

func parseMorning(sub map[string]any) (morningReport, map[string]string) {
	tasks, err := parseTasks(submitted(sub, fieldTasks))
	if err != nil {
		return morningReport{}, map[string]string{fieldTasks: err.Error()}
	}
	if len(tasks) == 0 {
		return morningReport{}, map[string]string{fieldTasks: "할 일을 한 줄 이상 적어 주세요."}
	}
	return morningReport{Tasks: tasks, Blocked: submitted(sub, fieldBlocked)}, nil
}

func parseEvening(sub map[string]any, basis eveningBasis) (eveningReport, map[string]string) {
	errs := map[string]string{}
	var r eveningReport
	switch {
	case basis.items != nil:
		for i, it := range basis.items.Items {
			r.Checks = append(r.Checks, check{item: it, answer: parseAnswer(sub, i, errs)})
		}
	case basis.morning != nil:
		for i, t := range basis.morning.Tasks {
			r.Tasks = append(r.Tasks, progress{task: t, answer: parseAnswer(sub, i, errs)})
		}
	}
	var err error
	if r.Delays, err = parseDelays(submitted(sub, fieldDelays)); err != nil {
		errs[fieldDelays] = err.Error()
	}
	r.Sent = lines(submitted(sub, fieldSent))
	if r.Tomorrow, err = parseTasks(submitted(sub, fieldTomorrow)); err != nil {
		errs[fieldTomorrow] = err.Error()
	}
	if len(errs) > 0 {
		return eveningReport{}, errs
	}
	return r, nil
}
