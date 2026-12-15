package items

import (
	"errors"
	"strconv"
)

const herdrToggleGroup = "toggle-group"
const herdrToggleList = "toggle-list"

// HerdrMenuActions are the actions behind Herdr's bar items: an agent's
// details, the overflow list, or a status group.
//
//nolint:gochecknoglobals // A fixed list that the command validates against.
var HerdrMenuActions = []string{herdrToggle, herdrToggleList, herdrToggleGroup}

type herdrPopupRequest struct {
	action, host, address, group string
}

func (request herdrPopupRequest) isList() bool {
	return request.action == herdrToggleList || request.action == herdrToggleGroup
}

func parseHerdrPopup(action, target string) (herdrPopupRequest, error) {
	request := herdrPopupRequest{action: action, host: herdrOverflow, address: target}
	switch action {
	case herdrToggle:
		request.host = herdrName(target)
	case herdrToggleList:
		if _, err := strconv.Atoi(target); err != nil {
			return request, err
		}
	case herdrToggleGroup:
		if !herdrGrouped(target) {
			return request, errors.New("expected idle, done, or error group")
		}
		request.group, request.host = target, herdrGroupName(target)
	default:
		return request, errors.New("unknown Herdr menu action")
	}
	return request, nil
}
