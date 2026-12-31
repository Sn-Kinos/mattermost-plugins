package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

type Plugin struct {
	plugin.MattermostPlugin
	// writing serializes submissions and item lists, so a reply and its stored
	// report change together and an evening report sees the rows it was built
	// from. Team Edition runs a single server.
	writing sync.Mutex
}

func (p *Plugin) ServeHTTP(_ *plugin.Context, w http.ResponseWriter, r *http.Request) {
	userID := r.Header.Get("Mattermost-User-Id")
	if userID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == openPath:
		p.serveOpen(w, r, userID)
	case r.Method == http.MethodPost && r.URL.Path == "/submit":
		p.serveSubmit(w, r, userID)
	case r.Method == http.MethodGet && r.URL.Path == "/reports":
		p.serveReports(w, r, userID)
	case r.Method == http.MethodPut && r.URL.Path == "/items":
		p.serveItems(w, r, userID)
	default:
		http.NotFound(w, r)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(v); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return false
	}
	return true
}

func (p *Plugin) serveOpen(w http.ResponseWriter, r *http.Request, userID string) {
	var req model.PostActionIntegrationRequest
	if !decode(w, r, &req) {
		return
	}
	err := p.open(req, userID)
	if reason, ok := isRejection(err); ok {
		writeJSON(w, model.PostActionIntegrationResponse{EphemeralText: string(reason)})
		return
	}
	if err != nil {
		p.API.LogError("open daily report", "err", err.Error())
		writeJSON(w, model.PostActionIntegrationResponse{EphemeralText: "창을 열지 못했습니다. 잠시 뒤 다시 눌러 주세요."})
		return
	}
	writeJSON(w, model.PostActionIntegrationResponse{})
}

func (p *Plugin) open(req model.PostActionIntegrationRequest, userID string) error {
	q, err := loadQuestion(p.API, req.PostId, userID)
	if err != nil {
		return err
	}
	var dialog model.OpenDialogRequest
	switch q.Kind {
	case morning:
		saved, err := load[morningEntry](p.API, reportKey(q.Date, userID, morning))
		if err != nil {
			return err
		}
		dialog = morningDialog(q, saved)
	case evening:
		basis, err := p.loadEveningBasis(q, userID)
		if err != nil {
			return err
		}
		saved, err := load[eveningEntry](p.API, reportKey(q.Date, userID, evening))
		if err != nil {
			return err
		}
		dialog = eveningDialog(q, basis, saved)
	}
	dialog.TriggerId = req.TriggerId
	if appErr := p.API.OpenInteractiveDialog(dialog); appErr != nil {
		return appErr
	}
	return nil
}

func (p *Plugin) serveSubmit(w http.ResponseWriter, r *http.Request, userID string) {
	var req model.SubmitDialogRequest
	if !decode(w, r, &req) {
		return
	}
	if req.Cancelled {
		writeJSON(w, model.SubmitDialogResponse{})
		return
	}
	var state dialogState
	if err := json.Unmarshal([]byte(req.State), &state); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	p.writing.Lock()
	fieldErrs, err := p.submit(state, req.Submission, userID)
	p.writing.Unlock()
	if reason, ok := isRejection(err); ok {
		writeJSON(w, model.SubmitDialogResponse{Error: string(reason)})
		return
	}
	if err != nil {
		p.API.LogError("submit daily report", "err", err.Error())
		writeJSON(w, model.SubmitDialogResponse{Error: "저장하지 못했습니다. 잠시 뒤 다시 제출해 주세요."})
		return
	}
	writeJSON(w, model.SubmitDialogResponse{Errors: fieldErrs})
}

func (p *Plugin) submit(state dialogState, sub map[string]any, userID string) (map[string]string, error) {
	q, err := loadQuestion(p.API, state.PostID, userID)
	if err != nil {
		return nil, err
	}
	key := reportKey(q.Date, userID, q.Kind)
	switch q.Kind {
	case morning:
		report, fieldErrs := parseMorning(sub)
		if fieldErrs != nil {
			return fieldErrs, nil
		}
		saved, err := load[morningEntry](p.API, key)
		if err != nil {
			return nil, err
		}
		entry := morningEntry{morningReport: report}
		if saved != nil {
			entry.meta = saved.meta
		}
		if err := p.publish(q, userID, &entry.meta, report.message()); err != nil {
			return nil, err
		}
		return nil, save(p.API, key, entry)
	default:
		basis, err := p.loadEveningBasis(q, userID)
		if err != nil {
			return nil, err
		}
		if basis.stamp(q.PostID) != state {
			if basis.items != nil || state.ItemsAt != 0 {
				return nil, rejection("그사이 할 일 목록이 바뀌었습니다. 창을 닫고 버튼을 다시 눌러 주세요.")
			}
			return nil, rejection("그사이 아침 보고가 바뀌었습니다. 창을 닫고 버튼을 다시 눌러 주세요.")
		}
		report, fieldErrs := parseEvening(sub, basis)
		if fieldErrs != nil {
			return fieldErrs, nil
		}
		saved, err := load[eveningEntry](p.API, key)
		if err != nil {
			return nil, err
		}
		entry := eveningEntry{eveningReport: report}
		if saved != nil {
			entry.meta = saved.meta
		}
		if err := p.publish(q, userID, &entry.meta, report.message()); err != nil {
			return nil, err
		}
		return nil, save(p.API, key, entry)
	}
}

type eveningBasis struct {
	morning *morningEntry
	items   *itemsEntry
}

func (p *Plugin) loadEveningBasis(q question, userID string) (eveningBasis, error) {
	am, err := load[morningEntry](p.API, reportKey(q.Date, userID, morning))
	if err != nil {
		return eveningBasis{}, err
	}
	list, err := load[itemsEntry](p.API, reportKey(q.Date, userID, itemList))
	if err != nil {
		return eveningBasis{}, err
	}
	if list != nil && list.SetBy != q.AskedBy {
		list = nil
	}
	return eveningBasis{morning: am, items: list}, nil
}

func (b eveningBasis) stamp(postID string) dialogState {
	s := dialogState{PostID: postID}
	switch {
	case b.items != nil:
		s.ItemsAt = b.items.UpdatedAt
	case b.morning != nil:
		s.MorningAt = b.morning.UpdatedAt
	}
	return s
}

func (p *Plugin) publish(q question, userID string, m *meta, text string) error {
	title := map[kind]string{morning: "아침", evening: "저녁"}[q.Kind]
	text = fmt.Sprintf("#### %s %s 보고\n%s", q.Date, title, text)
	if m.ReplyID != "" && m.QuestionID == q.PostID {
		post, appErr := p.API.GetPost(m.ReplyID)
		switch {
		case appErr == nil && post.DeleteAt == 0:
			post.Message = text
			if _, appErr := p.API.UpdatePost(post); appErr != nil {
				return appErr
			}
			m.AskedBy, m.UpdatedAt = q.AskedBy, model.GetMillis()
			return nil
		case appErr != nil && appErr.StatusCode != http.StatusNotFound:
			return appErr
		}
	}
	post, appErr := p.API.CreatePost(&model.Post{
		UserId:    userID,
		ChannelId: q.ChannelID,
		RootId:    q.PostID,
		Message:   text,
	})
	if appErr != nil {
		return appErr
	}
	if m.ReplyID != "" && m.QuestionID != q.PostID {
		if appErr := p.API.DeletePost(m.ReplyID); appErr != nil && appErr.StatusCode != http.StatusNotFound {
			return appErr
		}
	}
	*m = meta{QuestionID: q.PostID, ReplyID: post.Id, AskedBy: q.AskedBy, UpdatedAt: model.GetMillis()}
	return nil
}

const maxRangeDays = 92

type dayReport struct {
	Date     string        `json:"date"`
	UserID   string        `json:"user_id"`
	Username string        `json:"username"`
	Morning  *morningEntry `json:"morning"`
	Evening  *eveningEntry `json:"evening"`
	Checks   []check       `json:"checks,omitempty"`
	items    *itemsEntry
}

func (p *Plugin) serveReports(w http.ResponseWriter, r *http.Request, userID string) {
	reader, appErr := p.API.GetUser(userID)
	if appErr != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if !reader.IsBot && !reader.IsSystemAdmin() {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	query := r.URL.Query()
	from, to := query.Get("from"), query.Get("to")
	if date := query.Get("date"); date != "" {
		from, to = date, date
	}
	first, err1 := time.Parse(time.DateOnly, from)
	last, err2 := time.Parse(time.DateOnly, to)
	if err1 != nil || err2 != nil || last.Before(first) || last.Sub(first) >= maxRangeDays*24*time.Hour {
		http.Error(w, fmt.Sprintf("date=YYYY-MM-DD or from/to within %d days", maxRangeDays), http.StatusBadRequest)
		return
	}
	var onlyUserID string
	if username := query.Get("user"); username != "" {
		u, appErr := p.API.GetUserByUsername(username)
		if appErr != nil {
			http.Error(w, "unknown user", http.StatusNotFound)
			return
		}
		onlyUserID = u.Id
	}
	reports, err := p.reports(from, to, onlyUserID)
	if err != nil {
		p.API.LogError("read daily reports", "err", err.Error())
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if reader.IsBot {
		reports = ownedBy(reports, reader.Id)
	}
	for i := range reports {
		reports[i].Checks = checksOf(reports[i].items, reports[i].Evening)
		if reports[i].Evening != nil {
			reports[i].Evening.Checks = nil
		}
	}
	writeJSON(w, map[string][]dayReport{"reports": reports})
}

func (p *Plugin) reports(from, to, onlyUserID string) ([]dayReport, error) {
	keys, err := allKeys(p.API)
	if err != nil {
		return nil, err
	}
	reports := []dayReport{}
	index := map[string]int{}
	usernames := map[string]string{}
	for _, key := range keys {
		date, uid, k, ok := splitKey(key)
		if !ok || date < from || date > to || (onlyUserID != "" && uid != onlyUserID) {
			continue
		}
		i, seen := index[date+"/"+uid]
		if !seen {
			if _, known := usernames[uid]; !known {
				u, appErr := p.API.GetUser(uid)
				if appErr != nil {
					return nil, appErr
				}
				usernames[uid] = u.Username
			}
			i = len(reports)
			index[date+"/"+uid] = i
			reports = append(reports, dayReport{Date: date, UserID: uid, Username: usernames[uid]})
		}
		switch k {
		case morning:
			if reports[i].Morning, err = load[morningEntry](p.API, key); err != nil {
				return nil, err
			}
		case evening:
			if reports[i].Evening, err = load[eveningEntry](p.API, key); err != nil {
				return nil, err
			}
		case itemList:
			if reports[i].items, err = load[itemsEntry](p.API, key); err != nil {
				return nil, err
			}
		}
	}
	sort.Slice(reports, func(i, j int) bool {
		if reports[i].Date != reports[j].Date {
			return reports[i].Date < reports[j].Date
		}
		return reports[i].Username < reports[j].Username
	})
	return reports, nil
}

func ownedBy(reports []dayReport, botID string) []dayReport {
	out := []dayReport{}
	for _, r := range reports {
		if r.Morning != nil && r.Morning.AskedBy != botID {
			r.Morning = nil
		}
		if r.Evening != nil && r.Evening.AskedBy != botID {
			r.Evening = nil
		}
		if r.items != nil && r.items.SetBy != botID {
			r.items = nil
		}
		if r.Morning != nil || r.Evening != nil || r.items != nil {
			out = append(out, r)
		}
	}
	return out
}

func checksOf(list *itemsEntry, ev *eveningEntry) []check {
	var out []check
	answered := map[string]bool{}
	if ev != nil {
		for _, c := range ev.Checks {
			out = append(out, c)
			answered[c.ID] = true
		}
	}
	if list != nil {
		for _, it := range list.Items {
			if !answered[it.ID] {
				out = append(out, check{item: it, answer: answer{Status: unconfirmed}})
			}
		}
	}
	return out
}
