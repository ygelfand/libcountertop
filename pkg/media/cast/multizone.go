package cast

import (
	"encoding/json"
	"net/http"
)

const (
	TypeJoinGroup    = "multizone/join_group"
	TypeLeaveGroup   = "multizone/leave_group"
	TypeDisbandGroup = "multizone/disband_group"
)

type MultizoneGroup struct {
	UUID              string  `json:"uuid"`
	Name              string  `json:"name"`
	ElectedLeader     string  `json:"elected_leader"`
	Leader            string  `json:"leader"`
	ChannelSelection  string  `json:"channel_selection"`
	StereoBalance     float64 `json:"stereo_balance"`
	MultichannelGroup bool    `json:"multichannel_group"`
	VideoGroup        bool    `json:"video_group"`
	CreatedByCloud    bool    `json:"created_by_cloud"`
}

type joinGroup struct {
	UUID              string  `json:"uuid"`
	Name              string  `json:"name"`
	Leader            string  `json:"leader"`
	ChannelSelection  string  `json:"channel_selection"`
	StereoBalance     float64 `json:"stereo_balance"`
	MultichannelGroup bool    `json:"multichannel_group"`
}

func (r *Receiver) multizone(m Message, req setupRequest) ([]Message, error) {
	switch req.Type {
	case TypeJoinGroup:
		var ask joinGroup
		if json.Unmarshal(req.Data, &ask) != nil || ask.UUID == "" || ask.Name == "" {
			return setupAnswer(m, req, http.StatusBadRequest, nil)
		}
		if r.JoinGroup(MultizoneGroup{
			UUID:              ask.UUID,
			Name:              ask.Name,
			Leader:            ask.Leader,
			ChannelSelection:  ask.ChannelSelection,
			StereoBalance:     ask.StereoBalance,
			MultichannelGroup: ask.MultichannelGroup,
		}) != nil {
			return setupAnswer(m, req, http.StatusConflict, nil)
		}
	default:
		var ask struct {
			UUID string `json:"uuid"`
		}
		if json.Unmarshal(req.Data, &ask) != nil || ask.UUID == "" {
			return setupAnswer(m, req, http.StatusBadRequest, nil)
		}
		if r.LeaveGroup(ask.UUID) != nil {
			return setupAnswer(m, req, http.StatusConflict, nil)
		}
	}
	return setupAnswer(m, req, http.StatusOK, nil)
}
