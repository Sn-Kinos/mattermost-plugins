package main

import (
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
)

const (
	maxItems         = 50
	maxItemIDBytes   = 64
	maxItemTextBytes = model.DialogElementHelpTextMaxLength
	maxEvidenceBytes = 90
)

type itemInput struct {
	ID        string     `json:"id"`
	Text      string     `json:"text"`
	Source    source     `json:"source"`
	Suggested suggestion `json:"suggested"`
	Evidence  string     `json:"evidence"`
}

func oneLine(s string, limit int) bool {
	return s != "" && len(s) <= limit && !strings.ContainsAny(s, "\r\n")
}

func parseItems(in []itemInput) ([]item, error) {
	if len(in) > maxItems {
		return nil, fmt.Errorf("items: at most %d", maxItems)
	}
	out := []item{}
	index := map[string]int{}
	for n, it := range in {
		id, text, evidence := strings.TrimSpace(it.ID), strings.TrimSpace(it.Text), strings.TrimSpace(it.Evidence)
		switch {
		case !oneLine(id, maxItemIDBytes):
			return nil, fmt.Errorf("items[%d].id: one line, 1-%d bytes", n, maxItemIDBytes)
		case !oneLine(text, maxItemTextBytes):
			return nil, fmt.Errorf("items[%d].text: one line, 1-%d bytes", n, maxItemTextBytes)
		case it.Source != fromMorning && it.Source != fromChecklist:
			return nil, fmt.Errorf("items[%d].source: %q or %q", n, fromMorning, fromChecklist)
		case it.Suggested != looksDone && it.Suggested != unknown:
			return nil, fmt.Errorf("items[%d].suggested: %q or %q", n, looksDone, unknown)
		case it.Suggested == looksDone && !oneLine(evidence, maxEvidenceBytes):
			return nil, fmt.Errorf("items[%d].evidence: one line, 1-%d bytes when suggested is %q", n, maxEvidenceBytes, looksDone)
		case it.Suggested == unknown && evidence != "":
			return nil, fmt.Errorf("items[%d].evidence: only when suggested is %q", n, looksDone)
		}
		next := item{ID: id, Text: text, Sources: []source{it.Source}, Suggested: it.Suggested, Evidence: evidence}
		i, seen := index[id]
		if !seen {
			index[id] = len(out)
			out = append(out, next)
			continue
		}
		next.Sources = out[i].Sources
		if !slices.Contains(next.Sources, it.Source) {
			next.Sources = append(next.Sources, it.Source)
		}
		out[i] = next
	}
	return out, nil
}

func (p *Plugin) serveItems(w http.ResponseWriter, r *http.Request, userID string) {
	bot, appErr := p.API.GetUser(userID)
	if appErr != nil || !bot.IsBot {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	query := r.URL.Query()
	date, username := query.Get("date"), query.Get("user")
	if !validDate(date) || username == "" {
		http.Error(w, "date=YYYY-MM-DD and user=<username>", http.StatusBadRequest)
		return
	}
	person, appErr := p.API.GetUserByUsername(username)
	if appErr != nil {
		http.Error(w, "unknown user", http.StatusNotFound)
		return
	}
	var body struct {
		Items []itemInput `json:"items"`
	}
	if !decode(w, r, &body) {
		return
	}
	list, err := parseItems(body.Items)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	entry, err := p.putItems(reportKey(date, person.Id, itemList), itemsEntry{SetBy: bot.Id, UpdatedAt: model.GetMillis(), Items: list})
	if err != nil {
		p.API.LogError("put daily report items", "err", err.Error())
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, entry)
}

func (p *Plugin) putItems(key string, entry itemsEntry) (itemsEntry, error) {
	p.writing.Lock()
	defer p.writing.Unlock()
	if len(entry.Items) == 0 {
		if appErr := p.API.KVDelete(key); appErr != nil {
			return itemsEntry{}, appErr
		}
		return entry, nil
	}
	saved, err := load[itemsEntry](p.API, key)
	if err != nil {
		return itemsEntry{}, err
	}
	if saved != nil && saved.SetBy == entry.SetBy && reflect.DeepEqual(saved.Items, entry.Items) {
		return *saved, nil
	}
	return entry, save(p.API, key, entry)
}
