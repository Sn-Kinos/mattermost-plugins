package main

import (
	"fmt"
	"regexp"
	"strings"
)

type kind string

const (
	morning  kind = "morning"
	evening  kind = "evening"
	itemList kind = "items"
)

type status string

const (
	done        status = "done"
	inProgress  status = "in_progress"
	waiting     status = "waiting"
	unconfirmed status = "unconfirmed"
)

var statuses = []struct {
	value status
	label string
}{
	{done, "완료"},
	{inProgress, "진행 중"},
	{waiting, "대기 중"},
}

func (s status) label() (string, bool) {
	for _, st := range statuses {
		if st.value == s {
			return st.label, true
		}
	}
	return "", false
}

type task struct {
	Project string `json:"project"`
	Title   string `json:"task"`
	Due     string `json:"due"`
}

type answer struct {
	Status     status `json:"status"`
	WaitingFor string `json:"waiting_for,omitempty"`
}

type progress struct {
	task
	answer
}

type source string

const (
	fromMorning   source = "morning"
	fromChecklist source = "checklist"
)

type suggestion string

const (
	looksDone suggestion = "done"
	unknown   suggestion = "unknown"
)

type item struct {
	ID        string     `json:"id"`
	Text      string     `json:"text"`
	Sources   []source   `json:"sources"`
	Suggested suggestion `json:"suggested"`
	Evidence  string     `json:"evidence,omitempty"`
}

type check struct {
	item
	answer
}

type itemsEntry struct {
	SetBy     string `json:"set_by"`
	UpdatedAt int64  `json:"updated_at"`
	Items     []item `json:"items"`
}

type delay struct {
	Project string `json:"project"`
	Title   string `json:"task"`
	From    string `json:"from"`
	To      string `json:"to"`
}

type morningReport struct {
	Tasks   []task `json:"tasks"`
	Blocked string `json:"blocked"`
}

type eveningReport struct {
	Tasks    []progress `json:"tasks"`
	Checks   []check    `json:"checks,omitempty"`
	Delays   []delay    `json:"delays"`
	Sent     []string   `json:"sent_to_clients"`
	Tomorrow []task     `json:"tomorrow"`
}

type meta struct {
	QuestionID string `json:"question_id"`
	ReplyID    string `json:"reply_id"`
	AskedBy    string `json:"asked_by"`
	UpdatedAt  int64  `json:"updated_at"`
}

type morningEntry struct {
	meta
	morningReport
}

type eveningEntry struct {
	meta
	eveningReport
}

const (
	taskFormat  = "[프로젝트] 할 일, 기한"
	delayFormat = "[프로젝트] 할 일, 원래 기한 → 새 기한"
)

var (
	taskLine  = regexp.MustCompile(`^\[([^\]]+)\]\s*(.+),\s*(.+)$`)
	delayLine = regexp.MustCompile(`^\[([^\]]+)\]\s*(.+),\s*(.+?)\s*(?:→|->)\s*(.+)$`)
)

func lines(text string) []string {
	var out []string
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "-*•"))
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func fields(re *regexp.Regexp, line string) []string {
	m := re.FindStringSubmatch(line)
	if m == nil {
		return nil
	}
	out := make([]string, len(m)-1)
	for i, s := range m[1:] {
		if out[i] = strings.TrimSpace(s); out[i] == "" {
			return nil
		}
	}
	return out
}

func badLine(line, format string) rejection {
	return rejection(fmt.Sprintf("「%s」 꼴로 고쳐 주세요: %s", format, line))
}

func parseTasks(text string) ([]task, error) {
	var tasks []task
	for _, line := range lines(text) {
		m := fields(taskLine, line)
		if m == nil {
			return nil, badLine(line, taskFormat)
		}
		tasks = append(tasks, task{m[0], m[1], m[2]})
	}
	return tasks, nil
}

func parseDelays(text string) ([]delay, error) {
	var delays []delay
	for _, line := range lines(text) {
		m := fields(delayLine, line)
		if m == nil {
			return nil, badLine(line, delayFormat)
		}
		delays = append(delays, delay{m[0], m[1], m[2], m[3]})
	}
	return delays, nil
}

func (t task) String() string { return fmt.Sprintf("[%s] %s, %s", t.Project, t.Title, t.Due) }

func (d delay) String() string {
	return fmt.Sprintf("[%s] %s, %s → %s", d.Project, d.Title, d.From, d.To)
}

func joinLines[T fmt.Stringer](items []T) string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.String()
	}
	return strings.Join(out, "\n")
}

type message struct{ strings.Builder }

func (m *message) section(title string, items []string) {
	if m.Len() > 0 {
		m.WriteString("\n")
	}
	fmt.Fprintf(m, "**%s**\n", title)
	if len(items) == 0 {
		m.WriteString("없음\n")
	}
	for _, item := range items {
		fmt.Fprintf(m, "- %s\n", item)
	}
}

func taskItems(tasks []task) []string {
	out := make([]string, len(tasks))
	for i, t := range tasks {
		out[i] = fmt.Sprintf("[%s] %s · 기한 %s", t.Project, t.Title, t.Due)
	}
	return out
}

func (r morningReport) message() string {
	var m message
	m.section("오늘 할 일", taskItems(r.Tasks))
	var blocked []string
	if r.Blocked != "" {
		blocked = []string{r.Blocked}
	}
	m.section("막힌 것", blocked)
	return m.String()
}

func (a answer) line(text string) string {
	label, _ := a.Status.label()
	line := fmt.Sprintf("%s · %s", label, text)
	if a.Status == waiting {
		line += " — 기다리는 것: " + a.WaitingFor
	}
	return line
}

func (r eveningReport) message() string {
	var m message
	if len(r.Tasks) > 0 {
		lines := make([]string, len(r.Tasks))
		for i, p := range r.Tasks {
			lines[i] = p.line(fmt.Sprintf("[%s] %s", p.Project, p.Title))
		}
		m.section("아침 할 일", lines)
	}
	if len(r.Checks) > 0 {
		lines := make([]string, len(r.Checks))
		for i, c := range r.Checks {
			lines[i] = c.line(c.Text)
		}
		m.section("오늘 할 일", lines)
	}
	delays := make([]string, len(r.Delays))
	for i, d := range r.Delays {
		delays[i] = fmt.Sprintf("[%s] %s · %s → %s", d.Project, d.Title, d.From, d.To)
	}
	m.section("늦어지는 일", delays)
	m.section("고객에게 나간 것", r.Sent)
	m.section("내일 할 일", taskItems(r.Tomorrow))
	return m.String()
}
