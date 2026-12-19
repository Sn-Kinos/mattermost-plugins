package main

import (
	"encoding/json"
	"fmt"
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

// dialogState travels through the client and back on submit. MorningAt pins
// the morning tasks the evening dialog was built from.
type dialogState struct {
	PostID    string `json:"post_id"`
	MorningAt int64  `json:"morning_at"`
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

func eveningDialog(q question, morning *morningEntry, saved *eveningEntry) model.OpenDialogRequest {
	var r eveningReport
	if saved != nil {
		r = saved.eveningReport
	}
	state := dialogState{PostID: q.PostID}
	var elements []model.DialogElement
	if morning != nil {
		state.MorningAt = morning.UpdatedAt
		options := make([]*model.PostActionOptions, len(statuses))
		for i, s := range statuses {
			options[i] = &model.PostActionOptions{Text: s.label, Value: string(s.value)}
		}
		for i, t := range morning.Tasks {
			prev := r.progressOf(t)
			elements = append(elements,
				model.DialogElement{
					DisplayName: fmt.Sprintf("할 일 %d", i+1),
					Name:        statusField(i),
					Type:        "radio",
					Default:     string(prev.Status),
					HelpText:    clip(t.String(), model.DialogElementHelpTextMaxLength),
					Options:     options,
				},
				model.DialogElement{
					DisplayName: fmt.Sprintf("기다리는 것 %d", i+1),
					Name:        waitingField(i),
					Type:        "text",
					Default:     prev.WaitingFor,
					Placeholder: "대기 중이면 누구에게서 무엇을",
					Optional:    true,
					MaxLength:   model.DialogElementTextMaxLength,
				},
			)
		}
	}
	elements = append(elements,
		textarea(fieldDelays, "늦어지는 일", joinLines(r.Delays), "한 줄에 하나씩: "+delayFormat, true),
		textarea(fieldSent, "고객에게 나간 것", strings.Join(r.Sent, "\n"), "한 줄에 하나씩", true),
		textarea(fieldTomorrow, "내일 할 일", joinLines(r.Tomorrow), "한 줄에 하나씩: "+taskFormat, true),
	)
	return newDialog(q, "저녁 보고", state, elements)
}

func (r eveningReport) progressOf(t task) progress {
	for _, p := range r.Tasks {
		if p.task == t {
			return p
		}
	}
	return progress{}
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

func parseEvening(sub map[string]any, morningTasks []task) (eveningReport, map[string]string) {
	errs := map[string]string{}
	var r eveningReport
	for i, t := range morningTasks {
		s := status(submitted(sub, statusField(i)))
		if _, ok := s.label(); !ok {
			errs[statusField(i)] = "완료·진행 중·대기 중 중 하나를 골라 주세요."
			continue
		}
		p := progress{task: t, Status: s}
		if s == waiting {
			p.WaitingFor = submitted(sub, waitingField(i))
			if p.WaitingFor == "" {
				errs[waitingField(i)] = "누구에게서 무엇을 기다리는지 적어 주세요."
			}
		}
		r.Tasks = append(r.Tasks, p)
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
