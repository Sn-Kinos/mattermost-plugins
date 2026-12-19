package main

import (
	"errors"
	"net/http"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

const (
	pluginID  = "io.github.sn-kinos.daily-report"
	openPath  = "/open"
	submitURL = "/plugins/" + pluginID + "/submit"
	openURL   = "/plugins/" + pluginID + openPath
)

type rejection string

func (r rejection) Error() string { return string(r) }

type question struct {
	PostID    string
	ChannelID string
	AskedBy   string
	Kind      kind
	Date      string
	Username  string
}

type api interface {
	GetPost(postID string) (*model.Post, *model.AppError)
	GetUser(userID string) (*model.User, *model.AppError)
	HasPermissionToChannel(userID, channelID string, permission *model.Permission) bool
}

// loadQuestion reads the question from the post itself, so a forged request
// body or dialog state can only point at a real question, and checks that
// userID can reply in its channel and is the person it asks.
func loadQuestion(a api, postID, userID string) (question, error) {
	post, appErr := a.GetPost(postID)
	if appErr != nil {
		if appErr.StatusCode == http.StatusNotFound {
			return question{}, rejection("질문 글을 찾지 못했습니다.")
		}
		return question{}, appErr
	}
	q, ok := questionOf(post)
	if !ok {
		return question{}, rejection("일일보고 질문 글이 아닙니다.")
	}
	author, appErr := a.GetUser(post.UserId)
	if appErr != nil {
		return question{}, appErr
	}
	if !author.IsBot {
		return question{}, rejection("일일보고 질문 글이 아닙니다.")
	}
	if !a.HasPermissionToChannel(userID, q.ChannelID, model.PermissionCreatePost) {
		return question{}, rejection("이 채널에 글을 쓸 수 없습니다.")
	}
	user, appErr := a.GetUser(userID)
	if appErr != nil {
		return question{}, appErr
	}
	if user.Username != q.Username {
		return question{}, rejection("@" + q.Username + " 님의 보고입니다. 본인만 쓸 수 있습니다.")
	}
	return q, nil
}

func questionOf(post *model.Post) (question, bool) {
	if post.RootId != "" || post.DeleteAt != 0 {
		return question{}, false
	}
	var buttons []*model.PostActionIntegration
	for _, attachment := range post.Attachments() {
		for _, action := range attachment.Actions {
			if action.Integration != nil && action.Integration.URL == openURL {
				buttons = append(buttons, action.Integration)
			}
		}
	}
	if len(buttons) != 1 {
		return question{}, false
	}
	k, _ := buttons[0].Context["kind"].(string)
	date, _ := buttons[0].Context["date"].(string)
	username, _ := buttons[0].Context["user"].(string)
	if (kind(k) != morning && kind(k) != evening) || !validDate(date) || username == "" {
		return question{}, false
	}
	return question{post.Id, post.ChannelId, post.UserId, kind(k), date, username}, true
}

func validDate(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

func isRejection(err error) (rejection, bool) {
	var r rejection
	ok := errors.As(err, &r)
	return r, ok
}
