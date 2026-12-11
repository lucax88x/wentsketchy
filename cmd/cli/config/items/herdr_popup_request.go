package items

import (
	"errors"
	"strconv"
	"strings"
)

const herdrToggleGroup = "toggle-group"
const herdrGroupDetails = "group-details"
const herdrGroupAction = "group"
const herdrToggleList = "toggle-list"

type herdrPopupRequest struct {
	action, host, address, group string
	page                         int
}

func (request herdrPopupRequest) isList() bool {
	return request.action == "list" || request.action == herdrToggleList ||
		request.action == herdrGroupAction || request.action == herdrToggleGroup
}

func parseHerdrPopup(action, target string) (herdrPopupRequest, error) {
	request := herdrPopupRequest{action: action, host: herdrOverflow, address: target}
	switch action {
	case herdrToggle:
		request.host = herdrName(target)
	case "details":
	case popupCloseAction:
		if status, grouped := strings.CutPrefix(target, "group:"); grouped {
			request.group = status
		} else if target != "overflow" {
			request.host = herdrName(target)
		}
	case "list", herdrToggleList:
		page, err := strconv.Atoi(target)
		if err != nil {
			return request, err
		}
		request.page = page
	case herdrToggleGroup:
		request.group = target
	case herdrGroupAction, herdrGroupDetails:
		status, value, found := strings.Cut(target, ":")
		if !found {
			return request, errors.New("expected <status>:<page-or-address>")
		}
		request.group = status
		if action == herdrGroupDetails {
			request.address = value
		} else {
			page, err := strconv.Atoi(value)
			if err != nil {
				return request, err
			}
			request.page = page
		}
	default:
		return request, errors.New("unknown Herdr popup action")
	}
	if request.group != "" || action == herdrToggleGroup || action == herdrGroupAction || action == herdrGroupDetails ||
		action == popupCloseAction && strings.HasPrefix(target, "group:") {
		if !herdrGrouped(request.group) {
			return request, errors.New("expected idle, done, or error group")
		}
		request.host = herdrGroupName(request.group)
	}
	return request, nil
}

func herdrCloseTarget(host, address string) string {
	if group, grouped := strings.CutPrefix(host, "herdr.group."); grouped {
		return "group:" + group
	}
	if host == herdrOverflow {
		return "overflow"
	}
	return address
}
