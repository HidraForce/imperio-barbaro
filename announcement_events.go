package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
)

type announcementEventAvailability struct {
	Allowed   bool   `json:"allowed"`
	Reason    string `json:"reason"`
	StartsAt  int64  `json:"startsAt,omitempty"`
	EndsAt    int64  `json:"endsAt,omitempty"`
	CheckedAt int64  `json:"checkedAt"`
}

type announcementWarEvent struct {
	State            string `json:"state"`
	StartTime        string `json:"startTime"`
	EndTime          string `json:"endTime"`
	AttacksPerMember int    `json:"attacksPerMember"`
	Clan             struct {
		Tag string `json:"tag"`
	} `json:"clan"`
	Opponent struct {
		Tag string `json:"tag"`
	} `json:"opponent"`
}

func unavailableAnnouncementEvent(reason string, now time.Time) announcementEventAvailability {
	return announcementEventAvailability{Reason: reason, CheckedAt: now.Unix()}
}

func announcementEventTag(tag string) string {
	return strings.ToUpper(normalizeTag(tag))
}

func announcementEventWindow(start, end, now time.Time, inactive string) announcementEventAvailability {
	result := unavailableAnnouncementEvent(inactive, now)
	if start.IsZero() || end.IsZero() || !end.After(start) {
		result.Reason = "Não foi possível confirmar os horários deste evento."
		return result
	}
	result.StartsAt, result.EndsAt = start.Unix(), end.Unix()
	if now.Before(start) || !now.Before(end) {
		return result
	}
	result.Allowed, result.Reason = true, "Evento em andamento."
	return result
}

func (result announcementEventAvailability) current(now time.Time) announcementEventAvailability {
	if result.Allowed && (result.StartsAt <= 0 || result.EndsAt <= result.StartsAt || now.Unix() < result.StartsAt || now.Unix() >= result.EndsAt) {
		result.Allowed = false
		result.Reason = "Este evento não está em andamento. Atualize os comunicados."
	}
	return result
}

func announcementWarWindow(war announcementWarEvent, tag string, attacks int, second bool, now time.Time) announcementEventAvailability {
	if war.State != "inWar" || war.AttacksPerMember != attacks || (announcementEventTag(war.Clan.Tag) != tag && announcementEventTag(war.Opponent.Tag) != tag) {
		if attacks == 1 {
			return unavailableAnnouncementEvent("Este aviso exige uma rodada da CWL em andamento para este clã, com um ataque por jogador.", now)
		}
		return unavailableAnnouncementEvent("Este aviso exige uma guerra em andamento para este clã, com dois ataques por jogador.", now)
	}
	start, startErr := time.Parse("20060102T150405.000Z", war.StartTime)
	end, endErr := time.Parse("20060102T150405.000Z", war.EndTime)
	if startErr != nil || endErr != nil {
		return unavailableAnnouncementEvent("O horário desta guerra não pôde ser confirmado.", now)
	}
	if second {
		start = start.Add(12 * time.Hour)
	}
	result := announcementEventWindow(start, end, now, "Esta guerra não está em andamento.")
	if second && end.After(start) && now.Before(start) {
		result.Reason = fmt.Sprintf("O segundo ataque será liberado em %s, após 12 horas de guerra.", start.In(time.FixedZone("Brasília", -3*3600)).Format("02/01 às 15:04"))
	}
	return result
}

func (a *app) announcementWarAvailability(ctx context.Context, clanID string, now time.Time) (announcementEventAvailability, announcementEventAvailability) {
	tag := announcementEventTag(a.clanTags[clanID])
	body, _, err := a.fetchClash(ctx, "/clans/"+url.PathEscape("#"+tag)+"/currentwar")
	var war announcementWarEvent
	if err != nil || json.Unmarshal(body, &war) != nil {
		blocked := unavailableAnnouncementEvent("Não foi possível conferir a guerra. Atualize os dados e tente novamente.", now)
		return blocked, blocked
	}
	return announcementWarWindow(war, tag, 2, false, now), announcementWarWindow(war, tag, 2, true, now)
}

func (a *app) announcementRaidAvailability(ctx context.Context, clanID string, now time.Time) announcementEventAvailability {
	tag := announcementEventTag(a.clanTags[clanID])
	body, _, err := a.fetchClash(ctx, "/clans/"+url.PathEscape("#"+tag)+"/capitalraidseasons?limit=1")
	var response struct {
		Items []struct {
			State     string `json:"state"`
			StartTime string `json:"startTime"`
			EndTime   string `json:"endTime"`
		} `json:"items"`
	}
	if err != nil || json.Unmarshal(body, &response) != nil {
		return unavailableAnnouncementEvent("Não foi possível conferir as raids deste clã. Atualize os dados e tente novamente.", now)
	}
	if len(response.Items) != 1 || response.Items[0].State != "ongoing" {
		return unavailableAnnouncementEvent("As raids deste clã não estão em andamento.", now)
	}
	start, startErr := time.Parse("20060102T150405.000Z", response.Items[0].StartTime)
	end, endErr := time.Parse("20060102T150405.000Z", response.Items[0].EndTime)
	if startErr != nil || endErr != nil {
		return unavailableAnnouncementEvent("Não foi possível confirmar os horários das raids.", now)
	}
	return announcementEventWindow(start, end, now, "As raids deste clã não estão em andamento.")
}

func (a *app) announcementGamesAvailability(ctx context.Context, clanID string, now time.Time) announcementEventAvailability {
	tag := normalizeTag(a.clanTags[clanID])
	doc, _, err := readClanGamesDocument(ctx, a.db, tag, now.UTC().Format("2006-01"))
	if err != nil {
		return unavailableAnnouncementEvent("Não foi possível conferir o período dos Jogos do clã.", now)
	}
	start, end := clanGamesTimes(doc.Event)
	return announcementEventWindow(start, end, now, "Os Jogos do clã não estão em andamento.")
}

func (a *app) announcementLeagueAvailability(ctx context.Context, clanID string, now time.Time) announcementEventAvailability {
	tag := announcementEventTag(a.clanTags[clanID])
	_, group, _, err := a.fetchLeagueGroup(ctx, tag)
	if err != nil {
		return unavailableAnnouncementEvent("Não foi possível conferir a CWL deste clã. Atualize os dados e tente novamente.", now)
	}
	belongs := false
	for _, clan := range group.Clans {
		belongs = belongs || announcementEventTag(clan.Tag) == tag
	}
	if group.State != "inWar" || !belongs || len(group.Rounds) == 0 || len(group.Rounds) > 15 {
		return unavailableAnnouncementEvent("A CWL deste clã não está em andamento.", now)
	}
	seen := map[string]bool{}
	fetched := 0
	for round := len(group.Rounds) - 1; round >= 0; round-- {
		warTags := []string{}
		for _, warTag := range group.Rounds[round].WarTags {
			key := announcementEventTag(warTag)
			if key == "" || key == "0" || seen[key] {
				continue
			}
			if !playerTagPattern.MatchString("#" + key) {
				return unavailableAnnouncementEvent("As guerras da CWL não puderam ser confirmadas.", now)
			}
			seen[key] = true
			warTags = append(warTags, key)
		}
		if len(warTags) > 16 || fetched+len(warTags) > 16 {
			return unavailableAnnouncementEvent("Não foi possível confirmar uma rodada ativa deste clã na CWL.", now)
		}
		fetched += len(warTags)
		results := make([]announcementEventAvailability, len(warTags))
		var workers sync.WaitGroup
		slots := make(chan struct{}, 4)
		for index, warTag := range warTags {
			workers.Add(1)
			go func(index int, warTag string) {
				defer workers.Done()
				select {
				case slots <- struct{}{}:
				case <-ctx.Done():
					return
				}
				defer func() { <-slots }()
				body, _, fetchErr := a.fetchClash(ctx, "/clanwarleagues/wars/"+url.PathEscape("#"+warTag))
				var war announcementWarEvent
				if fetchErr == nil && json.Unmarshal(body, &war) == nil {
					if war.AttacksPerMember == 0 {
						var fields map[string]json.RawMessage
						if json.Unmarshal(body, &fields) == nil && fields["attacksPerMember"] == nil {
							war.AttacksPerMember = 1
						}
					}
					results[index] = announcementWarWindow(war, tag, 1, false, now)
				}
			}(index, warTag)
		}
		workers.Wait()
		for _, result := range results {
			if result.Allowed {
				return result
			}
		}
		if ctx.Err() != nil {
			break
		}
	}
	return unavailableAnnouncementEvent("Não há rodada da CWL em batalha confirmada para este clã.", now)
}

func (a *app) announcementEventAvailability(ctx context.Context, clanID, kind string, now time.Time) announcementEventAvailability {
	if announcementEventTag(a.clanTags[clanID]) == "" || a.token == "" {
		return unavailableAnnouncementEvent("Configure a API e a tag deste clã para conferir o evento antes de enviar.", now)
	}
	switch kind {
	case "war-zero", "war-second":
		first, second := a.announcementWarAvailability(ctx, clanID, now)
		if kind == "war-second" {
			return second
		}
		return first
	case "raids":
		return a.announcementRaidAvailability(ctx, clanID, now)
	case "games":
		return a.announcementGamesAvailability(ctx, clanID, now)
	case "cwl":
		return a.announcementLeagueAvailability(ctx, clanID, now)
	default:
		return unavailableAnnouncementEvent("Este aviso não corresponde a um evento disponível.", now)
	}
}

func (a *app) announcementAvailability(ctx context.Context, clanID string, now time.Time) map[string]announcementEventAvailability {
	result := map[string]announcementEventAvailability{}
	var mu sync.Mutex
	var workers sync.WaitGroup
	for _, kind := range []string{"war-zero", "raids", "games", "cwl"} {
		workers.Add(1)
		go func(kind string) {
			defer workers.Done()
			var availability, second announcementEventAvailability
			if kind == "war-zero" && announcementEventTag(a.clanTags[clanID]) != "" && a.token != "" {
				availability, second = a.announcementWarAvailability(ctx, clanID, now)
			} else {
				availability = a.announcementEventAvailability(ctx, clanID, kind, now)
				second = availability
			}
			mu.Lock()
			result[kind] = availability
			if kind == "war-zero" {
				result["war-second"] = second
			}
			mu.Unlock()
		}(kind)
	}
	workers.Wait()
	return result
}
