package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func configureActiveAnnouncementEvents(t *testing.T, a *app) {
	t.Helper()
	if err := initClanGames(a.db); err != nil {
		t.Fatal(err)
	}
	a.token = "event-test-token"
	if a.clanTags == nil {
		a.clanTags = map[string]string{}
	}
	for id, tag := range map[string]string{"1": "P0Y8LQ", "2": "QY8L0P", "3": "PYQ"} {
		if a.clanTags[id] == "" {
			a.clanTags[id] = tag
		}
	}
	now := time.Now().UTC()
	for _, tag := range a.clanTags {
		doc, revision, err := readClanGamesDocument(context.Background(), a.db, tag, now.Format("2006-01"))
		if err != nil {
			t.Fatal(err)
		}
		doc.Event.StartTime, doc.Event.EndTime = now.Add(-time.Hour).Format(time.RFC3339), now.Add(time.Hour).Format(time.RFC3339)
		if err = writeClanGamesDocument(context.Background(), a.db, tag, &doc, revision); err != nil {
			t.Fatal(err)
		}
	}
	a.clash = &http.Client{Transport: clashTransport(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, "/capitalraidseasons") {
			body := fmt.Sprintf(`{"items":[{"state":"ongoing","startTime":"%s","endTime":"%s"}]}`, now.Add(-time.Hour).Format("20060102T150405.000Z"), now.Add(time.Hour).Format("20060102T150405.000Z"))
			return clashResponse(200, body), nil
		}
		return clashResponse(404, `{"reason":"notFound"}`), nil
	})}
}

func announcementTestWar(tag, state string, attacks any, start, end time.Time) string {
	war := map[string]any{
		"state": state, "startTime": start.Format("20060102T150405.000Z"), "endTime": end.Format("20060102T150405.000Z"),
		"clan": map[string]string{"tag": "#" + tag}, "opponent": map[string]string{"tag": "#PYQ"},
	}
	if attacks != nil {
		war["attacksPerMember"] = attacks
	}
	body, _ := json.Marshal(war)
	return string(body)
}

func TestAnnouncementWarWindowsAndSecondAttackThreshold(t *testing.T) {
	start := time.Date(2026, 11, 28, 8, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	for _, test := range []struct {
		name, state, tag string
		at               time.Time
		attacks          int
		second, allowed  bool
	}{
		{"before", "inWar", "P0Y8LQ", start.Add(-time.Second), 2, false, false},
		{"start inclusive", "inWar", "P0Y8LQ", start, 2, false, true},
		{"during", "inWar", "P0Y8LQ", start.Add(time.Hour), 2, false, true},
		{"second before12h", "inWar", "P0Y8LQ", start.Add(12*time.Hour - time.Second), 2, true, false},
		{"second at12h", "inWar", "P0Y8LQ", start.Add(12 * time.Hour), 2, true, true},
		{"end exclusive", "inWar", "P0Y8LQ", end, 2, false, false},
		{"preparation", "preparation", "P0Y8LQ", start.Add(time.Hour), 2, false, false},
		{"ended state", "warEnded", "P0Y8LQ", start.Add(time.Hour), 2, false, false},
		{"one attack", "inWar", "P0Y8LQ", start.Add(time.Hour), 1, false, false},
		{"another clan", "inWar", "QY8L0P", start.Add(time.Hour), 2, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var war announcementWarEvent
			if err := json.Unmarshal([]byte(announcementTestWar(test.tag, test.state, test.attacks, start, end)), &war); err != nil {
				t.Fatal(err)
			}
			result := announcementWarWindow(war, "P0Y8LQ", 2, test.second, test.at)
			if result.Allowed != test.allowed || result.CheckedAt != test.at.Unix() || result.Reason == "" {
				t.Fatal(result)
			}
			if result.Allowed {
				expectedStart := start
				if test.second {
					expectedStart = start.Add(12 * time.Hour)
				}
				if result.StartsAt != expectedStart.Unix() || result.EndsAt != end.Unix() || result.current(end).Allowed {
					t.Fatal("eligibility threshold or cutoff lost", result)
				}
			}
		})
	}
	var invalid announcementWarEvent
	json.Unmarshal([]byte(announcementTestWar("P0Y8LQ", "inWar", 2, start, end)), &invalid)
	invalid.EndTime = "invalid"
	if announcementWarWindow(invalid, "P0Y8LQ", 2, false, start).Allowed {
		t.Fatal("malformed war time allowed")
	}
}

func TestAnnouncementRaidGateRequiresLiveSelectedClanEvent(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name, state string
		start, end  time.Time
		status      int
		allowed     bool
	}{
		{"ongoing", "ongoing", now.Add(-time.Hour), now.Add(time.Hour), 200, true},
		{"before", "ongoing", now.Add(time.Second), now.Add(time.Hour), 200, false},
		{"at start", "ongoing", now, now.Add(time.Hour), 200, true},
		{"at end", "ongoing", now.Add(-time.Hour), now, 200, false},
		{"ended state", "ended", now.Add(-time.Hour), now.Add(time.Hour), 200, false},
		{"unknown state", "inProgress", now.Add(-time.Hour), now.Add(time.Hour), 200, false},
		{"failed API", "ongoing", now.Add(-time.Hour), now.Add(time.Hour), 503, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := testClash(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path != "/v1/clans/#P0Y8LQ/capitalraidseasons" || r.URL.Query().Get("limit") != "1" {
					t.Error("raid gate queried another clan or history", r.URL)
				}
				body := fmt.Sprintf(`{"items":[{"state":"%s","startTime":"%s","endTime":"%s"}]}`, test.state, test.start.Format("20060102T150405.000Z"), test.end.Format("20060102T150405.000Z"))
				return clashResponse(test.status, body), nil
			})
			a.clanTags = map[string]string{"1": "p0y8lq", "2": "QY8L0P"}
			result := a.announcementEventAvailability(context.Background(), "1", "raids", now)
			if result.Allowed != test.allowed || result.CheckedAt != now.Unix() || result.Reason == "" {
				t.Fatal(result)
			}
		})
	}
	for _, body := range []string{`{"items":[]}`, `{"items":[{"state":"ongoing","startTime":"broken","endTime":"broken"}]}`, `null`, `not json`} {
		a := testClash(func(_ *http.Request) (*http.Response, error) { return clashResponse(200, body), nil })
		a.clanTags = map[string]string{"1": "P0Y8LQ"}
		if a.announcementEventAvailability(context.Background(), "1", "raids", now).Allowed {
			t.Fatal("malformed raids allowed", body)
		}
	}
}

func TestAnnouncementGamesGateUsesSelectedClanScheduleAndFailsClosed(t *testing.T) {
	db := integrationDatabase(t, false)
	a := &app{db: db, token: "test-token", clanTags: map[string]string{"1": "P0Y8LQ", "2": "QY8L0P"}}
	start := time.Date(2026, 11, 23, 8, 0, 0, 0, time.UTC)
	end := start.Add(48 * time.Hour)
	if a.announcementEventAvailability(context.Background(), "1", "games", start).Allowed {
		t.Fatal("missing schedule table allowed games")
	}
	if err := initClanGames(db); err != nil {
		t.Fatal(err)
	}
	doc, _, err := readClanGamesDocument(context.Background(), db, "P0Y8LQ", "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	doc.Event.StartTime, doc.Event.EndTime = start.Format(time.RFC3339), end.Format(time.RFC3339)
	if err = writeClanGamesDocument(context.Background(), db, "P0Y8LQ", &doc, 0); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		at      time.Time
		allowed bool
	}{{start.Add(-time.Second), false}, {start, true}, {end.Add(-time.Second), true}, {end, false}} {
		result := a.announcementEventAvailability(context.Background(), "1", "games", test.at)
		if result.Allowed != test.allowed || result.StartsAt != start.Unix() || result.EndsAt != end.Unix() {
			t.Fatal(result)
		}
	}
	other := a.announcementEventAvailability(context.Background(), "2", "games", end)
	if !other.Allowed || other.StartsAt == start.Unix() || other.EndsAt == end.Unix() {
		t.Fatal("another clan's custom schedule was reused", other)
	}
	if a.announcementEventAvailability(context.Background(), "3", "games", start).Allowed {
		t.Fatal("unconfigured clan allowed games")
	}
}

func TestAnnouncementLeagueGateChecksOnlyGroupLinkedOwnWars(t *testing.T) {
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name, groupState, clan, warState string
		attacks                          any
		start, end                       time.Time
		status                           int
		belongs, allowed                 bool
	}{
		{"active", "inWar", "P0Y8LQ", "inWar", 1, now.Add(-time.Hour), now.Add(time.Hour), 200, true, true},
		{"omitted attack count", "inWar", "P0Y8LQ", "inWar", nil, now.Add(-time.Hour), now.Add(time.Hour), 200, true, true},
		{"explicit zero attacks", "inWar", "P0Y8LQ", "inWar", 0, now.Add(-time.Hour), now.Add(time.Hour), 200, true, false},
		{"explicit two attacks", "inWar", "P0Y8LQ", "inWar", 2, now.Add(-time.Hour), now.Add(time.Hour), 200, true, false},
		{"preparation group", "preparation", "P0Y8LQ", "inWar", 1, now.Add(-time.Hour), now.Add(time.Hour), 200, true, false},
		{"ended group", "ended", "P0Y8LQ", "inWar", 1, now.Add(-time.Hour), now.Add(time.Hour), 200, true, false},
		{"clan absent group", "inWar", "P0Y8LQ", "inWar", 1, now.Add(-time.Hour), now.Add(time.Hour), 200, false, false},
		{"another clan war", "inWar", "QY8L0P", "inWar", 1, now.Add(-time.Hour), now.Add(time.Hour), 200, true, false},
		{"preparation war", "inWar", "P0Y8LQ", "preparation", 1, now.Add(-time.Hour), now.Add(time.Hour), 200, true, false},
		{"ended war", "inWar", "P0Y8LQ", "warEnded", 1, now.Add(-time.Hour), now.Add(time.Hour), 200, true, false},
		{"future war", "inWar", "P0Y8LQ", "inWar", 1, now.Add(time.Second), now.Add(time.Hour), 200, true, false},
		{"at war end", "inWar", "P0Y8LQ", "inWar", 1, now.Add(-time.Hour), now, 200, true, false},
		{"war fetch fails", "inWar", "P0Y8LQ", "inWar", 1, now.Add(-time.Hour), now.Add(time.Hour), 503, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var warCalls atomic.Int32
			a := testClash(func(r *http.Request) (*http.Response, error) {
				if strings.HasSuffix(r.URL.Path, "/leaguegroup") {
					groupTag := "QY8L0P"
					if test.belongs {
						groupTag = "P0Y8LQ"
					}
					return clashResponse(200, fmt.Sprintf(`{"state":"%s","season":"2026-11","clans":[{"tag":"#%s"}],"rounds":[{"warTags":["#P0Y8LQ"]},{"warTags":["#0"]}]}`, test.groupState, groupTag)), nil
				}
				warCalls.Add(1)
				if r.URL.Path != "/v1/clanwarleagues/wars/#P0Y8LQ" {
					t.Error("queried a war not linked by the group", r.URL)
				}
				return clashResponse(test.status, announcementTestWar(test.clan, test.warState, test.attacks, test.start, test.end)), nil
			})
			a.clanTags = map[string]string{"1": "p0y8lq"}
			result := a.announcementEventAvailability(context.Background(), "1", "cwl", now)
			if result.Allowed != test.allowed || result.Reason == "" || result.CheckedAt != now.Unix() {
				t.Fatal(result)
			}
			if (!test.belongs || test.groupState != "inWar") && warCalls.Load() != 0 {
				t.Fatal("queried wars without current clan membership", warCalls.Load())
			}
		})
	}
}

func TestAnnouncementLeagueGateSkipsPreparationAndBoundsWarFanout(t *testing.T) {
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	var calls atomic.Int32
	a := testClash(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/leaguegroup") {
			return clashResponse(200, `{"state":"inWar","clans":[{"tag":"#P0Y8LQ"}],"rounds":[{"warTags":["#P0Y8LQ"]},{"warTags":["#QY8L0P"]}]}`), nil
		}
		calls.Add(1)
		state := "preparation"
		if strings.HasSuffix(r.URL.Path, "/#P0Y8LQ") {
			state = "inWar"
		}
		return clashResponse(200, announcementTestWar("P0Y8LQ", state, 1, now.Add(-time.Hour), now.Add(time.Hour))), nil
	})
	a.clanTags = map[string]string{"1": "P0Y8LQ"}
	if result := a.announcementEventAvailability(context.Background(), "1", "cwl", now); !result.Allowed || calls.Load() != 2 {
		t.Fatal("preparing next round hid active current round", result, calls.Load())
	}
	a.cache = nil
	calls.Store(0)
	a.clash = &http.Client{Transport: clashTransport(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/leaguegroup") {
			tags := []string{}
			alphabet := "0289PYLQGRJCUV"
			for index := 0; index < 17; index++ {
				tags = append(tags, fmt.Sprintf("#P0Y8LQ%c%c", alphabet[index/len(alphabet)], alphabet[index%len(alphabet)]))
			}
			group := map[string]any{"state": "inWar", "clans": []map[string]string{{"tag": "#P0Y8LQ"}}, "rounds": []map[string]any{{"warTags": tags}}}
			body, _ := json.Marshal(group)
			return clashResponse(200, string(body)), nil
		}
		calls.Add(1)
		return clashResponse(200, announcementTestWar("P0Y8LQ", "inWar", 1, now.Add(-time.Hour), now.Add(time.Hour))), nil
	})}
	if a.announcementEventAvailability(context.Background(), "1", "cwl", now).Allowed || calls.Load() != 0 {
		t.Fatal("oversized league group expanded API fanout", calls.Load())
	}
}

func TestAnnouncementStatusIncludesAvailabilityOnlyAfterClanUnlock(t *testing.T) {
	a, handler := notificationTestApp(t)
	token := testClanAnnouncementToken(t, a, "1")
	for _, session := range []string{"", token} {
		request := httptest.NewRequest("GET", "https://dashboard.imperiobarbaro.com.br/api/announcements?clan=1", nil)
		request.SetBasicAuth("leader", "private-admin-test-password")
		request.Header.Set(clanAnnouncementHeader, session)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		var status struct {
			Availability map[string]announcementEventAvailability `json:"availability"`
			ServerTime   int64                                    `json:"serverTime"`
		}
		if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &status) != nil {
			t.Fatal(response.Code, response.Body.String())
		}
		if session == "" {
			if status.Availability != nil {
				t.Fatal("locked status disclosed event availability")
			}
			continue
		}
		if len(status.Availability) != len(announcementTemplates) || !status.Availability["raids"].Allowed || !status.Availability["games"].Allowed || status.Availability["war-zero"].Allowed || status.Availability["cwl"].Allowed {
			t.Fatal(status)
		}
		for _, result := range status.Availability {
			if result.CheckedAt <= 0 || result.CheckedAt > status.ServerTime || result.Reason == "" || result.Allowed && (result.StartsAt <= 0 || result.EndsAt <= result.StartsAt) {
				t.Fatal("invalid eligibility evidence", result, status.ServerTime)
			}
		}
	}
}

func TestBlockedAnnouncementPresetsCannotReserveCooldownQueueOrHistory(t *testing.T) {
	for _, kind := range []string{"war-zero", "war-second", "raids", "games", "cwl"} {
		t.Run(kind, func(t *testing.T) {
			a, handler := notificationTestApp(t)
			token := testClanAnnouncementToken(t, a, "1")
			enrollPush(t, handler, "1")
			a.token = ""
			response := announcementTestRequest(handler, "/api/announcements", token, map[string]string{"clanId": "1", "kind": kind})
			if response.Code != 409 {
				t.Fatal(response.Code, response.Body.String())
			}
			for _, table := range []string{"announcement_cooldowns", "announcements", "push_jobs"} {
				if pushCount(t, a, "SELECT COUNT(*) FROM "+table) != 0 {
					t.Fatal("blocked event mutated notification state", table)
				}
			}
		})
	}
}

func TestAnnouncementPresetSendChecksCurrentEventWithValidCredentials(t *testing.T) {
	for _, active := range []bool{false, true} {
		for _, kind := range []string{"war-zero", "war-second", "raids", "games", "cwl"} {
			t.Run(fmt.Sprintf("active=%t/%s", active, kind), func(t *testing.T) {
				a, handler := notificationTestApp(t)
				token := testClanAnnouncementToken(t, a, "1")
				enrollPush(t, handler, "1")
				now := time.Now().UTC()
				if !active {
					doc, revision, err := readClanGamesDocument(context.Background(), a.db, a.clanTags["1"], now.Format("2006-01"))
					if err != nil {
						t.Fatal(err)
					}
					doc.Event.StartTime, doc.Event.EndTime = now.Add(-2*time.Hour).Format(time.RFC3339), now.Add(-time.Hour).Format(time.RFC3339)
					if err = writeClanGamesDocument(context.Background(), a.db, a.clanTags["1"], &doc, revision); err != nil {
						t.Fatal(err)
					}
				}
				a.clash = &http.Client{Transport: clashTransport(func(r *http.Request) (*http.Response, error) {
					state := "preparation"
					if active {
						state = "inWar"
					}
					if strings.Contains(r.URL.Path, "/capitalraidseasons") {
						raidState := "ended"
						if active {
							raidState = "ongoing"
						}
						return clashResponse(200, fmt.Sprintf(`{"items":[{"state":"%s","startTime":"%s","endTime":"%s"}]}`, raidState, now.Add(-time.Hour).Format("20060102T150405.000Z"), now.Add(time.Hour).Format("20060102T150405.000Z"))), nil
					}
					if strings.HasSuffix(r.URL.Path, "/leaguegroup") {
						return clashResponse(200, fmt.Sprintf(`{"state":"%s","clans":[{"tag":"#P0Y8LQ"}],"rounds":[{"warTags":["#QY8L0P"]}]}`, state)), nil
					}
					if strings.Contains(r.URL.Path, "/clanwarleagues/wars/") {
						return clashResponse(200, announcementTestWar("P0Y8LQ", state, 1, now.Add(-time.Hour), now.Add(time.Hour))), nil
					}
					return clashResponse(200, announcementTestWar("P0Y8LQ", state, 2, now.Add(-13*time.Hour), now.Add(11*time.Hour))), nil
				})}
				response := announcementTestRequest(handler, "/api/announcements", token, map[string]string{"clanId": "1", "kind": kind})
				expectedCode, expectedRows := 409, 0
				if active {
					expectedCode, expectedRows = 202, 1
				}
				if response.Code != expectedCode {
					t.Fatal(response.Code, response.Body.String())
				}
				for _, table := range []string{"announcement_cooldowns", "announcements", "push_jobs"} {
					if got := pushCount(t, a, "SELECT COUNT(*) FROM "+table); got != expectedRows {
						t.Fatal("incorrect state for event eligibility", table, got, expectedRows)
					}
				}
			})
		}
	}
}

func TestResetCannotBypassInactiveRaidGateAndCustomIsIndependent(t *testing.T) {
	a, handler := notificationTestApp(t)
	token := testClanAnnouncementToken(t, a, "1")
	enrollPush(t, handler, "1")
	if _, err := a.db.Exec(`INSERT INTO announcement_cooldowns(clan_id,kind,next_at) VALUES('1','raids',?)`, time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	_, timer := unlockVault(t, a.timerVault, "timer-test-private-password", "192.0.2.1")
	reset := announcementTestRequest(handler, "/api/announcements/timer/reset", token, map[string]string{"clanId": "1", "kind": "raids"}, "X-Super-Notifications-Session", timer)
	if reset.Code != 200 {
		t.Fatal(reset.Code, reset.Body.String())
	}
	a.token = ""
	blocked := announcementTestRequest(handler, "/api/announcements", token, map[string]string{"clanId": "1", "kind": "raids"})
	var next int64
	if blocked.Code != 409 || a.db.QueryRow(`SELECT next_at FROM announcement_cooldowns WHERE clan_id='1' AND kind='raids'`).Scan(&next) != nil || next != 0 || pushCount(t, a, `SELECT COUNT(*) FROM announcements`) != 0 || pushCount(t, a, `SELECT COUNT(*) FROM push_jobs`) != 0 {
		t.Fatal("timer reset bypassed event gate", blocked.Code, blocked.Body.String(), next)
	}
	_, custom := unlockVault(t, a.customVault, "custom-test-private-password", "192.0.2.1")
	sent := announcementTestRequest(handler, "/api/announcements/custom", token, map[string]string{"clanId": "1", "kind": "custom", "title": "Recado", "body": "Mensagem independente dos eventos."}, "X-Notifications-Session", custom)
	if sent.Code != 202 || pushCount(t, a, `SELECT COUNT(*) FROM announcements`) != 1 || pushCount(t, a, `SELECT COUNT(*) FROM push_jobs`) != 1 {
		t.Fatal("custom notice incorrectly required an active event", sent.Code, sent.Body.String())
	}
}
